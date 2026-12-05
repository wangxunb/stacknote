package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"stacknote/internal/config"
	"stacknote/migrations"
)

// Initialize connects to MySQL, creates the configured database when missing,
// applies embedded migrations and keeps a migration ledger.
func Initialize(ctx context.Context, cfg config.Config) error {
	if !cfg.AutoInit {
		return nil
	}
	if err := ensureDatabase(ctx, cfg); err != nil {
		return err
	}

	initDB, err := sql.Open("mysql", cfg.DBInitDSN)
	if err != nil {
		return fmt.Errorf("open initialization connection: %w", err)
	}
	defer initDB.Close()
	initDB.SetMaxOpenConns(1)

	if _, err := initDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(100) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
		applied_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
		PRIMARY KEY (version)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		if !cfg.SeedDemo && strings.HasSuffix(entry.Name(), "_demo.sql") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		var applied int
		err := initDB.QueryRowContext(ctx, `SELECT 1 FROM schema_migrations WHERE version = ?`, name).Scan(&applied)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if strings.HasSuffix(name, "_demo.sql") {
			var tutorialCount int
			if err := initDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM tutorials`).Scan(&tutorialCount); err == nil && tutorialCount > 0 {
				if _, err := initDB.ExecContext(ctx, `INSERT IGNORE INTO schema_migrations (version) VALUES (?)`, name); err != nil {
					return fmt.Errorf("record skipped demo migration %s: %w", name, err)
				}
				continue
			}
		}
		body, err := migrations.Files.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		// 迁移可能只执行了一半（例如 DDL 成功但记账失败），重跑时需要容忍
		// “列/索引/表已存在”这类重复对象错误，否则每次启动都会 fail-fast。
		for _, statement := range splitStatements(string(body)) {
			if _, err := initDB.ExecContext(ctx, statement); err != nil {
				if isDuplicateDDLError(err) {
					continue
				}
				return fmt.Errorf("apply migration %s: %w", name, err)
			}
		}
		if _, err := initDB.ExecContext(ctx, `INSERT IGNORE INTO schema_migrations (version) VALUES (?)`, name); err != nil {
			return fmt.Errorf("record migration %s: %w", name, err)
		}
	}
	return nil
}

func ensureDatabase(ctx context.Context, cfg config.Config) error {
	appDB, err := sql.Open("mysql", cfg.DBDSN)
	if err != nil {
		return fmt.Errorf("open database connection: %w", err)
	}
	defer appDB.Close()
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err = appDB.PingContext(pingCtx)
	if err == nil {
		return nil
	}
	if !isUnknownDatabase(err) {
		return fmt.Errorf("connect database %q: %w", cfg.DBName, err)
	}

	serverDB, err := sql.Open("mysql", cfg.DBServerDSN)
	if err != nil {
		return fmt.Errorf("open MySQL server connection: %w", err)
	}
	defer serverDB.Close()
	createCtx, createCancel := context.WithTimeout(ctx, 10*time.Second)
	defer createCancel()
	query := "CREATE DATABASE IF NOT EXISTS `" + cfg.DBName + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
	if _, err := serverDB.ExecContext(createCtx, query); err != nil {
		return fmt.Errorf("create database %q: %w (the MySQL user needs CREATE privilege for first-time initialization)", cfg.DBName, err)
	}
	return nil
}

func isUnknownDatabase(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1049
}

// splitStatements 把迁移文件按分号拆成单条语句。
// 多语句模式（multiStatements）下任何一条失败都会被驱动吞成截断错误，
// 逐条执行才能识别并跳过“对象已存在”的重复 DDL。
//
// 注意：注释识别必须发生在字符串状态感知之后。若先按行跳过以 -- 开头的行，
// 多行字符串（如演示数据里的正文 HTML）中恰好以 -- 开头的内容会被静默删除。
func splitStatements(body string) []string {
	var statements []string
	var current strings.Builder
	inQuote := byte(0)
	atLineStart := true
	for i := 0; i < len(body); i++ {
		ch := body[i]
		if inQuote != 0 {
			current.WriteByte(ch)
			if ch == '\\' && inQuote != '`' && i+1 < len(body) {
				// MySQL 字符串中的反斜杠转义：跳过下一个字符，避免把 \' 误判为结束引号。
				i++
				current.WriteByte(body[i])
				continue
			}
			if ch == inQuote {
				inQuote = 0
			}
			atLineStart = false
			continue
		}
		switch {
		case ch == '\'' || ch == '"' || ch == '`':
			inQuote = ch
			current.WriteByte(ch)
			atLineStart = false
		case ch == '-' && i+1 < len(body) && body[i+1] == '-' && atLineStart:
			// 行首（允许前置空白）注释：跳到本行结尾，保留换行以便语句分隔。
			for i < len(body) && body[i] != '\n' {
				i++
			}
			if i < len(body) {
				current.WriteByte('\n')
			}
			atLineStart = true
		case ch == ';':
			if statement := strings.TrimSpace(current.String()); statement != "" {
				statements = append(statements, statement)
			}
			current.Reset()
			atLineStart = true
		default:
			current.WriteByte(ch)
			// 行首状态只在「换行或空白」时保持，缩进的 -- 注释同样要识别。
			atLineStart = ch == '\n' || (atLineStart && (ch == ' ' || ch == '\t' || ch == '\r'))
		}
	}
	if statement := strings.TrimSpace(current.String()); statement != "" {
		statements = append(statements, statement)
	}
	return statements
}

// isDuplicateDDLError 判断迁移重跑时是否命中了“对象已存在”这类可以安全跳过的错误。
func isDuplicateDDLError(err error) bool {
	var mysqlErr *mysql.MySQLError
	if !errors.As(err, &mysqlErr) {
		return false
	}
	switch mysqlErr.Number {
	case 1060, // Duplicate column name
		1061, // Duplicate key name
		1050, // Table already exists
		1826: // Duplicate foreign key constraint name
		return true
	}
	return false
}
