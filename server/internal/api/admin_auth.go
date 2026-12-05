package api

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"stacknote/internal/security"
	"stacknote/internal/store"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// validAdminUsername 校验账号长度与控制字符。长度必须按字符（rune）计：
// 若一边按 rune、一边按字节校验，多字节账号会「能保存、不能登录」，
// 把管理员永久锁在后台之外。
//
// min 由调用方决定：登录入口传 1（兼容旧版本创建过、长度不足 3 的账号），
// 修改账号传 3（新设置的账号要求更强）。两条路径共用 max=64 与可打印检查，
// 保证「更新时可以保存的账号，登录时一定可以输入」。
func validAdminUsername(name string, min int) bool {
	runes := []rune(name)
	if len(runes) < min || len(runes) > 64 {
		return false
	}
	for _, char := range runes {
		if char < 0x21 || char == 0x7f {
			return false
		}
	}
	return true
}

type adminView struct {
	Username  string `json:"username"`
	CSRFToken string `json:"csrf_token"`
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var input loginRequest
	if err := decodeJSON(w, r, 16<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "登录信息格式不正确")
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	// 登录侧用 min=1：只拦空串、超长与控制字符，不因旧账号长度不足 3 而锁死登录。
	if !validAdminUsername(input.Username, 1) || input.Password == "" || len(input.Password) > 72 {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "账号或密码错误")
		return
	}
	ipHash := hashIP(s, r)
	ipLimit := s.loginIP.Allow(ipHash)
	userLimit := s.loginUser.Allow(ipHash + ":" + strings.ToLower(input.Username))
	if !ipLimit.Allowed || !userLimit.Allowed {
		wait := ipLimit.RetryAfter
		if userLimit.RetryAfter > wait {
			wait = userLimit.RetryAfter
		}
		rateHeaders(w, int(wait.Seconds()))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}

	adminID, username, err := s.store.AuthenticateAdmin(r.Context(), input.Username, input.Password)
	if errors.Is(err, store.ErrNotFound) {
		_ = security.CheckPassword(s.dummyHash, input.Password)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "账号或密码错误")
		return
	}
	if err != nil {
		logInternal(s.logger, "authenticate admin", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}

	token, err := security.RandomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	csrfToken, err := security.RandomHex(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	expiresAt := time.Now().Add(s.cfg.AdminSessionTTL)
	if err := s.store.CreateAdminSession(r.Context(), adminID, security.SHA256Hex(token), csrfToken, ipHash, expiresAt); err != nil {
		logInternal(s.logger, "create admin session", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	s.store.DeleteExpiredSessions(r.Context(), time.Now())
	http.SetCookie(w, &http.Cookie{
		Name: "sn_admin", Value: token, Path: "/", Expires: expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"admin": adminView{Username: username, CSRFToken: csrfToken}, "expires_at": expiresAt})
}

func (s *Server) handleAdminSession(w http.ResponseWriter, r *http.Request) {
	session := adminFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"admin":      adminView{Username: session.Username, CSRFToken: session.CSRFToken},
		"expires_at": session.ExpiresAt,
	})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("sn_admin")
	if err == nil && cookie.Value != "" {
		_ = s.store.DeleteAdminSession(r.Context(), security.SHA256Hex(cookie.Value))
	}
	s.clearAdminCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"status": "logged_out"})
}

type credentialsRequest struct {
	CurrentPassword string `json:"current_password"`
	Username        string `json:"username"`
	NewPassword     string `json:"new_password"`
}

// handleAdminUpdateCredentials 修改当前管理员的账号和密码。
// 必须校验当前密码，防止会话被劫持后直接改锁。
func (s *Server) handleAdminUpdateCredentials(w http.ResponseWriter, r *http.Request) {
	session := adminFrom(r)
	var input credentialsRequest
	if err := decodeJSON(w, r, 16<<10, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "提交内容格式不正确")
		return
	}
	if input.CurrentPassword == "" || len(input.CurrentPassword) > 72 {
		writeError(w, http.StatusBadRequest, "current_password_required", "请输入当前密码")
		return
	}
	ipHash := hashIP(s, r)
	if limit := s.loginUser.Allow(ipHash + ":credentials"); !limit.Allowed {
		rateHeaders(w, int(limit.RetryAfter.Seconds()))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}

	adminID, currentUsername, err := s.store.AuthenticateAdmin(r.Context(), session.Username, input.CurrentPassword)
	if errors.Is(err, store.ErrNotFound) {
		_ = security.CheckPassword(s.dummyHash, input.CurrentPassword)
		writeError(w, http.StatusUnauthorized, "invalid_current_password", "当前密码不正确")
		return
	}
	if err != nil {
		logInternal(s.logger, "verify admin password", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	if adminID != session.AdminID {
		writeError(w, http.StatusUnauthorized, "invalid_current_password", "当前密码不正确")
		return
	}

	username := strings.TrimSpace(input.Username)
	if username == "" {
		username = currentUsername
	}
	if !validAdminUsername(username, 3) {
		writeError(w, http.StatusBadRequest, "invalid_username", "账号需为 3 到 64 个字符，且不能包含空格或控制字符")
		return
	}

	var newPassword *string
	if input.NewPassword != "" {
		if len(input.NewPassword) < 12 || len(input.NewPassword) > 72 {
			writeError(w, http.StatusBadRequest, "invalid_password", "新密码长度需为 12 到 72 个字符")
			return
		}
		if input.NewPassword == input.CurrentPassword {
			writeError(w, http.StatusBadRequest, "invalid_password", "新密码不能与当前密码相同")
			return
		}
		value := input.NewPassword
		newPassword = &value
	}
	if username == currentUsername && newPassword == nil {
		writeError(w, http.StatusBadRequest, "no_changes", "账号和新密码都没有变化")
		return
	}

	keepToken := ""
	if cookie, cookieErr := r.Cookie("sn_admin"); cookieErr == nil && cookie.Value != "" {
		keepToken = security.SHA256Hex(cookie.Value)
	}
	if err := s.store.UpdateAdminCredentials(r.Context(), adminID, username, newPassword, keepToken); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "username_taken", "这个账号已被占用")
			return
		}
		logInternal(s.logger, "update admin credentials", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"admin":        adminView{Username: username, CSRFToken: session.CSRFToken},
		"password_set": newPassword != nil,
	})
}

// handleDevLogin 本地开发专用的免密登录：APP_ENV=development、DEV_LOGIN=true 且请求确实来自本机回环时，
// 直接为第一个管理员建立会话并跳转后台，省去在自动化窗口里反复输入账号密码。
// 两道防线缺一不可：路由注册前检查环境与开关，处理器内再用「真实客户端 IP」复核，
// 避免 Nginx 同机反代把所有公网请求都变成 127.0.0.1 时被外部访问。
func (s *Server) handleDevLogin(w http.ResponseWriter, r *http.Request) {
	if ip := security.ClientIP(r, s.cfg.TrustProxy); !security.IsLoopback(ip) {
		writeError(w, http.StatusForbidden, "forbidden", "仅限本机开发环境")
		return
	}
	// 第二道独立守卫，不依赖 TRUST_PROXY 配置：
	// 反向代理在转发时通常会写入 X-Forwarded-For。只要其中有任何非回环地址，
	// 说明请求经过了外部网络，即使 TRUST_PROXY 被误配为 false 也必须拒绝。
	for _, forwarded := range security.ForwardedForChain(r) {
		if !security.IsLoopback(forwarded) {
			writeError(w, http.StatusForbidden, "forbidden", "仅限本机开发环境")
			return
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !security.IsLoopback(host) {
		writeError(w, http.StatusForbidden, "forbidden", "仅限本机开发环境")
		return
	}
	// 第三道守卫：要求浏览器实际访问的是回环地址（Host 头）。即使反向代理
	// 一个转发头都不写、导致所有请求的 RemoteAddr 都变成 127.0.0.1，
	// 公网访客的 Host 仍是真实域名，这里会拒绝。
	if !security.IsLoopbackHost(r.Host) {
		writeError(w, http.StatusForbidden, "forbidden", "仅限本机开发环境")
		return
	}
	adminID, username, err := s.store.PrimaryAdmin(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "还没有管理员账号，请先初始化")
		return
	}
	if err != nil {
		logInternal(s.logger, "dev login lookup admin", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	token, err := security.RandomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	csrfToken, err := security.RandomHex(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	expiresAt := time.Now().Add(s.cfg.AdminSessionTTL)
	if err := s.store.CreateAdminSession(r.Context(), adminID, security.SHA256Hex(token), csrfToken, hashIP(s, r), expiresAt); err != nil {
		logInternal(s.logger, "dev login create session", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
		return
	}
	s.logger.Info("development auto login", "username", username, "remote", host)
	http.SetCookie(w, &http.Cookie{
		Name: "sn_admin", Value: token, Path: "/", Expires: expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/admin", http.StatusFound)
}
