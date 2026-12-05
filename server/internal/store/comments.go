package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"stacknote/internal/model"
)

// PublishedCommentPage 前台评论区分页结果。
// Total 是全部已审核条数（含回复）；ParentTotal 是主楼数，分页按主楼计算；
// Items 是当前页的主楼加上它们各自的回复。
type PublishedCommentPage struct {
	Items       []model.Comment
	Total       int
	ParentTotal int
}

func (s *Store) ListPublishedComments(ctx context.Context, tutorialID uint64, page, perPage int) (PublishedCommentPage, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 10
	}
	var parentTotal, total int
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM comments c WHERE c.tutorial_id = ? AND c.status = 1 AND c.parent_id IS NULL),
		(SELECT COUNT(*) FROM comments c WHERE c.tutorial_id = ? AND c.status = 1
			AND (c.parent_id IS NULL OR EXISTS (
				SELECT 1 FROM comments p WHERE p.id = c.parent_id AND p.status = 1
			)))`, tutorialID, tutorialID).Scan(&parentTotal, &total)
	if err != nil {
		return PublishedCommentPage{}, err
	}

	pageCount := (parentTotal + perPage - 1) / perPage
	if pageCount < 1 {
		pageCount = 1
	}
	if page > pageCount {
		page = pageCount
	}

	parentRows, err := s.db.QueryContext(ctx, `
		SELECT id, tutorial_id, parent_id, author_name, avatar_path, content, status, is_admin, created_at
		FROM comments
		WHERE tutorial_id = ? AND status = 1 AND parent_id IS NULL
		ORDER BY id DESC
		LIMIT ? OFFSET ?`, tutorialID, perPage, (page-1)*perPage)
	if err != nil {
		return PublishedCommentPage{}, err
	}
	parents, err := collectComments(parentRows)
	if err != nil {
		return PublishedCommentPage{}, err
	}
	if len(parents) == 0 {
		return PublishedCommentPage{Items: []model.Comment{}, Total: total, ParentTotal: parentTotal}, nil
	}

	placeholders := make([]string, 0, len(parents))
	args := []any{tutorialID}
	for _, item := range parents {
		placeholders = append(placeholders, "?")
		args = append(args, item.ID)
	}
	replyRows, err := s.db.QueryContext(ctx, `
		SELECT id, tutorial_id, parent_id, author_name, avatar_path, content, status, is_admin, created_at
		FROM comments
		WHERE tutorial_id = ? AND status = 1 AND parent_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY is_admin DESC, created_at ASC`, args...)
	if err != nil {
		return PublishedCommentPage{}, err
	}
	replies, err := collectComments(replyRows)
	if err != nil {
		return PublishedCommentPage{}, err
	}
	return PublishedCommentPage{Items: append(parents, replies...), Total: total, ParentTotal: parentTotal}, nil
}

func collectComments(rows *sql.Rows) ([]model.Comment, error) {
	defer rows.Close()
	items := make([]model.Comment, 0)
	for rows.Next() {
		var item model.Comment
		var parent sql.NullInt64
		var isAdmin int
		if err := rows.Scan(&item.ID, &item.TutorialID, &parent, &item.Name, &item.AvatarURL, &item.Content, &item.Status, &isAdmin, &item.CreatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			value := uint64(parent.Int64)
			item.ParentID = &value
		}
		item.Status = 1
		item.IsAdmin = isAdmin == 1
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateComment(ctx context.Context, tutorialID uint64, input model.CommentInput, name, avatarPath, ipHash string) (uint64, error) {
	if input.ParentID != nil {
		var parentTutorial uint64
		var parentStatus uint8
		var parentParent sql.NullInt64
		err := s.db.QueryRowContext(ctx, `SELECT tutorial_id, status, parent_id FROM comments WHERE id = ?`, *input.ParentID).Scan(&parentTutorial, &parentStatus, &parentParent)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, err
		}
		if parentTutorial != tutorialID || parentStatus != 1 || parentParent.Valid {
			return 0, ErrNotFound
		}
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO comments
		(tutorial_id, parent_id, author_name, avatar_path, content, status, ip_hash)
		VALUES (?, ?, ?, ?, ?, 0, ?)`,
		tutorialID, input.ParentID, name, avatarPath, input.Content, ipHash)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	return uint64(id), nil
}

func (s *Store) ListAdminComments(ctx context.Context, status *uint8, page, pageSize int) ([]model.Comment, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 30
	}
	where := " WHERE 1 = 1"
	args := []any{}
	if status != nil {
		where += " AND cm.status = ?"
		args = append(args, *status)
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments cm`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT cm.id, cm.tutorial_id, cm.parent_id, cm.author_name, cm.avatar_path, cm.content,
		cm.status, cm.is_admin, cm.created_at, cm.published_at, t.title
		FROM comments cm JOIN tutorials t ON t.id = cm.tutorial_id` + where + `
		ORDER BY cm.created_at DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.Comment, 0)
	for rows.Next() {
		var item model.Comment
		var parent sql.NullInt64
		var published sql.NullTime
		var isAdmin int
		if err := rows.Scan(&item.ID, &item.TutorialID, &parent, &item.Name, &item.AvatarURL,
			&item.Content, &item.Status, &isAdmin, &item.CreatedAt, &published, &item.Tutorial); err != nil {
			return nil, 0, err
		}
		if parent.Valid {
			value := uint64(parent.Int64)
			item.ParentID = &value
		}
		item.IsAdmin = isAdmin == 1
		item.PublishedAt = nullableTime(published)
		items = append(items, item)
	}
	return items, total, rows.Err()
}

// CreateAdminReply 由管理员在后台对一条已发布主楼进行官方回复。
// 直接发布免审核；只允许回复主楼，不允许楼中楼再嵌套官方回复。
func (s *Store) CreateAdminReply(ctx context.Context, commentID uint64, adminName, content string) error {
	var tutorialID uint64
	var status uint8
	var parent sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT tutorial_id, status, parent_id FROM comments WHERE id = ?`, commentID).Scan(&tutorialID, &status, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != 1 || parent.Valid {
		return ErrNotFound
	}
	name := []rune(adminName)
	if len(name) > 32 {
		name = name[:32]
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO comments
		(tutorial_id, parent_id, author_name, avatar_path, content, status, is_admin, ip_hash, published_at)
		VALUES (?, ?, ?, '', ?, 1, 1, 'admin-official', CURRENT_TIMESTAMP(3))`,
		tutorialID, commentID, string(name), content)
	return err
}

// ModerateComment 审核评论。通过一条楼中楼回复时，父评论必须已经公开：
// 否则该回复会变成「已发布但永远不显示」的孤儿，同时仍被计入公开评论总数。
func (s *Store) ModerateComment(ctx context.Context, id uint64, status uint8) error {
	if status != 1 && status != 2 {
		return ErrNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var parentID sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT parent_id FROM comments WHERE id = ? FOR UPDATE`, id).Scan(&parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == 1 && parentID.Valid {
		var parentStatus uint8
		err := tx.QueryRowContext(ctx, `SELECT status FROM comments WHERE id = ?`, parentID.Int64).Scan(&parentStatus)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrParentNotPublished
		}
		if err != nil {
			return err
		}
		if parentStatus != 1 {
			return ErrParentNotPublished
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE comments SET status = ?,
		published_at = CASE WHEN ? = 1 THEN COALESCE(published_at, CURRENT_TIMESTAMP(3)) ELSE published_at END
		WHERE id = ?`, status, status, id); err != nil {
		return err
	}
	// 拒绝主楼时一并下线它已公开的回复，避免回复继续计入公开评论数却无处显示。
	if status == 2 && !parentID.Valid {
		if _, err := tx.ExecContext(ctx, `UPDATE comments SET status = 2 WHERE parent_id = ? AND status = 1`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteComment 删除一条评论及其楼中楼回复，并返回这些评论引用过的头像路径，
// 供调用方在确认没有任何评论再引用后清理磁盘文件。
func (s *Store) DeleteComment(ctx context.Context, id uint64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT avatar_path FROM comments
		WHERE avatar_path <> '' AND (id = ? OR parent_id = ?)`, id, id)
	if err != nil {
		return nil, err
	}
	var avatars []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return nil, err
		}
		avatars = append(avatars, path)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, ErrNotFound
	}
	return avatars, nil
}

// CountAvatarReferences 统计仍有多少条评论引用该头像路径。
func (s *Store) CountAvatarReferences(ctx context.Context, avatarPath string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE avatar_path = ?`, avatarPath).Scan(&count)
	return count, err
}

func (s *Store) AddAttachment(ctx context.Context, tutorialID uint64, name, storedName, mimeType string, size int64) (model.Attachment, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM tutorials WHERE id = ?`, tutorialID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return model.Attachment{}, ErrNotFound
	} else if err != nil {
		return model.Attachment{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO attachments
		(tutorial_id, original_name, stored_name, mime_type, size_bytes) VALUES (?, ?, ?, ?, ?)`,
		tutorialID, name, storedName, mimeType, size)
	if err != nil {
		return model.Attachment{}, err
	}
	id, _ := result.LastInsertId()
	return model.Attachment{
		ID: uint64(id), TutorialID: tutorialID, OriginalName: name, MimeType: mimeType,
		SizeBytes: size, CreatedAt: time.Now(),
	}, nil
}

func (s *Store) ListAttachmentsByTutorial(ctx context.Context, tutorialID uint64, admin bool) ([]model.Attachment, error) {
	query := `SELECT id, tutorial_id, original_name, mime_type, size_bytes, downloads, created_at
		FROM attachments WHERE tutorial_id = ? ORDER BY created_at DESC`
	if !admin {
		query = `SELECT a.id, a.tutorial_id, a.original_name, a.mime_type, a.size_bytes, a.downloads, a.created_at
			FROM attachments a JOIN tutorials t ON t.id = a.tutorial_id
			WHERE a.tutorial_id = ? AND t.status = 1 ORDER BY a.created_at DESC`
	}
	rows, err := s.db.QueryContext(ctx, query, tutorialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Attachment, 0)
	for rows.Next() {
		var item model.Attachment
		if err := rows.Scan(&item.ID, &item.TutorialID, &item.OriginalName, &item.MimeType,
			&item.SizeBytes, &item.Downloads, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ListAllAttachments(ctx context.Context) ([]model.Attachment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.tutorial_id, a.original_name, a.mime_type,
		a.size_bytes, a.downloads, a.created_at, t.title
		FROM attachments a JOIN tutorials t ON t.id = a.tutorial_id ORDER BY a.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.Attachment, 0)
	for rows.Next() {
		var item model.Attachment
		if err := rows.Scan(&item.ID, &item.TutorialID, &item.OriginalName, &item.MimeType,
			&item.SizeBytes, &item.Downloads, &item.CreatedAt, &item.TutorialName); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetAttachmentForDownload(ctx context.Context, id uint64) (model.Attachment, string, error) {
	var item model.Attachment
	var storedName string
	err := s.db.QueryRowContext(ctx, `SELECT a.id, a.tutorial_id, a.original_name, a.stored_name,
		a.mime_type, a.size_bytes, a.downloads, a.created_at
		FROM attachments a JOIN tutorials t ON t.id = a.tutorial_id
		WHERE a.id = ? AND t.status = 1`, id).Scan(
		&item.ID, &item.TutorialID, &item.OriginalName, &storedName,
		&item.MimeType, &item.SizeBytes, &item.Downloads, &item.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return item, "", ErrNotFound
	}
	return item, storedName, err
}

func (s *Store) GetAttachmentForAdminDownload(ctx context.Context, id uint64) (model.Attachment, string, error) {
	var item model.Attachment
	var storedName string
	err := s.db.QueryRowContext(ctx, `SELECT id, tutorial_id, original_name, stored_name, mime_type,
		size_bytes, downloads, created_at FROM attachments WHERE id = ?`, id).Scan(
		&item.ID, &item.TutorialID, &item.OriginalName, &storedName,
		&item.MimeType, &item.SizeBytes, &item.Downloads, &item.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return item, "", ErrNotFound
	}
	return item, storedName, err
}

func (s *Store) IncrementAttachmentDownload(ctx context.Context, id uint64) {
	_, _ = s.db.ExecContext(ctx, `UPDATE attachments SET downloads = downloads + 1 WHERE id = ?`, id)
}

func (s *Store) DeleteAttachment(ctx context.Context, id uint64) (string, error) {
	var storedName string
	err := s.db.QueryRowContext(ctx, `SELECT stored_name FROM attachments WHERE id = ?`, id).Scan(&storedName)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id); err != nil {
		return "", err
	}
	return storedName, nil
}
