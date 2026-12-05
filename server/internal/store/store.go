package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"stacknote/internal/security"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	// ErrParentNotPublished 表示试图公开一条父评论尚未公开的楼中楼回复。
	ErrParentNotPublished = errors.New("parent comment is not published")
)

type Store struct {
	db *sql.DB
}

func Open(dsn string) (*Store, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func isDuplicate(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func isForeignKeyViolation(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && (mysqlErr.Number == 1451 || mysqlErr.Number == 1452)
}

func placeholders(count int) string {
	if count <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func uniqueIDs(ids []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(ids))
	result := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func nullableTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	t := value.Time
	return &t
}

type AdminSession struct {
	AdminID   uint64
	Username  string
	CSRFToken string
	ExpiresAt time.Time
}

func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admin_users`).Scan(&count)
	return count, err
}

func (s *Store) CreateAdmin(ctx context.Context, username, password string) error {
	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO admin_users (username, password_hash) VALUES (?, ?)`, username, hash)
	if isDuplicate(err) {
		return ErrConflict
	}
	return err
}

func (s *Store) ResetAdminPassword(ctx context.Context, username, password string) error {
	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE admin_users SET password_hash = ? WHERE username = ?`, hash, username)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM admin_users WHERE username = ?`, username).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM admin_sessions WHERE admin_id = (SELECT id FROM admin_users WHERE username = ?)`, username); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateAdminCredentials 在同一个事务里更新管理员账号与密码。
// newPassword 为 nil 表示只改账号；keepTokenHash 用于改密码后保留当前会话，
// 其余会话会被强制失效，避免旧密码泄露后继续可用。
func (s *Store) UpdateAdminCredentials(ctx context.Context, adminID uint64, username string, newPassword *string, keepTokenHash string) error {
	var hash *string
	if newPassword != nil {
		value, err := security.HashPassword(*newPassword)
		if err != nil {
			return err
		}
		hash = &value
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if hash != nil {
		_, err = tx.ExecContext(ctx, `UPDATE admin_users SET username = ?, password_hash = ? WHERE id = ?`, username, *hash, adminID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE admin_users SET username = ? WHERE id = ?`, username, adminID)
	}
	if isDuplicate(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}

	if hash != nil && keepTokenHash != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM admin_sessions WHERE admin_id = ? AND token_hash <> ?`, adminID, keepTokenHash); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) AuthenticateAdmin(ctx context.Context, username, password string) (uint64, string, error) {
	var id uint64
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT id, password_hash FROM admin_users WHERE username = ? LIMIT 1`, username).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	if !security.CheckPassword(hash, password) {
		return 0, "", ErrNotFound
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE admin_users SET last_login_at = CURRENT_TIMESTAMP(3) WHERE id = ?`, id)
	return id, username, nil
}

// PrimaryAdmin 返回第一个管理员账号，仅供本地开发环境的免密登录入口使用。
func (s *Store) PrimaryAdmin(ctx context.Context) (uint64, string, error) {
	var id uint64
	var username string
	err := s.db.QueryRowContext(ctx, `SELECT id, username FROM admin_users ORDER BY id LIMIT 1`).Scan(&id, &username)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	return id, username, nil
}

func (s *Store) CreateAdminSession(ctx context.Context, adminID uint64, tokenHash, csrfToken, ipHash string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO admin_sessions (token_hash, csrf_token, admin_id, expires_at, ip_hash) VALUES (?, ?, ?, ?, ?)`,
		tokenHash, csrfToken, adminID, expiresAt, ipHash,
	)
	return err
}

func (s *Store) GetAdminSession(ctx context.Context, tokenHash string, now time.Time) (AdminSession, error) {
	var session AdminSession
	err := s.db.QueryRowContext(ctx, `
		SELECT s.admin_id, u.username, s.csrf_token, s.expires_at
		FROM admin_sessions s
		JOIN admin_users u ON u.id = s.admin_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, now,
	).Scan(&session.AdminID, &session.Username, &session.CSRFToken, &session.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminSession{}, ErrNotFound
	}
	return session, err
}

func (s *Store) TouchAdminSession(ctx context.Context, tokenHash string) {
	_, _ = s.db.ExecContext(ctx, `UPDATE admin_sessions SET last_seen_at = CURRENT_TIMESTAMP(3) WHERE token_hash = ?`, tokenHash)
}

func (s *Store) DeleteAdminSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE expires_at <= ?`, now)
}

// PruneOldViews 删除超过保留天数的访问明细。
// tutorial_views 在「每次打开都写一行」的设计下会线性增长，且没有天然上限；
// 后台图表只看最近 7 天，更久的数据既无用又会持续撑大表，定期清理保持有界。
func (s *Store) PruneOldViews(ctx context.Context, now time.Time, retainDays int) int64 {
	if retainDays < 1 {
		retainDays = 1
	}
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM tutorial_views WHERE view_date < DATE_SUB(?, INTERVAL ? DAY)`, now, retainDays)
	if err != nil {
		return 0
	}
	affected, _ := result.RowsAffected()
	return affected
}
