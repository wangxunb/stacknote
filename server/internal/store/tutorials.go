package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"stacknote/internal/content"
	"stacknote/internal/model"
)

type TutorialFilter struct {
	Category string
	Tag      string
	Query    string
	Sort     string
	Status   *uint8
	Page     int
	PageSize int
}

type tutorialRow struct {
	item       model.TutorialSummary
	content    string
	categoryID uint64
	tocDepth   uint8
}

func (s *Store) ListTutorials(ctx context.Context, filter TutorialFilter) ([]model.TutorialSummary, int, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	where, args := buildTutorialWhere(filter)
	countQuery := `SELECT COUNT(*) FROM tutorials t JOIN categories c ON c.id = t.category_id ` + where
	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	order := "t.is_featured DESC, t.published_at DESC, t.id DESC"
	switch filter.Sort {
	case "popular":
		order = "t.likes DESC, t.views DESC, t.id DESC"
	case "views":
		order = "t.views DESC, t.id DESC"
	case "updated":
		order = "t.updated_at DESC, t.id DESC"
	}
	query := tutorialSelect + where + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), filter.PageSize, (filter.Page-1)*filter.PageSize)
	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]model.TutorialSummary, 0)
	for rows.Next() {
		row, err := scanTutorialSummary(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, row.item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := s.attachTags(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

const tutorialSelect = `SELECT
	t.id, t.title, t.summary, t.cover_url, t.status, t.is_featured, t.read_time,
	t.views, t.likes, t.author_name, t.published_at, t.updated_at,
	c.id, c.name, c.description, c.sort_order,
	(SELECT COUNT(*) FROM comments cm WHERE cm.tutorial_id = t.id AND cm.status = 1
		AND (cm.parent_id IS NULL OR EXISTS (
			SELECT 1 FROM comments cp WHERE cp.id = cm.parent_id AND cp.status = 1)))
	FROM tutorials t
	JOIN categories c ON c.id = t.category_id `

const tutorialDetailSelect = `SELECT
	t.id, t.title, t.summary, t.cover_url, t.status, t.is_featured, t.toc_depth, t.read_time,
	t.views, t.likes, t.author_name, t.published_at, t.updated_at,
	c.id, c.name, c.description, c.sort_order,
	(SELECT COUNT(*) FROM comments cm WHERE cm.tutorial_id = t.id AND cm.status = 1
		AND (cm.parent_id IS NULL OR EXISTS (
			SELECT 1 FROM comments cp WHERE cp.id = cm.parent_id AND cp.status = 1))),
	t.content_html
	FROM tutorials t
	JOIN categories c ON c.id = t.category_id `

func buildTutorialWhere(filter TutorialFilter) (string, []any) {
	clauses := []string{"1 = 1"}
	args := []any{}
	if filter.Status != nil {
		clauses = append(clauses, "t.status = ?")
		args = append(args, *filter.Status)
	}
	if filter.Category != "" {
		clauses = append(clauses, "c.name = ?")
		args = append(args, filter.Category)
	}
	if filter.Tag != "" {
		clauses = append(clauses, `EXISTS (
			SELECT 1 FROM tutorial_tags tt JOIN tags tg ON tg.id = tt.tag_id
			WHERE tt.tutorial_id = t.id AND tg.name = ?
		)`)
		args = append(args, filter.Tag)
	}
	if filter.Query != "" {
		clauses = append(clauses, "(LOCATE(?, t.title) > 0 OR LOCATE(?, t.summary) > 0)")
		args = append(args, filter.Query, filter.Query)
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTutorialSummary(scanner rowScanner) (tutorialRow, error) {
	var row tutorialRow
	var published sql.NullTime
	var featured int
	err := scanner.Scan(
		&row.item.ID, &row.item.Title, &row.item.Summary, &row.item.CoverURL,
		&row.item.Status, &featured, &row.item.ReadTime, &row.item.Views, &row.item.Likes,
		&row.item.AuthorName, &published, &row.item.UpdatedAt,
		&row.categoryID, &row.item.Category.Name, &row.item.Category.Description, &row.item.Category.SortOrder,
		&row.item.CommentsCount,
	)
	if err != nil {
		return row, err
	}
	row.item.Category.ID = row.categoryID
	row.item.Featured = featured == 1
	row.item.PublishedAt = nullableTime(published)
	row.item.Tags = []model.Tag{}
	return row, nil
}

func (s *Store) attachTags(ctx context.Context, items []model.TutorialSummary) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uint64, len(items))
	index := make(map[uint64]int, len(items))
	for i := range items {
		ids[i] = items[i].ID
		index[items[i].ID] = i
	}
	query := `SELECT tt.tutorial_id, tg.id, tg.name
		FROM tutorial_tags tt JOIN tags tg ON tg.id = tt.tag_id
		WHERE tt.tutorial_id IN (` + placeholders(len(ids)) + `)
		ORDER BY tg.name ASC`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tutorialID uint64
		var tag model.Tag
		if err := rows.Scan(&tutorialID, &tag.ID, &tag.Name); err != nil {
			return err
		}
		if i, ok := index[tutorialID]; ok {
			items[i].Tags = append(items[i].Tags, tag)
		}
	}
	return rows.Err()
}

func (s *Store) GetTutorial(ctx context.Context, id uint64, publishedOnly bool, visitorHash string) (model.TutorialDetail, error) {
	where := " WHERE t.id = ?"
	args := []any{id}
	if publishedOnly {
		where += " AND t.status = 1"
	}
	var row tutorialRow
	var published sql.NullTime
	var featured int
	err := s.db.QueryRowContext(ctx, tutorialDetailSelect+where, args...).Scan(
		&row.item.ID, &row.item.Title, &row.item.Summary, &row.item.CoverURL,
		&row.item.Status, &featured, &row.tocDepth, &row.item.ReadTime, &row.item.Views, &row.item.Likes,
		&row.item.AuthorName, &published, &row.item.UpdatedAt,
		&row.categoryID, &row.item.Category.Name, &row.item.Category.Description, &row.item.Category.SortOrder,
		&row.item.CommentsCount, &row.content,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.TutorialDetail{}, ErrNotFound
	}
	if err != nil {
		return model.TutorialDetail{}, err
	}
	row.item.Category.ID = row.categoryID
	row.item.Featured = featured == 1
	row.item.PublishedAt = nullableTime(published)
	row.item.Tags = []model.Tag{}
	detail := model.TutorialDetail{TutorialSummary: row.item, ContentHTML: row.content, TocDepth: row.tocDepth, Attachments: []model.Attachment{}}

	tagRows, err := s.db.QueryContext(ctx, `SELECT tg.id, tg.name FROM tutorial_tags tt JOIN tags tg ON tg.id = tt.tag_id WHERE tt.tutorial_id = ? ORDER BY tg.name`, id)
	if err != nil {
		return model.TutorialDetail{}, err
	}
	defer tagRows.Close()
	for tagRows.Next() {
		var tag model.Tag
		if err := tagRows.Scan(&tag.ID, &tag.Name); err != nil {
			return model.TutorialDetail{}, err
		}
		detail.Tags = append(detail.Tags, tag)
	}
	if err := tagRows.Err(); err != nil {
		return model.TutorialDetail{}, err
	}

	// 附件列表同样遵循发布状态：后台编辑器读取草稿时也必须能看到自己的附件，
	// 否则草稿附件会在编辑界面“消失”，保存后还会被前端空数组覆盖掉。
	attachments, err := s.ListAttachmentsByTutorial(ctx, id, !publishedOnly)
	if err != nil {
		return model.TutorialDetail{}, err
	}
	detail.Attachments = attachments
	tocItems, err := s.LoadTocItems(ctx, id, row.content)
	if err != nil {
		return model.TutorialDetail{}, err
	}
	detail.TocItems = tocItems
	if publishedOnly && visitorHash != "" {
		var exists int
		err = s.db.QueryRowContext(ctx, `SELECT 1 FROM tutorial_likes WHERE tutorial_id = ? AND visitor_hash = ?`, id, visitorHash).Scan(&exists)
		if err == nil {
			detail.Liked = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return model.TutorialDetail{}, err
		}
	}
	return detail, nil
}

// RecordView 每次打开都计一次阅读（不去重），同时写入 tutorial_views 供后台每日图表统计访问次数。
// 关键点：更新时刻意写 updated_at = updated_at，否则行的 ON UPDATE CURRENT_TIMESTAMP
// 会把每次匿名阅读都当成「内容更新」，后台的「最近更新」排序就会被访客浏览行为劫持。
func (s *Store) RecordView(ctx context.Context, tutorialID uint64, visitorHash string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE tutorials SET views = views + 1, updated_at = updated_at WHERE id = ? AND status = 1`, tutorialID)
	if err != nil {
		return false, err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return false, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tutorial_views (tutorial_id, visitor_hash, view_date)
		VALUES (?, ?, CURRENT_DATE())`, tutorialID, visitorHash); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) ToggleLike(ctx context.Context, tutorialID uint64, visitorHash string) (bool, uint64, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()
	var status uint8
	var likes uint64
	err = tx.QueryRowContext(ctx, `SELECT status, likes FROM tutorials WHERE id = ? FOR UPDATE`, tutorialID).Scan(&status, &likes)
	// 顺序很重要：先判「没有这一行」，再判真实错误，最后才判业务状态。
	// 反过来写会把连接断开/超时误报成 404，让前端以为教程不存在。
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, ErrNotFound
	}
	if err != nil {
		return false, 0, err
	}
	if status != 1 {
		return false, 0, ErrNotFound
	}
	var exists int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM tutorial_likes WHERE tutorial_id = ? AND visitor_hash = ?`, tutorialID, visitorHash).Scan(&exists)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, 0, err
	}
	liked := false
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO tutorial_likes (tutorial_id, visitor_hash) VALUES (?, ?)`, tutorialID, visitorHash); err != nil {
			return false, 0, err
		}
		likes++
		liked = true
	} else {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tutorial_likes WHERE tutorial_id = ? AND visitor_hash = ?`, tutorialID, visitorHash); err != nil {
			return false, 0, err
		}
		if likes > 0 {
			likes--
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tutorials SET likes = ?, updated_at = updated_at WHERE id = ?`, likes, tutorialID); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return liked, likes, nil
}

func (s *Store) CreateTutorial(ctx context.Context, input model.TutorialInput, readTime int, content string) (uint64, error) {
	tagIDs := uniqueIDs(input.TagIDs)
	if err := s.categoryExists(ctx, input.CategoryID); err != nil {
		return 0, err
	}
	if err := s.validateTagIDs(ctx, tagIDs); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	query := `INSERT INTO tutorials (title, summary, content_html, category_id, cover_url, status, is_featured, toc_depth, read_time, published_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CASE WHEN ? = 1 THEN CURRENT_TIMESTAMP(3) ELSE NULL END)`
	result, err := tx.ExecContext(ctx, query, input.Title, input.Summary, content, input.CategoryID, input.CoverURL, input.Status, boolInt(input.Featured), normalizeTocDepth(input.TocDepth), readTime, input.Status)
	if isForeignKeyViolation(err) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	if err := insertTutorialTags(ctx, tx, uint64(id), tagIDs); err != nil {
		if isForeignKeyViolation(err) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	if err := insertTocItems(ctx, tx, uint64(id), input.TocItems); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return uint64(id), nil
}

func (s *Store) UpdateTutorial(ctx context.Context, id uint64, input model.TutorialInput, readTime int, content string) error {
	tagIDs := uniqueIDs(input.TagIDs)
	if err := s.categoryExists(ctx, input.CategoryID); err != nil {
		return err
	}
	if err := s.validateTagIDs(ctx, tagIDs); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE tutorials SET
		title = ?, summary = ?, content_html = ?, category_id = ?, cover_url = ?,
		status = ?, is_featured = ?, toc_depth = ?, read_time = ?,
		published_at = CASE WHEN ? = 1 THEN COALESCE(published_at, CURRENT_TIMESTAMP(3)) ELSE published_at END
		WHERE id = ?`,
		input.Title, input.Summary, content, input.CategoryID, input.CoverURL,
		input.Status, boolInt(input.Featured), normalizeTocDepth(input.TocDepth), readTime, input.Status, id,
	)
	if isForeignKeyViolation(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM tutorials WHERE id = ?`, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM tutorial_tags WHERE tutorial_id = ?`, id); err != nil {
		return err
	}
	if err := insertTutorialTags(ctx, tx, id, tagIDs); err != nil {
		if isForeignKeyViolation(err) {
			return ErrNotFound
		}
		return err
	}
	// 每次保存都整组替换目录设置：作者可能在编辑器里删掉某个标题，
	// 旧记录若不清理会残留在表里。TocItems 为 nil 表示请求没带这个字段，
	// 此时保留库里已有设置，避免旧版客户端保存时把目录清空。
	if input.TocItems != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM tutorial_toc_items WHERE tutorial_id = ?`, id); err != nil {
			return err
		}
		if err := insertTocItems(ctx, tx, id, input.TocItems); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// insertTocItems 写入作者指定的目录层级。
// level 0（不进目录）也要落库：编辑器会显式提交每一行的选择，
// 淘汰掉 0 的话，作者把某项设为「不进」后，读取时会因为「没有任何记录」
// 而回落到按 h2/h3 自动推断，设置就失效了。
func insertTocItems(ctx context.Context, tx *sql.Tx, tutorialID uint64, items []model.TocItem) error {
	for _, item := range items {
		if item.Level > 2 {
			continue
		}
		if item.Index < 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO tutorial_toc_items (tutorial_id, heading_index, level) VALUES (?, ?, ?)`,
			tutorialID, item.Index, item.Level,
		); err != nil {
			return err
		}
	}
	return nil
}

// LoadTocItems 读取某篇教程的目录设置。
// 有显式记录时直接返回；一条记录都没有（老文章），按 h2=父级、h3=子级 兜底一次，
// 让升级后的老文章目录不空，作者之后可在编辑器里继续调整。
func (s *Store) LoadTocItems(ctx context.Context, tutorialID uint64, contentHTML string) ([]model.TocItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT heading_index, level FROM tutorial_toc_items WHERE tutorial_id = ? ORDER BY heading_index`, tutorialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.TocItem, 0, 16)
	for rows.Next() {
		var item model.TocItem
		if err := rows.Scan(&item.Index, &item.Level); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		levels := content.HeadingLevel(contentHTML)
		for index, level := range levels {
			switch level {
			case 2:
				items = append(items, model.TocItem{Index: index, Level: 1})
			case 3:
				items = append(items, model.TocItem{Index: index, Level: 2})
			}
		}
	}
	return items, nil
}

func insertTutorialTags(ctx context.Context, tx *sql.Tx, tutorialID uint64, tagIDs []uint64) error {
	for _, tagID := range tagIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO tutorial_tags (tutorial_id, tag_id) VALUES (?, ?)`, tutorialID, tagID); err != nil {
			return err
		}
	}
	return nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// normalizeTocDepth 收敛目录层级：0=不显示，2=仅一级标题，其它值一律按 3（两级，默认行为）处理
func normalizeTocDepth(value uint8) uint8 {
	switch value {
	case 0, 2, 4:
		return value
	default:
		return 3
	}
}

func (s *Store) CountCoverReferences(ctx context.Context, coverURL string) (int, error) {
	if coverURL == "" {
		return 0, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tutorials WHERE cover_url = ? OR content_html LIKE CONCAT('%', ?, '%')`, coverURL, coverURL).Scan(&count)
	return count, err
}

func (s *Store) DeleteTutorial(ctx context.Context, id uint64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM tutorials WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AttachmentFilesForTutorial(ctx context.Context, id uint64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT stored_name FROM attachments WHERE tutorial_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		files = append(files, name)
	}
	return files, rows.Err()
}

func (s *Store) Bootstrap(ctx context.Context) (model.SiteStats, []model.Category, *model.TutorialSummary, error) {
	var stats model.SiteStats
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(views), 0), COALESCE(SUM(likes), 0)
		FROM tutorials WHERE status = 1`).Scan(&stats.Tutorials, &stats.Views, &stats.Likes)
	if err != nil {
		return stats, nil, nil, err
	}
	categories, err := s.ListCategories(ctx, true)
	if err != nil {
		return stats, nil, nil, err
	}
	stats.Categories = len(categories)
	featured, err := s.FeaturedSummary(ctx)
	if err != nil {
		return stats, nil, nil, err
	}
	return stats, categories, featured, nil
}

// FeaturedSummary 返回全站精选教程：is_featured=1 优先，否则取最新已发布。
// 精选与首页当前筛选的分类无关，避免切换分类后精选链接漂移到别的教程。
func (s *Store) FeaturedSummary(ctx context.Context) (*model.TutorialSummary, error) {
	row := s.db.QueryRowContext(ctx, tutorialSelect+`WHERE t.status = 1
		ORDER BY t.is_featured DESC, t.published_at DESC LIMIT 1`)
	record, err := scanTutorialSummary(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items := []model.TutorialSummary{record.item}
	if err := s.attachTags(ctx, items); err != nil {
		return nil, err
	}
	// attachTags 修改的是切片元素，必须回读切片，直接返回 record.item 会丢掉标签。
	item := items[0]
	return &item, nil
}

func (s *Store) AdminStats(ctx context.Context) (model.AdminStats, error) {
	var stats model.AdminStats
	err := s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN status = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 0 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 1 THEN views ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 1 THEN likes ELSE 0 END), 0)
		FROM tutorials`).Scan(&stats.Published, &stats.Drafts, &stats.Views, &stats.Likes)
	if err != nil {
		return stats, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE status = 0`).Scan(&stats.Pending); err != nil {
		return stats, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DATE_FORMAT(view_date, '%Y-%m-%d'), COUNT(*)
		FROM tutorial_views
		WHERE view_date >= DATE_SUB(CURRENT_DATE(), INTERVAL 6 DAY)
		GROUP BY view_date ORDER BY view_date ASC`)
	if err != nil {
		return stats, err
	}
	daily := make(map[string]uint64)
	for rows.Next() {
		var date string
		var count uint64
		if err := rows.Scan(&date, &count); err != nil {
			rows.Close()
			return stats, err
		}
		daily[date] = count
	}
	rows.Close()
	// 日期以数据库时区为准：写入时用的是 CURRENT_DATE()，
	// 若这里改用 Go 进程本地时区，服务器时区与 MySQL 不同时会整体错位一天。
	for i := 6; i >= 0; i-- {
		var date string
		if err := s.db.QueryRowContext(ctx, `SELECT DATE_FORMAT(DATE_SUB(CURRENT_DATE(), INTERVAL ? DAY), '%Y-%m-%d')`, i).Scan(&date); err != nil {
			return stats, err
		}
		stats.DailyViews = append(stats.DailyViews, model.DayViews{Date: date, Views: daily[date]})
	}
	recent, _, err := s.ListTutorials(ctx, TutorialFilter{Page: 1, PageSize: 4, Sort: "updated"})
	if err != nil {
		return stats, err
	}
	stats.Recent = recent
	return stats, nil
}
