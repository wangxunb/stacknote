package api

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"stacknote/internal/config"
	"stacknote/webembed"
)

func TestEmbeddedFrontendServesSPAAndAssets(t *testing.T) {
	// 源码仓库里 server/webembed/dist 只有占位文件，真实前端由 build-release.sh 拷入。
	// 没有真实前端时跳过，避免 clone 后跑测试必挂；构建过发布物后这个测试会真正执行。
	if _, err := fs.Stat(webembed.Dist, "dist/index.html"); err != nil {
		t.Skip("embedded frontend not built; run ./build-release.sh first")
	}
	server := &Server{cfg: config.Config{WebDist: ""}}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()
	server.handleSPA(recorder, req)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "<title>栈引") {
		t.Fatalf("embedded index failed: %d %s", recorder.Code, recorder.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/tutorial/1", nil)
	recorder = httptest.NewRecorder()
	server.handleSPA(recorder, req)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "<title>栈引") {
		t.Fatalf("SPA fallback failed: %d", recorder.Code)
	}

	entries, err := fs.ReadDir(webembed.Dist, "dist/assets")
	if err != nil || len(entries) == 0 {
		t.Fatalf("embedded assets are missing: %v", err)
	}
	assetPath := "/assets/" + entries[0].Name()
	req = httptest.NewRequest(http.MethodGet, assetPath, nil)
	recorder = httptest.NewRecorder()
	server.handleSPA(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("embedded asset failed: %d", recorder.Code)
	}
	if !strings.Contains(recorder.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("hashed asset should be immutable, got %q", recorder.Header().Get("Cache-Control"))
	}

	req = httptest.NewRequest(http.MethodGet, "/api/not-found", nil)
	recorder = httptest.NewRecorder()
	server.handleSPA(recorder, req)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("unknown API should not fall back to SPA: %d", recorder.Code)
	}
}
