package api

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"stacknote/internal/media"
	"stacknote/internal/model"
	"stacknote/internal/store"
)

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.AdminStats(r.Context())
	if err != nil {
		logInternal(s.logger, "admin stats", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleAdminListTutorials(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	filter := store.TutorialFilter{
		Query:    strings.TrimSpace(query.Get("q")),
		Category: strings.TrimSpace(query.Get("category")),
		Sort:     "updated",
		Page:     pageParam(r, "page", 1, 10000),
		PageSize: pageParam(r, "page_size", 30, 100),
	}
	switch query.Get("status") {
	case "draft":
		status := uint8(0)
		filter.Status = &status
	case "published":
		status := uint8(1)
		filter.Status = &status
	}
	items, total, err := s.store.ListTutorials(r.Context(), filter)
	if err != nil {
		logInternal(s.logger, "admin list tutorials", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": filter.Page, "page_size": filter.PageSize})
}

func (s *Server) handleAdminGetTutorial(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程编号无效")
		return
	}
	detail, err := s.store.GetTutorial(r.Context(), id, false, "")
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "admin get tutorial", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

type tutorialRequest struct {
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	ContentHTML string   `json:"content_html"`
	CategoryID  uint64   `json:"category_id"`
	TagIDs      []uint64 `json:"tag_ids"`
	CoverURL    string   `json:"cover_url"`
	Status      uint8    `json:"status"`
	Featured    bool     `json:"featured"`
	// 指针用于区分「未传」与「传了 0」：未传时按默认两级处理，避免旧调用把目录关掉
	TocDepth *uint8 `json:"toc_depth"`
	// 作者显式指定的目录层级；为 nil 表示「没传」，保存时沿用默认推断
	TocItems []model.TocItem `json:"toc_items"`
}

func (s *Server) handleAdminCreateTutorial(w http.ResponseWriter, r *http.Request) {
	input, content, readTime, ok := s.parseTutorialRequest(w, r)
	if !ok {
		return
	}
	id, err := s.store.CreateTutorial(r.Context(), input, readTime, content)
	if err != nil {
		s.writeTutorialError(w, err)
		return
	}
	detail, err := s.store.GetTutorial(r.Context(), id, false, "")
	if err != nil {
		logInternal(s.logger, "load created tutorial", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "教程已保存但读取失败")
		return
	}
	writeJSON(w, http.StatusCreated, detail)
}

func (s *Server) handleAdminUpdateTutorial(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程编号无效")
		return
	}
	input, content, readTime, ok := s.parseTutorialRequest(w, r)
	if !ok {
		return
	}
	existing, err := s.store.GetTutorial(r.Context(), id, false, "")
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "load tutorial before update", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	if err := s.store.UpdateTutorial(r.Context(), id, input, readTime, content); err != nil {
		s.writeTutorialError(w, err)
		return
	}
	s.cleanupCoverIfUnused(r.Context(), existing.CoverURL, input.CoverURL)
	detail, err := s.store.GetTutorial(r.Context(), id, false, "")
	if err != nil {
		logInternal(s.logger, "load updated tutorial", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "教程已保存但读取失败")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) parseTutorialRequest(w http.ResponseWriter, r *http.Request) (model.TutorialInput, string, int, bool) {
	var payload tutorialRequest
	if err := decodeJSON(w, r, 3<<20, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程数据格式不正确")
		return model.TutorialInput{}, "", 0, false
	}
	title := strings.TrimSpace(payload.Title)
	summary := strings.TrimSpace(payload.Summary)
	cover := strings.TrimSpace(payload.CoverURL)
	if utf8.RuneCountInString(title) < 3 || utf8.RuneCountInString(title) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_request", "标题需为 3-120 个字符")
		return model.TutorialInput{}, "", 0, false
	}
	if utf8.RuneCountInString(summary) > 500 {
		writeError(w, http.StatusBadRequest, "invalid_request", "摘要不能超过 500 个字符")
		return model.TutorialInput{}, "", 0, false
	}
	if payload.CategoryID == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "请选择内容分类")
		return model.TutorialInput{}, "", 0, false
	}
	if payload.Status > 1 {
		writeError(w, http.StatusBadRequest, "invalid_request", "发布状态无效")
		return model.TutorialInput{}, "", 0, false
	}
	if len(payload.TagIDs) > 20 {
		writeError(w, http.StatusBadRequest, "invalid_request", "标签数量不能超过 20 个")
		return model.TutorialInput{}, "", 0, false
	}
	if cover != "" && !imagePathPattern.MatchString(cover) {
		writeError(w, http.StatusBadRequest, "invalid_request", "封面地址无效")
		return model.TutorialInput{}, "", 0, false
	}
	content, err := SanitizeContent(payload.ContentHTML)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_content", "正文内容过长或结构不合法")
		return model.TutorialInput{}, "", 0, false
	}
	text := visibleText(content)
	if payload.Status == 1 {
		if summary == "" {
			writeError(w, http.StatusBadRequest, "invalid_request", "发布前需要填写摘要")
			return model.TutorialInput{}, "", 0, false
		}
		if utf8.RuneCountInString(text) < 20 {
			writeError(w, http.StatusBadRequest, "invalid_request", "发布前正文至少需要 20 个可见字符")
			return model.TutorialInput{}, "", 0, false
		}
	}
	readTime := (utf8.RuneCountInString(text) + 499) / 500
	if readTime < 1 {
		readTime = 1
	}
	if readTime > 120 {
		readTime = 120
	}
	// 目录层级：未传时按默认两级（保持原有行为），只接受 0/2/3
	tocDepth := uint8(3)
	if payload.TocDepth != nil {
		value := *payload.TocDepth
		if value != 0 && value != 2 && value != 3 && value != 4 {
			writeError(w, http.StatusBadRequest, "invalid_request", "目录设置无效")
			return model.TutorialInput{}, "", 0, false
		}
		tocDepth = value
	}
	tocItems, ok := validateTocItems(w, payload.TocItems)
	if !ok {
		return model.TutorialInput{}, "", 0, false
	}
	input := model.TutorialInput{
		Title: title, Summary: summary, ContentHTML: content, CategoryID: payload.CategoryID,
		TagIDs: payload.TagIDs, CoverURL: cover, Status: payload.Status,
		// 精选标记按用户选择保存，不因「保存草稿」而清空；
		// 前台精选查询已限定 status = 1，草稿不会出现在首页，重新发布后精选自动恢复
		Featured: payload.Featured,
		TocDepth: tocDepth,
		TocItems: tocItems,
	}
	return input, content, readTime, true
}

// validateTocItems 校验作者显式指定的目录项。
// Index 必须是正文里真实存在的标题序号，Level 只能是 0/1/2；
// 同一序号只保留**第一条**，避免重复提交导致唯一键冲突（防止 DB 层 1062）。
//
// 返回 nil 表示请求里没有这个字段（旧版前端或第三方调用），保存时应保留已有设置；
// 返回空切片表示作者明确清空目录设置。
func validateTocItems(w http.ResponseWriter, items []model.TocItem) ([]model.TocItem, bool) {
	if items == nil {
		return nil, true
	}
	if len(items) > 300 {
		writeError(w, http.StatusBadRequest, "invalid_request", "目录项过多")
		return nil, false
	}
	cleaned := make([]model.TocItem, 0, len(items))
	seen := make(map[int]struct{}, len(items))
	for _, item := range items {
		if item.Index < 0 || item.Index > 2999 {
			writeError(w, http.StatusBadRequest, "invalid_request", "目录项序号无效")
			return nil, false
		}
		if item.Level != 0 && item.Level != 1 && item.Level != 2 {
			writeError(w, http.StatusBadRequest, "invalid_request", "目录层级只能是父级或子级")
			return nil, false
		}
		if _, dup := seen[item.Index]; dup {
			continue
		}
		seen[item.Index] = struct{}{}
		cleaned = append(cleaned, item)
	}
	return cleaned, true
}

func (s *Server) writeTutorialError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusBadRequest, "invalid_reference", "分类或标签不存在")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "教程数据存在冲突")
	default:
		logInternal(s.logger, "save tutorial", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
	}
}

func (s *Server) cleanupCoverIfUnused(ctx context.Context, oldURL, newURL string) {
	if oldURL == "" || oldURL == newURL {
		return
	}
	count, err := s.store.CountCoverReferences(ctx, oldURL)
	if err != nil || count > 0 {
		return
	}
	// 上传会生成 480/960/1600 等多个尺寸，配置里通常只用其中一个。
	// 逐个确认没有被其它教程或正文引用后再删除，避免残留孤儿文件或误删他人封面。
	for _, variant := range imageVariantPaths(oldURL) {
		references, refErr := s.store.CountCoverReferences(ctx, variant)
		if refErr != nil || references > 0 {
			continue
		}
		_ = s.media.DeletePublicImage(variant)
	}
}

// cleanupAvatarsIfUnused 清理评论删除后不再被引用的缓存头像。
func (s *Server) cleanupAvatarsIfUnused(ctx context.Context, avatars []string) {
	for _, avatar := range avatars {
		count, err := s.store.CountAvatarReferences(ctx, avatar)
		if err != nil || count > 0 {
			continue
		}
		_ = s.media.DeletePublicAvatar(avatar)
	}
}

// imageVariantPaths 根据某个上传图片的公开路径，推导同一张图的所有尺寸路径。
// 上传命名为 <随机名>-<宽度>.<ext>，宽度来自 480/960/1600 与原始宽度（原图可能是任意值），
// 因此这里按随机名前缀列出 480/960/1600 以及上传时记录过的原图宽度。
var imageVariantPattern = regexp.MustCompile(`^(/media/images/[0-9]{4}/[0-9]{2}/[a-f0-9]{32})-([0-9]+)\.(jpg|png)$`)

func imageVariantPaths(publicPath string) []string {
	matches := imageVariantPattern.FindStringSubmatch(publicPath)
	if matches == nil {
		return []string{publicPath}
	}
	prefix, ext := matches[1], matches[3]
	// SaveImage 依次尝试 480/960/1600，再补上 min(原宽,1600)。
	widths := []string{"480", "960", "1600", matches[2]}
	seen := map[string]struct{}{}
	paths := make([]string, 0, len(widths))
	for _, width := range widths {
		path := prefix + "-" + width + "." + ext
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	return paths
}

func (s *Server) handleAdminDeleteTutorial(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程编号无效")
		return
	}
	existing, err := s.store.GetTutorial(r.Context(), id, false, "")
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "load tutorial before delete", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	files, err := s.store.AttachmentFilesForTutorial(r.Context(), id)
	if err != nil {
		logInternal(s.logger, "list tutorial files", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	if err := s.store.DeleteTutorial(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在")
		return
	} else if err != nil {
		logInternal(s.logger, "delete tutorial", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	for _, file := range files {
		_ = s.media.DeleteAttachment(file)
	}
	s.cleanupCoverIfUnused(r.Context(), existing.CoverURL, "")
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (s *Server) handleAdminCategories(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListCategories(r.Context(), false)
	if err != nil {
		logInternal(s.logger, "admin categories", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type taxonomyRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
}

func (s *Server) handleAdminCreateCategory(w http.ResponseWriter, r *http.Request) {
	var input taxonomyRequest
	if err := decodeJSON(w, r, 8<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "分类数据格式不正确")
		return
	}
	if message := validateCategoryInput(&input); message != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", message)
		return
	}
	item, err := s.store.CreateCategory(r.Context(), input.Name, input.Description, input.SortOrder)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "分类名称已存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "create category", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleAdminUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "分类编号无效")
		return
	}
	var input taxonomyRequest
	if err := decodeJSON(w, r, 8<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "分类数据格式不正确")
		return
	}
	if message := validateCategoryInput(&input); message != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", message)
		return
	}
	err := s.store.UpdateCategory(r.Context(), id, input.Name, input.Description, input.SortOrder)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "分类名称已存在")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "分类不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "update category", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) handleAdminDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "分类编号无效")
		return
	}
	err := s.store.DeleteCategory(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "分类下仍有教程，不能删除")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "分类不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "delete category", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func validateCategoryInput(input *taxonomyRequest) string {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if utf8.RuneCountInString(input.Name) < 1 || utf8.RuneCountInString(input.Name) > 40 {
		return "分类名称需为 1-40 个字符"
	}
	if utf8.RuneCountInString(input.Description) > 160 {
		return "分类描述不能超过 160 个字符"
	}
	if input.SortOrder < -10000 || input.SortOrder > 10000 {
		return "排序值超出范围"
	}
	return ""
}

func (s *Server) handleAdminTags(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListTags(r.Context(), false)
	if err != nil {
		logInternal(s.logger, "admin tags", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type tagRequest struct {
	Name string `json:"name"`
}

func validateTagName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 32 {
		return "", "标签名称需为 1-32 个字符"
	}
	return name, ""
}

func (s *Server) handleAdminCreateTag(w http.ResponseWriter, r *http.Request) {
	var input tagRequest
	if err := decodeJSON(w, r, 4<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "标签数据格式不正确")
		return
	}
	name, message := validateTagName(input.Name)
	if message != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", message)
		return
	}
	item, err := s.store.CreateTag(r.Context(), name)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "标签名称已存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "create tag", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleAdminUpdateTag(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "标签编号无效")
		return
	}
	var input tagRequest
	if err := decodeJSON(w, r, 4<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "标签数据格式不正确")
		return
	}
	name, message := validateTagName(input.Name)
	if message != "" {
		writeError(w, http.StatusBadRequest, "invalid_request", message)
		return
	}
	err := s.store.UpdateTag(r.Context(), id, name)
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "标签名称已存在")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "标签不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "update tag", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) handleAdminDeleteTag(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "标签编号无效")
		return
	}
	err := s.store.DeleteTag(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "标签不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "delete tag", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

type adminReplyRequest struct {
	Content string `json:"content"`
}

// handleAdminReplyComment 管理员对已发布主楼进行官方回复。
// 回复直接发布，前台在该楼层回复区最顶上展示并带「管理员」标签。
func (s *Server) handleAdminReplyComment(w http.ResponseWriter, r *http.Request) {
	session := adminFrom(r)
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "评论编号无效")
		return
	}
	var input adminReplyRequest
	if err := decodeJSON(w, r, 16<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "回复内容格式不正确")
		return
	}
	content := strings.TrimSpace(input.Content)
	if content == "" || utf8.RuneCountInString(content) > 500 {
		writeError(w, http.StatusBadRequest, "invalid_content", "回复内容需为 1 到 500 个字符")
		return
	}
	if err := s.store.CreateAdminReply(r.Context(), id, session.Username, content); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "只能回复已公开的评论主楼")
			return
		}
		logInternal(s.logger, "admin reply comment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"status": "published"})
}

func (s *Server) handleAdminComments(w http.ResponseWriter, r *http.Request) {
	var status *uint8
	switch r.URL.Query().Get("status") {
	case "pending":
		value := uint8(0)
		status = &value
	case "published":
		value := uint8(1)
		status = &value
	case "rejected":
		value := uint8(2)
		status = &value
	}
	items, total, err := s.store.ListAdminComments(r.Context(), status, pageParam(r, "page", 1, 10000), pageParam(r, "page_size", 30, 100))
	if err != nil {
		logInternal(s.logger, "admin comments", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

type moderationRequest struct {
	Status uint8 `json:"status"`
}

func (s *Server) handleModerateComment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "评论编号无效")
		return
	}
	var input moderationRequest
	if err := decodeJSON(w, r, 4<<10, &input); err != nil || (input.Status != 1 && input.Status != 2) {
		writeError(w, http.StatusBadRequest, "invalid_request", "审核状态无效")
		return
	}
	err := s.store.ModerateComment(r.Context(), id, input.Status)
	if errors.Is(err, store.ErrParentNotPublished) {
		writeError(w, http.StatusConflict, "parent_not_published", "这条回复所属的主楼尚未公开，请先通过主楼")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "评论不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "moderate comment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) handleAdminDeleteComment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "评论编号无效")
		return
	}
	avatars, err := s.store.DeleteComment(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "评论不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "delete comment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	s.cleanupAvatarsIfUnused(r.Context(), avatars)
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (s *Server) handleAdminAttachments(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAllAttachments(r.Context())
	if err != nil {
		logInternal(s.logger, "admin attachments", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleAdminUploadAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxAttachBytes+(2<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "附件上传失败或文件过大")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	tutorialID, ok := parseID(r.FormValue("tutorial_id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "请选择关联教程")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请选择附件文件")
		return
	}
	defer file.Close()
	saved, original, err := s.media.SaveAttachment(header, file, s.cfg.MaxAttachBytes)
	if errors.Is(err, media.ErrInvalidFile) {
		writeError(w, http.StatusBadRequest, "invalid_upload", "仅支持 ZIP、PDF、TXT、MD、CONF、JSON、YAML、GZ 文件")
		return
	}
	if err != nil {
		logInternal(s.logger, "save attachment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	item, err := s.store.AddAttachment(r.Context(), tutorialID, original, saved.StoredName, saved.MIMEType, saved.Size)
	if err != nil {
		_ = s.media.DeleteAttachment(saved.StoredName)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "invalid_request", "关联教程不存在")
			return
		}
		logInternal(s.logger, "create attachment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleAdminDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "附件编号无效")
		return
	}
	attachment, storedName, err := s.store.GetAttachmentForAdminDownload(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "附件不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "load admin attachment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	file, err := s.media.OpenAttachment(storedName)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "附件文件不存在")
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "附件文件不存在")
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": attachment.OriginalName})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, attachment.OriginalName, stat.ModTime(), file)
}

func (s *Server) handleAdminDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "附件编号无效")
		return
	}
	stored, err := s.store.DeleteAttachment(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "附件不存在")
		return
	}
	if err != nil {
		logInternal(s.logger, "delete attachment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	_ = s.media.DeleteAttachment(stored)
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (s *Server) handleAdminUploadImage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxImageBytes+(2<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "图片上传失败或文件过大")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请选择图片文件")
		return
	}
	defer file.Close()
	result, err := s.media.SaveImage(header, file, s.cfg.MaxImageBytes, time.Now())
	if errors.Is(err, media.ErrInvalidFile) {
		writeError(w, http.StatusBadRequest, "invalid_upload", "仅支持 JPG、PNG 图片，尺寸和文件大小需在限制内")
		return
	}
	if err != nil {
		logInternal(s.logger, "save image", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusCreated, result)
}
