package api

import (
	"bytes"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"stacknote/webembed"
)

func (s *Server) handleMedia(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requested := r.PathValue("path")
		if requested == "" || strings.Contains(requested, `\`) || strings.Contains(requested, "..") {
			http.NotFound(w, r)
			return
		}
		clean := filepath.Clean(filepath.FromSlash(requested))
		if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			http.NotFound(w, r)
			return
		}
		base := filepath.Join(s.media.Root(), kind)
		full := filepath.Join(base, clean)
		relative, err := filepath.Rel(base, full)
		if err != nil || strings.HasPrefix(relative, "..") {
			http.NotFound(w, r)
			return
		}
		file, err := os.Open(full)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		stat, err := file.Stat()
		if err != nil || !stat.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		contentType := mime.TypeByExtension(filepath.Ext(full))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, stat.Name(), stat.ModTime(), file)
	}
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/media/") {
		writeError(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "请求方法不支持")
		return
	}
	if s.cfg.WebDist == "" {
		s.serveEmbeddedSPA(w, r)
		return
	}
	dist, err := filepath.Abs(s.cfg.WebDist)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "前端目录配置无效")
		return
	}
	requested := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/")))
	full := filepath.Join(dist, requested)
	if requested != "." && !strings.HasPrefix(requested, "..") {
		if stat, statErr := os.Stat(full); statErr == nil && stat.Mode().IsRegular() {
			contentType := mime.TypeByExtension(filepath.Ext(full))
			if contentType != "" {
				w.Header().Set("Content-Type", contentType)
			}
			if strings.HasPrefix(requested, "assets"+string(filepath.Separator)) {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=300")
			}
			http.ServeFile(w, r, full)
			return
		}
	}
	index := filepath.Join(dist, "index.html")
	if _, err := os.Stat(index); errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "not_found", "前端入口不存在")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, index)
}

func (s *Server) serveEmbeddedSPA(w http.ResponseWriter, r *http.Request) {
	dist, err := fs.Sub(webembed.Dist, "dist")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "前端资源不可用")
		return
	}
	requested := path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if requested == "." {
		requested = "index.html"
	}
	if fs.ValidPath(requested) {
		if stat, statErr := fs.Stat(dist, requested); statErr == nil && stat.Mode().IsRegular() {
			data, readErr := fs.ReadFile(dist, requested)
			if readErr != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "前端资源读取失败")
				return
			}
			contentType := mime.TypeByExtension(path.Ext(requested))
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			w.Header().Set("Content-Type", contentType)
			if strings.HasPrefix(requested, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if requested == "index.html" {
				w.Header().Set("Cache-Control", "no-cache")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=300")
			}
			http.ServeContent(w, r, path.Base(requested), time.Time{}, bytes.NewReader(data))
			return
		}
	}
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "前端入口不存在")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
}
