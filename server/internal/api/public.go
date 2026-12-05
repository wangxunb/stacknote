package api

import (
	"errors"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"stacknote/internal/model"
	"stacknote/internal/store"
)

var qqInputPattern = regexp.MustCompile(`^[1-9][0-9]{4,10}$`)

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	stats, categories, featured, err := s.store.Bootstrap(r.Context())
	if err != nil {
		logInternal(s.logger, "bootstrap", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": stats, "categories": categories, "featured": featured})
}

func (s *Server) handleListTutorials(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	status := uint8(1)
	sort := strings.TrimSpace(query.Get("sort"))
	if sort == "" {
		sort = "latest"
	}
	filter := store.TutorialFilter{
		Category: strings.TrimSpace(query.Get("category")),
		Tag:      strings.TrimSpace(query.Get("tag")),
		Query:    strings.TrimSpace(query.Get("q")),
		Sort:     sort,
		Status:   &status,
		Page:     pageParam(r, "page", 1, 10000),
		PageSize: pageParam(r, "page_size", 24, 100),
	}
	if len(filter.Query) > 80 {
		writeError(w, http.StatusBadRequest, "invalid_request", "搜索关键词过长")
		return
	}
	items, total, err := s.store.ListTutorials(r.Context(), filter)
	if err != nil {
		logInternal(s.logger, "list tutorials", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": filter.Page, "page_size": filter.PageSize,
	})
}

func (s *Server) handleGetTutorial(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程编号无效")
		return
	}
	visitor := visitorFrom(r)
	detail, err := s.store.GetTutorial(r.Context(), id, true, visitor.Hash)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在或尚未发布")
		return
	}
	if err != nil {
		logInternal(s.logger, "get tutorial", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	if r.Method == http.MethodGet {
		// 阅读计数按 IP 限流：正常阅读不会触及阈值，脚本式刷阅读会被直接忽略计数。
		if limit := s.viewRate.Allow(hashIP(s, r)); limit.Allowed {
			incremented, err := s.store.RecordView(r.Context(), id, visitor.Hash)
			if err != nil {
				logInternal(s.logger, "record view", err)
			} else if incremented {
				detail.Views++
			}
		}
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleToggleLike(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程编号无效")
		return
	}
	visitor := visitorFrom(r)
	limit := s.likeRate.Allow(hashIP(s, r) + ":" + r.PathValue("id"))
	if !limit.Allowed {
		rateHeaders(w, int(limit.RetryAfter.Seconds()))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "操作过于频繁，请稍后再试")
		return
	}
	liked, likes, err := s.store.ToggleLike(r.Context(), id, visitor.Hash)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在或尚未发布")
		return
	}
	if err != nil {
		logInternal(s.logger, "toggle like", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"liked": liked, "likes": likes})
}

func (s *Server) handleListComments(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程编号无效")
		return
	}
	if _, err := s.store.GetTutorial(r.Context(), id, true, ""); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在或尚未发布")
		return
	} else if err != nil {
		logInternal(s.logger, "load tutorial for comments", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	page := pageParam(r, "page", 1, 1000)
	perPage := pageParam(r, "per_page", 10, 50)
	data, err := s.store.ListPublishedComments(r.Context(), id, page, perPage)
	if err != nil {
		logInternal(s.logger, "list comments", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": data.Items, "total": data.Total, "parent_total": data.ParentTotal})
}

func (s *Server) handleCreateComment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "教程编号无效")
		return
	}
	var input model.CommentInput
	if err := decodeJSON(w, r, 16<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "评论格式不正确")
		return
	}
	if input.Website != "" {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending"})
		return
	}
	input.Content = strings.TrimSpace(input.Content)
	input.Nickname = cleanNickname(input.Nickname)
	input.QQ = strings.TrimSpace(input.QQ)
	contentRunes := utf8.RuneCountInString(input.Content)
	if contentRunes < 2 || contentRunes > 500 {
		writeError(w, http.StatusBadRequest, "invalid_request", "评论内容需为 2-500 个字符")
		return
	}
	if input.QQ != "" && !qqInputPattern.MatchString(input.QQ) {
		writeError(w, http.StatusBadRequest, "invalid_request", "QQ 号格式不正确")
		return
	}
	if len([]rune(input.Nickname)) > 16 {
		writeError(w, http.StatusBadRequest, "invalid_request", "昵称最多 16 个字符")
		return
	}
	if _, err := s.store.GetTutorial(r.Context(), id, true, ""); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "教程不存在或尚未发布")
		return
	} else if err != nil {
		logInternal(s.logger, "load tutorial for comment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}

	ipHash := hashIP(s, r)
	limit := s.commentRate.Allow(ipHash)
	if !limit.Allowed {
		rateHeaders(w, int(limit.RetryAfter.Seconds()))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "提交过于频繁，请稍后再试")
		return
	}

	name := input.Nickname
	if name == "" {
		name = "匿名用户"
	}
	avatarPath := ""
	if input.QQ != "" {
		avatarCtx, cancel := contextWithTimeout(r, 5*time.Second)
		avatarPath, _ = s.media.FetchQQAvatar(avatarCtx, input.QQ, s.cfg.SessionSecret)
		cancel()
	}
	if _, err := s.store.CreateComment(r.Context(), id, input, name, avatarPath, ipHash); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_parent", "回复的评论不存在或尚未公开")
		return
	} else if err != nil {
		logInternal(s.logger, "create comment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "pending"})
}

func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "附件编号无效")
		return
	}
	attachment, storedName, err := s.store.GetAttachmentForDownload(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "附件不存在或教程尚未发布")
		return
	}
	if err != nil {
		logInternal(s.logger, "load attachment", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	file, err := s.media.OpenAttachment(storedName)
	if err != nil {
		logInternal(s.logger, "open attachment", err)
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
	if r.Method == http.MethodGet {
		// 下载计数按 IP 限流，避免知道附件 ID 就能无限刷 downloads。
		if limit := s.downloadRate.Allow(hashIP(s, r)); limit.Allowed {
			s.store.IncrementAttachmentDownload(r.Context(), id)
		}
	}
	http.ServeContent(w, r, attachment.OriginalName, stat.ModTime(), file)
}

func cleanNickname(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Map(func(r rune) rune {
		// 控制字符、双向文本控制符、零宽分隔符/连接符都要去掉：
		// 零宽字符能让昵称在界面上「看起来是空的」或伪装成其他名字。
		if unicode.IsControl(r) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) ||
			r == 0x200E || r == 0x200F || r == 0x200B || r == 0x200C || r == 0x200D || r == 0xFEFF || r == 0x2060 || r == 0x00AD {
			return -1
		}
		return r
	}, value)
	return strings.Join(strings.Fields(value), " ")
}
