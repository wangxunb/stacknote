package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"stacknote/internal/config"
	"stacknote/internal/security"
)

func TestHandlerRegistrationDoesNotPanic(t *testing.T) {
	server := &Server{
		cfg:          config.Config{SessionSecret: "x"},
		logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		loginIP:      security.NewLimiter(1, 0),
		loginUser:    security.NewLimiter(1, 0),
		commentRate:  security.NewLimiter(1, 0),
		likeRate:     security.NewLimiter(1, 0),
		viewRate:     security.NewLimiter(1, 0),
		downloadRate: security.NewLimiter(1, 0),
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Handler() panicked: %v", r)
		}
	}()
	_ = server.Handler()
}

// TestDevLoginRequiresExplicitOptIn 防止免密登录被意外暴露：
// 未开启 DEV_LOGIN 时不注册路由，开启后也只接受本机回环。
func TestDevLoginRequiresExplicitOptIn(t *testing.T) {
	base := func(cfg config.Config) *Server {
		return &Server{
			cfg:          cfg,
			logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
			loginIP:      security.NewLimiter(1, 0),
			loginUser:    security.NewLimiter(1, 0),
			commentRate:  security.NewLimiter(1, 0),
			likeRate:     security.NewLimiter(1, 0),
			viewRate:     security.NewLimiter(1, 0),
			downloadRate: security.NewLimiter(1, 0),
		}
	}

	// 默认关闭：/dev-login 不能建立会话。没有内嵌前端时这里会落到 404，
	// 有前端时会落到 SPA 兜底返回 200——两种都不算错，关键是不能发出 sn_admin Cookie。
	disabled := base(config.Config{SessionSecret: "x", Environment: "development", DevLogin: false})
	req := httptest.NewRequest(http.MethodGet, "/dev-login", nil)
	recorder := httptest.NewRecorder()
	disabled.Handler().ServeHTTP(recorder, req)
	for _, c := range recorder.Result().Cookies() {
		if c.Name == "sn_admin" && c.Value != "" {
			t.Fatalf("dev-login must not create an admin session when DEV_LOGIN is off")
		}
	}
	if strings.Contains(recorder.Body.String(), `"csrf_token"`) {
		t.Fatalf("dev-login must be inert when DEV_LOGIN is off, got body %s", recorder.Body.String())
	}

	// 开启后，来自非回环的请求必须被拒绝。两种情形都要挡住：
	// 1) TRUST_PROXY=true 时按真实客户端 IP 判断；
	// 2) TRUST_PROXY=false（被误配）时，仍要因 X-Forwarded-For/X-Real-IP 含外部地址而拒绝。
	req = httptest.NewRequest(http.MethodGet, "/dev-login", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	enabled := base(config.Config{SessionSecret: "x", Environment: "development", DevLogin: true, TrustProxy: true})
	recorder = httptest.NewRecorder()
	enabled.handleDevLogin(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("dev-login must reject proxied public clients (trustProxy=true), got %d", recorder.Code)
	}

	// TRUST_PROXY 被误配为 false 时，X-Real-IP 也必须是防线
	misconfigured := base(config.Config{SessionSecret: "x", Environment: "development", DevLogin: true, TrustProxy: false})
	req = httptest.NewRequest(http.MethodGet, "/dev-login", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("X-Real-IP", "203.0.113.9")
	recorder = httptest.NewRecorder()
	misconfigured.handleDevLogin(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("dev-login must reject proxied clients even when TRUST_PROXY is misconfigured, got %d", recorder.Code)
	}

	// 最坏情形：反向代理一个转发头都不写，RemoteAddr 与 ClientIP 都成了 127.0.0.1。
	// 此时只能靠 Host 头挡住公网访客。
	stripped := base(config.Config{SessionSecret: "x", Environment: "development", DevLogin: true, TrustProxy: true})
	req = httptest.NewRequest(http.MethodGet, "http://tutorial.example.com/dev-login", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	recorder = httptest.NewRecorder()
	stripped.handleDevLogin(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("dev-login must reject non-loopback Host even without any forwarded headers, got %d", recorder.Code)
	}
}
