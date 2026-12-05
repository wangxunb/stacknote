package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"stacknote/internal/security"
	"stacknote/internal/store"
)

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(value []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(value)
	w.bytes += n
	return n, err
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID, _ := security.RandomHex(8)
		w.Header().Set("X-Request-ID", requestID)
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		s.logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status,
			"bytes", sw.bytes, "duration_ms", time.Since(start).Milliseconds(), "request_id", requestID)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("panic recovered", "method", r.Method, "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("X-Permitted-Cross-Domain-Policies", "none")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		if s.cfg.CookieSecure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) originGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
		if origin != "" && !s.allowedOrigin(origin, r) {
			writeError(w, http.StatusForbidden, "origin_rejected", "请求来源无效")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) allowedOrigin(origin string, r *http.Request) bool {
	for _, allowed := range s.cfg.AppOrigins {
		if security.Equal(origin, strings.TrimRight(allowed, "/")) {
			return true
		}
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return security.Equal(parsed.Host, r.Host)
}

func (s *Server) withVisitor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if cookie, err := r.Cookie("sn_visitor"); err == nil {
			token = s.verifyVisitorCookie(cookie.Value)
		}
		if token == "" {
			var err error
			token, err = security.RandomToken(32)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name: "sn_visitor", Value: s.signVisitorToken(token), Path: "/", MaxAge: 365 * 24 * 60 * 60,
				HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
			})
		}
		identity := visitorIdentity{Cookie: token, Hash: security.HMACHex(s.cfg.SessionSecret, "visitor:"+token)}
		ctx := context.WithValue(r.Context(), visitorContextKey, identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// signVisitorToken 给访客标识加 HMAC 签名。cookie 未签名时任何人都能随意伪造新身份，
// 从而绕过阅读量与点赞的按访客去重。
func (s *Server) signVisitorToken(token string) string {
	return token + "." + security.HMACHex(s.cfg.SessionSecret, "visitor-cookie:"+token)
}

// verifyVisitorCookie 校验签名并返回原始 token；签名缺失或不匹配时返回空字符串。
func (s *Server) verifyVisitorCookie(value string) string {
	token, signature, ok := strings.Cut(value, ".")
	if !ok || len(token) < 32 || len(token) > 128 || len(signature) != 64 {
		return ""
	}
	expected := security.HMACHex(s.cfg.SessionSecret, "visitor-cookie:"+token)
	if !security.Equal(signature, expected) {
		return ""
	}
	return token
}

func visitorFrom(r *http.Request) visitorIdentity {
	identity, _ := r.Context().Value(visitorContextKey).(visitorIdentity)
	return identity
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("sn_admin")
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "请先登录")
			return
		}
		tokenHash := security.SHA256Hex(cookie.Value)
		session, err := s.store.GetAdminSession(r.Context(), tokenHash, time.Now())
		if err == store.ErrNotFound {
			s.clearAdminCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthorized", "登录已过期，请重新登录")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			header := r.Header.Get("X-CSRF-Token")
			if header == "" || !security.Equal(header, session.CSRFToken) {
				writeError(w, http.StatusForbidden, "csrf_failed", "安全校验失败，请刷新页面后重试")
				return
			}
		}
		s.store.TouchAdminSession(r.Context(), tokenHash)
		ctx := context.WithValue(r.Context(), adminContextKey, session)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func adminFrom(r *http.Request) store.AdminSession {
	session, _ := r.Context().Value(adminContextKey).(store.AdminSession)
	return session
}

func (s *Server) clearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: "sn_admin", Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(1, 0),
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

func hashIP(s *Server, r *http.Request) string {
	ip := security.ClientIP(r, s.cfg.TrustProxy)
	return security.HMACHex(s.cfg.SessionSecret, "ip:"+ip)
}

func rateHeaders(w http.ResponseWriter, seconds int) {
	if seconds > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
	}
}

func logInternal(logger *slog.Logger, message string, err error) {
	if err != nil {
		logger.Error(message, "error", err.Error())
	}
}
