package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"stacknote/internal/config"
	"stacknote/internal/media"
	"stacknote/internal/store"
)

func TestAPIIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN is not set")
	}
	defer cleanupIntegrationData(t, dsn)
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	storage := t.TempDir()
	manager, err := media.New(storage)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		Environment: "development", DBDSN: dsn, SessionSecret: strings.Repeat("s", 40),
		CookieSecure: false, StorageDir: storage, AdminSessionTTL: time.Hour,
		MaxImageBytes: 5 << 20, MaxAttachBytes: 5 << 20,
	}
	app := New(cfg, st, manager, logger)
	ts := httptest.NewServer(app.Handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	username := fmt.Sprintf("t%d", time.Now().UnixNano())
	password := "integration-pass-123"
	if err := st.CreateAdmin(t.Context(), username, password); err != nil {
		t.Fatal(err)
	}
	loginStatus, login := requestJSON(t, client, http.MethodPost, ts.URL+"/api/admin/login", map[string]any{"username": username, "password": password}, "")
	if loginStatus != http.StatusOK {
		t.Fatalf("login failed: %d %v", loginStatus, login)
	}
	csrf := nestedString(t, login, "data", "admin", "csrf_token")
	if csrf == "" {
		t.Fatal("csrf token missing")
	}

	status, _ := requestJSON(t, client, http.MethodPost, ts.URL+"/api/admin/categories", map[string]any{"name": "测试分类" + username, "description": "test", "sort_order": 1}, "")
	if status != http.StatusForbidden {
		t.Fatalf("admin mutation without CSRF should be 403, got %d", status)
	}

	status, category := requestJSON(t, client, http.MethodPost, ts.URL+"/api/admin/categories", map[string]any{"name": "测试分类" + username, "description": "test", "sort_order": 1}, csrf)
	if status != http.StatusCreated {
		t.Fatalf("create category: %d %v", status, category)
	}
	categoryID := nestedNumber(t, category, "data", "id")
	status, _ = requestJSON(t, client, http.MethodPut, fmt.Sprintf("%s/api/admin/categories/%d", ts.URL, categoryID), map[string]any{"name": "测试分类" + username, "description": "test", "sort_order": 1}, csrf)
	if status != http.StatusOK {
		t.Fatalf("unchanged category update should be idempotent, got %d", status)
	}
	status, tag := requestJSON(t, client, http.MethodPost, ts.URL+"/api/admin/tags", map[string]any{"name": "测试标签" + username}, csrf)
	if status != http.StatusCreated {
		t.Fatalf("create tag: %d %v", status, tag)
	}
	tagID := nestedNumber(t, tag, "data", "id")

	payload := map[string]any{
		"title": "集成测试教程 " + username, "summary": "用于验证完整 API 流程的安全教程摘要。",
		"content_html": `<h2>开始</h2><p>这是一段足够长的正文内容，用来验证发布、阅读、评论和附件流程。</p><script>alert(1)</script><p><span class="text-lg">安全字号</span></p>`,
		"category_id":  categoryID, "tag_ids": []uint64{uint64(tagID)}, "cover_url": "", "status": 1, "featured": true,
	}
	status, created := requestJSON(t, client, http.MethodPost, ts.URL+"/api/admin/tutorials", payload, csrf)
	if status != http.StatusCreated {
		t.Fatalf("create tutorial: %d %v", status, created)
	}
	tutorialID := nestedNumber(t, created, "data", "id")
	if tutorialID == 0 {
		t.Fatal("tutorial id missing")
	}

	status, detail := requestJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/tutorials/%d", ts.URL, tutorialID), nil, "")
	if status != http.StatusOK {
		t.Fatalf("get tutorial: %d %v", status, detail)
	}
	content := nestedString(t, detail, "data", "content_html")
	if strings.Contains(content, "<script") || !strings.Contains(content, "text-lg") {
		t.Fatalf("content sanitization failed: %s", content)
	}
	views := nestedNumber(t, detail, "data", "views")
	status, second := requestJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/tutorials/%d", ts.URL, tutorialID), nil, "")
	if status != http.StatusOK || nestedNumber(t, second, "data", "views") != views+1 {
		t.Fatalf("every open should count a view: first=%d second=%v", views, second)
	}

	status, liked := requestJSON(t, client, http.MethodPost, fmt.Sprintf("%s/api/tutorials/%d/like", ts.URL, tutorialID), nil, "")
	if status != http.StatusOK || nestedBool(t, liked, "data", "liked") != true {
		t.Fatalf("like failed: %d %v", status, liked)
	}
	status, unliked := requestJSON(t, client, http.MethodPost, fmt.Sprintf("%s/api/tutorials/%d/like", ts.URL, tutorialID), nil, "")
	if status != http.StatusOK || nestedBool(t, unliked, "data", "liked") != false {
		t.Fatalf("unlike failed: %d %v", status, unliked)
	}

	status, submitted := requestJSON(t, client, http.MethodPost, fmt.Sprintf("%s/api/tutorials/%d/comments", ts.URL, tutorialID), map[string]any{"content": "这是一条有意义的测试评论。", "nickname": "测试读者", "qq": "", "website": ""}, "")
	if status != http.StatusAccepted {
		t.Fatalf("submit comment: %d %v", status, submitted)
	}
	status, comments := requestJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/tutorials/%d/comments", ts.URL, tutorialID), nil, "")
	if status != http.StatusOK || nestedNumber(t, comments, "data", "total") != 0 {
		t.Fatalf("pending comment should not be public: %d %v", status, comments)
	}
	status, pending := requestJSON(t, client, http.MethodGet, ts.URL+"/api/admin/comments?status=pending", nil, "")
	if status != http.StatusOK {
		t.Fatalf("admin comments: %d %v", status, pending)
	}
	commentID := firstArrayItemNumber(t, pending, "data", "items", "id")
	if commentID == 0 {
		t.Fatalf("pending comment not found: %v", pending)
	}
	status, _ = requestJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/admin/comments/%d/status", ts.URL, commentID), map[string]any{"status": 1}, csrf)
	if status != http.StatusOK {
		t.Fatalf("approve comment: %d", status)
	}
	status, comments = requestJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/tutorials/%d/comments", ts.URL, tutorialID), nil, "")
	if status != http.StatusOK || nestedNumber(t, comments, "data", "total") != 1 {
		t.Fatalf("approved comment should be public: %d %v", status, comments)
	}

	imageID := uploadTestImage(t, client, ts.URL, csrf)
	if imageID == "" {
		t.Fatal("image upload returned empty URL")
	}
	resp, err := client.Get(ts.URL + imageID)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		t.Fatalf("uploaded image is not served: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	attachmentID := uploadTestAttachment(t, client, ts.URL, csrf, tutorialID)
	resp, err = client.Get(fmt.Sprintf("%s/api/attachments/%d/download", ts.URL, attachmentID))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "PK\x03\x04demo" || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("attachment download failed: %d %q %s", resp.StatusCode, body, resp.Header.Get("Content-Disposition"))
	}

	resp, err = client.Get(fmt.Sprintf("%s/api/admin/attachments/%d/download", ts.URL, attachmentID))
	if err != nil {
		t.Fatal(err)
	}
	adminBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(adminBody) != "PK\x03\x04demo" {
		t.Fatalf("admin attachment download failed: %d %q", resp.StatusCode, adminBody)
	}

	unauth := &http.Client{Timeout: 5 * time.Second}
	status, _ = requestJSON(t, unauth, http.MethodGet, ts.URL+"/api/admin/stats", nil, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("unauth admin stats should be 401, got %d", status)
	}
}

func requestJSON(t *testing.T, client *http.Client, method, url string, body any, csrf string) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&decoded)
	return resp.StatusCode, decoded
}

func nestedString(t *testing.T, value map[string]any, keys ...string) string {
	t.Helper()
	item := nestedValue(t, value, keys...)
	text, _ := item.(string)
	return text
}

func nestedNumber(t *testing.T, value map[string]any, keys ...string) int64 {
	t.Helper()
	item := nestedValue(t, value, keys...)
	switch number := item.(type) {
	case float64:
		return int64(number)
	case int64:
		return number
	default:
		t.Fatalf("expected number at %v, got %#v", keys, item)
		return 0
	}
}

func nestedBool(t *testing.T, value map[string]any, keys ...string) bool {
	t.Helper()
	item := nestedValue(t, value, keys...)
	result, _ := item.(bool)
	return result
}

func nestedValue(t *testing.T, value map[string]any, keys ...string) any {
	t.Helper()
	var current any = value
	for _, key := range keys {
		object, ok := current.(map[string]any)
		if !ok {
			t.Fatalf("expected object at %s", key)
		}
		current = object[key]
	}
	return current
}

func firstArrayItemNumber(t *testing.T, value map[string]any, keys ...string) int64 {
	t.Helper()
	items, ok := nestedValue(t, value, keys[:len(keys)-1]...).([]any)
	if !ok || len(items) == 0 {
		return 0
	}
	object, ok := items[0].(map[string]any)
	if !ok {
		return 0
	}
	number, _ := object[keys[len(keys)-1]].(float64)
	return int64(number)
}

func uploadTestImage(t *testing.T, client *http.Client, base, csrf string) string {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("image", "screen.png")
	img := image.NewNRGBA(image.Rect(0, 0, 80, 60))
	for i := 0; i < 80*60; i++ {
		img.Pix[i*4] = 20
		img.Pix[i*4+1] = 90
		img.Pix[i*4+2] = 70
		img.Pix[i*4+3] = 255
	}
	_ = png.Encode(part, img)
	writer.Close()
	req, _ := http.NewRequest(http.MethodPost, base+"/api/admin/uploads/images", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&decoded)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload image: %d %v", resp.StatusCode, decoded)
	}
	return nestedString(t, decoded, "data", "url")
}

func uploadTestAttachment(t *testing.T, client *http.Client, base, csrf string, tutorialID int64) int64 {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("tutorial_id", strconv.FormatInt(tutorialID, 10))
	part, _ := writer.CreateFormFile("file", "demo.zip")
	_, _ = part.Write([]byte("PK\x03\x04demo"))
	writer.Close()
	req, _ := http.NewRequest(http.MethodPost, base+"/api/admin/attachments", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&decoded)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload attachment: %d %v", resp.StatusCode, decoded)
	}
	return nestedNumber(t, decoded, "data", "id")
}

func cleanupIntegrationData(t *testing.T, dsn string) {
	t.Helper()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Logf("integration cleanup open failed: %v", err)
		return
	}
	defer db.Close()
	statements := []string{
		`DELETE FROM tutorials WHERE title LIKE '集成测试教程 t%'`,
		`DELETE FROM categories WHERE name LIKE '测试分类t%'`,
		`DELETE FROM tags WHERE name LIKE '测试标签t%'`,
		`DELETE FROM admin_users WHERE username REGEXP '^t[0-9]+$'`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Logf("integration cleanup failed: %v", err)
		}
	}
}
