package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.env")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFileBuildsDatabaseDSN(t *testing.T) {
	path := writeConfig(t, `
APP_PORT=9091
APP_ENV=development
DB_HOST=127.0.0.1
DB_PORT=3306
DB_NAME=stacknote_test
DB_USER=stacknote
DB_PASSWORD=p@ss&word
DB_AUTO_INIT=true
SEED_DEMO=true
ADMIN_USERNAME=admin
ADMIN_PASSWORD=Long-Enough-Password
SESSION_SECRET=auto
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:9091" {
		t.Fatalf("unexpected address: %s", cfg.Addr)
	}
	if !strings.Contains(cfg.DBDSN, "stacknote_test") || !strings.Contains(cfg.DBDSN, "charset=utf8mb4") {
		t.Fatalf("unexpected DSN: %s", cfg.DBDSN)
	}
	if strings.Contains(cfg.DBDSN, "multiStatements=true") {
		t.Fatal("application DSN must not enable multiStatements")
	}
	if !strings.Contains(cfg.DBInitDSN, "multiStatements=true") {
		t.Fatal("initialization DSN must enable multiStatements")
	}
	if !cfg.AutoInit || !cfg.SeedDemo {
		t.Fatal("auto initialization flags were not loaded")
	}
	if !cfg.SecretGenerated {
		t.Fatal("auto session secret was not generated")
	}
	if cfg.AdminInitUser != "admin" || cfg.AdminInitPass != "Long-Enough-Password" {
		t.Fatal("administrator bootstrap values were not loaded")
	}
}

func TestProductionRequiresSecureCookie(t *testing.T) {
	path := writeConfig(t, `
APP_ENV=production
COOKIE_SECURE=false
DB_NAME=stacknote
DB_USER=root
DB_PASSWORD=secret
APP_PORT=8080
`)
	if _, err := LoadFile(path); err == nil {
		t.Fatal("expected production secure-cookie validation error")
	}
}

func TestProductionRejectsPlaceholderSecrets(t *testing.T) {
	path := writeConfig(t, `
APP_ENV=production
COOKIE_SECURE=true
DB_NAME=stacknote
DB_USER=stacknote
DB_PASSWORD=REPLACE_WITH_DATABASE_PASSWORD
ADMIN_USERNAME=admin
ADMIN_PASSWORD=REPLACE_WITH_12_TO_72_CHARACTER_PASSWORD
APP_ORIGIN=https://example.com
`)
	if _, err := LoadFile(path); err == nil {
		t.Fatal("expected production placeholder secrets to be rejected")
	}
}

func TestRejectsUnsafeDatabaseName(t *testing.T) {
	path := writeConfig(t, `
DB_NAME=stacknote;drop
DB_USER=root
DB_PASSWORD=secret
`)
	if _, err := LoadFile(path); err == nil {
		t.Fatal("expected unsafe database name to be rejected")
	}
}

func TestRejectsInvalidDatabasePort(t *testing.T) {
	path := writeConfig(t, `
DB_NAME=stacknote
DB_USER=root
DB_PASSWORD=secret
DB_PORT=70000
`)
	if _, err := LoadFile(path); err == nil {
		t.Fatal("expected invalid database port to be rejected")
	}
}

func TestExplicitMissingConfigFails(t *testing.T) {
	if _, err := LoadFile(filepath.Join(t.TempDir(), "missing.env")); err == nil {
		t.Fatal("explicit missing config should fail")
	}
}

func TestApplicationDSNCannotEnableMultiStatements(t *testing.T) {
	path := writeConfig(t, `
DB_DSN=root:secret@tcp(127.0.0.1:3306)/stacknote?parseTime=true&charset=utf8mb4&multiStatements=true
`)
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg.DBDSN, "multiStatements=true") {
		t.Fatal("multiStatements must be removed from the application DSN")
	}
	if !strings.Contains(cfg.DBInitDSN, "multiStatements=true") {
		t.Fatal("initialization DSN should enable multiStatements")
	}
}

func TestProductionRejectsDevLoginAndRootUser(t *testing.T) {
	base := `
APP_ENV=production
COOKIE_SECURE=true
APP_ORIGIN=https://example.com
DB_NAME=stacknote
DB_USER=stacknote
DB_PASSWORD=Strong-Database-Password
ADMIN_USERNAME=admin
ADMIN_PASSWORD=Long-Enough-Password
SESSION_SECRET=` + strings.Repeat("s", 40) + `
`
	for name, extra := range map[string]string{
		"dev-login-on":  "DEV_LOGIN=true\n",
		"root-user":     "DB_USER=root\n",
		"empty-db-pass": "DB_PASSWORD=\n",
	} {
		body := base + extra
		if _, err := LoadFile(writeConfig(t, body)); err == nil {
			t.Fatalf("%s: expected production hardening error", name)
		}
	}
}

func TestProductionAcceptsRuneAdminUsername(t *testing.T) {
	// 30 个汉字（90 字节）的账号必须能通过配置校验，与登录侧的 rune 校验一致。
	path := writeConfig(t, `
APP_ENV=production
COOKIE_SECURE=true
APP_ORIGIN=https://example.com
DB_NAME=stacknote
DB_USER=stacknote
DB_PASSWORD=Strong-Database-Password
ADMIN_USERNAME=`+strings.Repeat("名", 30)+`
ADMIN_PASSWORD=Long-Enough-Password
SESSION_SECRET=`+strings.Repeat("s", 40)+`
`)
	if _, err := LoadFile(path); err != nil {
		t.Fatalf("multibyte admin username should be accepted: %v", err)
	}
}
