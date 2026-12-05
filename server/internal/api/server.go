package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"stacknote/internal/config"
	"stacknote/internal/media"
	"stacknote/internal/security"
	"stacknote/internal/store"
)

type Server struct {
	cfg          config.Config
	store        *store.Store
	media        *media.Manager
	logger       *slog.Logger
	dummyHash    string
	loginIP      *security.Limiter
	loginUser    *security.Limiter
	commentRate  *security.Limiter
	likeRate     *security.Limiter
	viewRate     *security.Limiter
	downloadRate *security.Limiter
}

type contextKey string

const (
	adminContextKey   contextKey = "admin"
	visitorContextKey contextKey = "visitor"
)

type visitorIdentity struct {
	Cookie string
	Hash   string
}

func New(cfg config.Config, st *store.Store, mediaManager *media.Manager, logger *slog.Logger) *Server {
	dummy, _ := security.HashPassword("stacknote-dummy-password")
	return &Server{
		cfg:         cfg,
		store:       st,
		media:       mediaManager,
		logger:      logger,
		dummyHash:   dummy,
		loginIP:     security.NewLimiter(5, 15*time.Minute),
		loginUser:   security.NewLimiter(8, time.Hour),
		commentRate: security.NewLimiter(5, 10*time.Minute),
		likeRate:    security.NewLimiter(20, time.Minute),
		// 阅读按「每次打开 +1」统计，但同一 IP 每分钟超过 120 次打开就不像真人阅读，
		// 不再计数，避免脚本零成本把阅读量和访问记录表刷爆。
		viewRate:     security.NewLimiter(120, time.Minute),
		downloadRate: security.NewLimiter(60, time.Minute),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.Handle("GET /api/bootstrap", s.withVisitor(http.HandlerFunc(s.handleBootstrap)))
	mux.Handle("GET /api/tutorials", s.withVisitor(http.HandlerFunc(s.handleListTutorials)))
	mux.Handle("GET /api/tutorials/{id}", s.withVisitor(http.HandlerFunc(s.handleGetTutorial)))
	mux.Handle("POST /api/tutorials/{id}/like", s.withVisitor(http.HandlerFunc(s.handleToggleLike)))
	mux.Handle("GET /api/tutorials/{id}/comments", s.withVisitor(http.HandlerFunc(s.handleListComments)))
	mux.Handle("POST /api/tutorials/{id}/comments", s.withVisitor(http.HandlerFunc(s.handleCreateComment)))
	mux.HandleFunc("GET /api/attachments/{id}/download", s.handleDownloadAttachment)
	mux.HandleFunc("HEAD /api/attachments/{id}/download", s.handleDownloadAttachment)

	mux.HandleFunc("POST /api/admin/login", s.handleAdminLogin)
	// 本地开发免密登录：需要显式开启 DEV_LOGIN，且 APP_ENV=production 时配置层直接拒绝。
	// 只依赖 RemoteAddr 不够：Nginx 同机反代下所有公网请求的 RemoteAddr 都是 127.0.0.1。
	if s.cfg.Environment != "production" && s.cfg.DevLogin {
		mux.HandleFunc("GET /dev-login", s.handleDevLogin)
	}
	mux.Handle("GET /api/admin/session", s.requireAdmin(http.HandlerFunc(s.handleAdminSession)))
	mux.Handle("POST /api/admin/logout", s.requireAdmin(http.HandlerFunc(s.handleAdminLogout)))
	mux.Handle("PUT /api/admin/credentials", s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateCredentials)))
	mux.Handle("GET /api/admin/stats", s.requireAdmin(http.HandlerFunc(s.handleAdminStats)))
	mux.Handle("GET /api/admin/tutorials", s.requireAdmin(http.HandlerFunc(s.handleAdminListTutorials)))
	mux.Handle("GET /api/admin/tutorials/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminGetTutorial)))
	mux.Handle("POST /api/admin/tutorials", s.requireAdmin(http.HandlerFunc(s.handleAdminCreateTutorial)))
	mux.Handle("PUT /api/admin/tutorials/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateTutorial)))
	mux.Handle("DELETE /api/admin/tutorials/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteTutorial)))
	mux.Handle("GET /api/admin/categories", s.requireAdmin(http.HandlerFunc(s.handleAdminCategories)))
	mux.Handle("POST /api/admin/categories", s.requireAdmin(http.HandlerFunc(s.handleAdminCreateCategory)))
	mux.Handle("PUT /api/admin/categories/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateCategory)))
	mux.Handle("DELETE /api/admin/categories/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteCategory)))
	mux.Handle("GET /api/admin/tags", s.requireAdmin(http.HandlerFunc(s.handleAdminTags)))
	mux.Handle("POST /api/admin/tags", s.requireAdmin(http.HandlerFunc(s.handleAdminCreateTag)))
	mux.Handle("PUT /api/admin/tags/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminUpdateTag)))
	mux.Handle("DELETE /api/admin/tags/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteTag)))
	mux.Handle("GET /api/admin/comments", s.requireAdmin(http.HandlerFunc(s.handleAdminComments)))
	mux.Handle("PATCH /api/admin/comments/{id}/status", s.requireAdmin(http.HandlerFunc(s.handleModerateComment)))
	mux.Handle("POST /api/admin/comments/{id}/reply", s.requireAdmin(http.HandlerFunc(s.handleAdminReplyComment)))
	mux.Handle("DELETE /api/admin/comments/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteComment)))
	mux.Handle("GET /api/admin/attachments", s.requireAdmin(http.HandlerFunc(s.handleAdminAttachments)))
	mux.Handle("POST /api/admin/attachments", s.requireAdmin(http.HandlerFunc(s.handleAdminUploadAttachment)))
	mux.Handle("GET /api/admin/attachments/{id}/download", s.requireAdmin(http.HandlerFunc(s.handleAdminDownloadAttachment)))
	mux.Handle("DELETE /api/admin/attachments/{id}", s.requireAdmin(http.HandlerFunc(s.handleAdminDeleteAttachment)))
	mux.Handle("POST /api/admin/uploads/images", s.requireAdmin(http.HandlerFunc(s.handleAdminUploadImage)))

	mux.HandleFunc("GET /media/images/{path...}", s.handleMedia("images"))
	mux.HandleFunc("GET /media/avatars/{path...}", s.handleMedia("avatars"))
	mux.HandleFunc("/", s.handleSPA)

	return s.recoverer(s.requestLogger(s.securityHeaders(s.originGuard(mux))))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := contextWithTimeout(r, 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "服务暂不可用")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, limit int64, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) == nil {
		return errors.New("multiple JSON values")
	}
	return nil
}

func parseID(value string) (uint64, bool) {
	id, err := strconv.ParseUint(value, 10, 64)
	return id, err == nil && id > 0
}

func pageParam(r *http.Request, key string, fallback, max int) int {
	value, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get(key)))
	if err != nil || value < 1 {
		return fallback
	}
	if max > 0 && value > max {
		return max
	}
	return value
}
