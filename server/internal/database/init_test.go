package database

import (
	"strings"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	body := "-- comment\nSET NAMES utf8mb4;\n\nCREATE TABLE a (id INT);\nINSERT INTO a VALUES ('semi;colon', \"dq;\");\nALTER TABLE a ADD COLUMN b INT;\n"
	statements := splitStatements(body)
	if len(statements) != 4 {
		t.Fatalf("expected 4 statements, got %d: %#v", len(statements), statements)
	}
	if !strings.Contains(statements[3], "ADD COLUMN b") {
		t.Fatalf("unexpected statement ordering: %#v", statements)
	}
	if !strings.Contains(statements[2], "semi;colon") {
		t.Fatalf("quoted semicolon must not split the statement: %q", statements[2])
	}
}

func TestSplitStatementsHandlesDemoFile(t *testing.T) {
	statements := splitStatements("INSERT IGNORE INTO tags (name) VALUES\n('宝塔面板'), ('SSL');\n")
	if len(statements) != 1 {
		t.Fatalf("expected a single statement, got %#v", statements)
	}
}
