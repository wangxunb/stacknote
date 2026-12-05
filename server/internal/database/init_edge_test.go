package database

import (
	"os"
	"strings"
	"testing"
)

func TestSplitKeepsDashLinesInsideStrings(t *testing.T) {
	body := "INSERT INTO t (v) VALUES ('line1\n-- inner comment line\nline3');\n"
	statements := splitStatements(body)
	if len(statements) != 1 {
		t.Fatalf("expected 1 statement, got %d: %#v", len(statements), statements)
	}
	if !strings.Contains(statements[0], "inner comment line") {
		t.Fatalf("string content was dropped: %q", statements[0])
	}
}

func TestRealMigrationsRoundTrip(t *testing.T) {
	for _, name := range []string{"001_init.sql", "002_demo.sql", "003_admin_reply.sql", "004_view_every_open.sql", "005_toc_depth.sql"} {
		raw, err := os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		statements := splitStatements(string(raw))
		normalize := func(v string) string { return strings.Join(strings.Fields(v), "") }
		var content []string
		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "--") {
				continue
			}
			content = append(content, trimmed)
		}
		rebuild := strings.Join(statements, ";") + ";"
		expected := normalize(strings.Join(content, ""))
		actual := normalize(rebuild)
		if expected != actual {
			t.Fatalf("%s content changed by splitter\nwant: %s\ngot:  %s", name, expected, actual)
		}
		t.Logf("%s ok (%d statements)", name, len(statements))
	}
}

func TestSplitIndentedComment(t *testing.T) {
	body := "SELECT 1;\n   -- indented comment; with semicolon\nSELECT 2;\n"
	statements := splitStatements(body)
	if len(statements) != 2 {
		t.Fatalf("indented comment must be stripped, got %#v", statements)
	}
	for _, statement := range statements {
		if strings.Contains(statement, "indented comment") {
			t.Fatalf("comment leaked into statement: %q", statement)
		}
	}
}

func TestSplitInlineSemicolonInComment(t *testing.T) {
	body := "SELECT 1; -- trailing comment;\nSELECT 2;\n"
	statements := splitStatements(body)
	if len(statements) != 2 {
		t.Fatalf("trailing comment must be stripped, got %#v", statements)
	}
}
