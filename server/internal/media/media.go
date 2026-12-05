package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/disintegration/imaging"

	"stacknote/internal/security"
)

var ErrInvalidFile = errors.New("invalid file")

type Manager struct {
	root       string
	httpClient *http.Client
}

type ImageResult struct {
	URL      string            `json:"url"`
	Width    int               `json:"width"`
	Height   int               `json:"height"`
	Variants map[string]string `json:"variants"`
}

type SavedFile struct {
	StoredName string
	Size       int64
	MIMEType   string
}

func New(root string) (*Manager, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{"images", "avatars", "attachments"} {
		if err := os.MkdirAll(filepath.Join(abs, dir), 0o755); err != nil {
			return nil, fmt.Errorf("create storage directory: %w", err)
		}
	}
	return &Manager{
		root: abs,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (m *Manager) Root() string { return m.root }

func (m *Manager) SaveImage(header *multipart.FileHeader, src multipart.File, maxBytes int64, now time.Time) (ImageResult, error) {
	if header.Size <= 0 || header.Size > maxBytes {
		return ImageResult{}, ErrInvalidFile
	}
	data, err := io.ReadAll(io.LimitReader(src, maxBytes+1))
	if err != nil {
		return ImageResult{}, err
	}
	if int64(len(data)) > maxBytes {
		return ImageResult{}, ErrInvalidFile
	}
	contentType := http.DetectContentType(data)
	if contentType != "image/jpeg" && contentType != "image/png" {
		return ImageResult{}, ErrInvalidFile
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 {
		return ImageResult{}, ErrInvalidFile
	}
	if config.Width > 10000 || config.Height > 10000 || int64(config.Width)*int64(config.Height) > 40_000_000 {
		return ImageResult{}, ErrInvalidFile
	}
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return ImageResult{}, ErrInvalidFile
	}
	ext := ".jpg"
	format := imaging.JPEG
	if contentType == "image/png" {
		ext = ".png"
		format = imaging.PNG
	}
	random, err := randomName()
	if err != nil {
		return ImageResult{}, err
	}
	dir := filepath.Join(m.root, "images", now.Format("2006"), now.Format("01"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ImageResult{}, err
	}
	actualWidth := img.Bounds().Dx()
	targets := make([]int, 0, 3)
	for _, width := range []int{480, 960, 1600} {
		if width < actualWidth {
			targets = append(targets, width)
		}
	}
	targets = append(targets, min(actualWidth, 1600))
	targets = uniquePositive(targets)

	result := ImageResult{Variants: make(map[string]string), Width: actualWidth, Height: img.Bounds().Dy()}
	largestWidth := 0
	for _, width := range targets {
		resized := img
		if width < actualWidth {
			resized = imaging.Resize(img, width, 0, imaging.Lanczos)
		}
		name := fmt.Sprintf("%s-%d%s", random, width, ext)
		path := filepath.Join(dir, name)
		if err := writeImageAtomic(path, resized, format); err != nil {
			return ImageResult{}, err
		}
		public := "/media/images/" + now.Format("2006") + "/" + now.Format("01") + "/" + name
		result.Variants[strconv.Itoa(width)] = public
		if width > largestWidth {
			largestWidth = width
			result.URL = public
			result.Width = resized.Bounds().Dx()
			result.Height = resized.Bounds().Dy()
		}
	}
	return result, nil
}

func writeImageAtomic(path string, img image.Image, format imaging.Format) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if format == imaging.JPEG {
		err = imaging.Encode(tmp, img, format, imaging.JPEGQuality(84))
	} else {
		err = imaging.Encode(tmp, img, format)
	}
	if err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}

var allowedAttachmentExt = map[string]string{
	".zip": "application/zip", ".pdf": "application/pdf",
	".txt": "text/plain", ".md": "text/markdown", ".conf": "text/plain",
	".json": "application/json", ".yaml": "text/yaml", ".yml": "text/yaml",
	".gz": "application/gzip",
}

func (m *Manager) SaveAttachment(header *multipart.FileHeader, src multipart.File, maxBytes int64) (SavedFile, string, error) {
	original := safeOriginalName(header.Filename)
	ext := strings.ToLower(filepath.Ext(original))
	mimeType, ok := allowedAttachmentExt[ext]
	if !ok {
		return SavedFile{}, "", ErrInvalidFile
	}
	if header.Size <= 0 || header.Size > maxBytes {
		return SavedFile{}, "", ErrInvalidFile
	}
	prefix := make([]byte, 512)
	n, err := io.ReadFull(src, prefix)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return SavedFile{}, "", err
	}
	prefix = prefix[:n]
	if !validAttachmentMagic(ext, prefix) {
		return SavedFile{}, "", ErrInvalidFile
	}
	random, err := randomName()
	if err != nil {
		return SavedFile{}, "", err
	}
	stored := random + ext
	path := filepath.Join(m.root, "attachments", stored)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return SavedFile{}, "", err
	}
	defer file.Close()
	reader := io.MultiReader(bytes.NewReader(prefix), src)
	written, err := io.Copy(file, io.LimitReader(reader, maxBytes+1))
	if err != nil {
		_ = os.Remove(path)
		return SavedFile{}, "", err
	}
	if written > maxBytes {
		_ = os.Remove(path)
		return SavedFile{}, "", ErrInvalidFile
	}
	if err := file.Sync(); err != nil {
		_ = os.Remove(path)
		return SavedFile{}, "", err
	}
	return SavedFile{StoredName: stored, Size: written, MIMEType: mimeType}, original, nil
}

func (m *Manager) DeletePublicImage(publicPath string) error {
	const prefix = "/media/images/"
	if !strings.HasPrefix(publicPath, prefix) || strings.Contains(publicPath, "..") || strings.Contains(publicPath, `\`) {
		return ErrInvalidFile
	}
	relative := strings.TrimPrefix(publicPath, prefix)
	full := filepath.Join(m.root, "images", filepath.FromSlash(relative))
	base := filepath.Join(m.root, "images")
	checked, err := filepath.Rel(base, full)
	if err != nil || strings.HasPrefix(checked, "..") {
		return ErrInvalidFile
	}
	err = os.Remove(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// DeletePublicAvatar 删除某个缓存头像文件；publicPath 不是头像目录下的路径时拒绝执行。
func (m *Manager) DeletePublicAvatar(publicPath string) error {
	const prefix = "/media/avatars/"
	if !strings.HasPrefix(publicPath, prefix) || strings.Contains(publicPath, "..") || strings.Contains(publicPath, `\`) {
		return ErrInvalidFile
	}
	name := strings.TrimPrefix(publicPath, prefix)
	if name == "" || filepath.Base(name) != name {
		return ErrInvalidFile
	}
	err := os.Remove(filepath.Join(m.root, "avatars", name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (m *Manager) OpenAttachment(stored string) (*os.File, error) {
	if stored == "" || filepath.Base(stored) != stored || strings.ContainsAny(stored, `/\`) {
		return nil, ErrInvalidFile
	}
	return os.Open(filepath.Join(m.root, "attachments", stored))
}

func (m *Manager) DeleteAttachment(stored string) error {
	if stored == "" || filepath.Base(stored) != stored || strings.ContainsAny(stored, `/\`) {
		return ErrInvalidFile
	}
	err := os.Remove(filepath.Join(m.root, "attachments", stored))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func safeOriginalName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F {
			return -1
		}
		return r
	}, name)
	runes := []rune(name)
	if len(runes) > 180 {
		runes = runes[:180]
	}
	return string(runes)
}

func validAttachmentMagic(ext string, prefix []byte) bool {
	switch ext {
	case ".pdf":
		return bytes.HasPrefix(prefix, []byte("%PDF-"))
	case ".zip":
		return bytes.HasPrefix(prefix, []byte("PK\x03\x04")) || bytes.HasPrefix(prefix, []byte("PK\x05\x06"))
	case ".gz":
		return bytes.HasPrefix(prefix, []byte{0x1f, 0x8b})
	default:
		return !bytes.Contains(prefix, []byte{0})
	}
}

var qqPattern = regexp.MustCompile(`^[1-9][0-9]{4,10}$`)

// FetchQQAvatar 抓取 QQ 头像并落盘缓存。
// 文件名由 HMAC(QQ) 派生，而不是直接用 QQ 号：头像 URL 会随评论公开返回，
// 若文件名含 QQ 号就等于把「未公开」的 QQ 泄露给所有访客。
// 同一 QQ 重复评论时命中同一缓存文件，既不重复外网请求也不会无限堆积。
func (m *Manager) FetchQQAvatar(ctx context.Context, qq, secret string) (string, error) {
	if !qqPattern.MatchString(qq) {
		return "", nil
	}
	name := "qq-" + security.HMACHex(secret, "qq-avatar:"+qq) + ".jpg"
	path := filepath.Join(m.root, "avatars", name)
	public := "/media/avatars/" + name
	if stat, err := os.Stat(path); err == nil && stat.Mode().IsRegular() && stat.Size() > 0 {
		return public, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://q1.qlogo.cn/g?b=qq&nk="+qq+"&s=100", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "StackNote-Avatar/1.0")
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return "", nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil || len(data) == 0 || len(data) >= 512<<10 {
		return "", nil
	}
	contentType := http.DetectContentType(data)
	if contentType != "image/jpeg" && contentType != "image/png" {
		return "", nil
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 16 || config.Height < 16 || config.Width > 1024 || config.Height > 1024 {
		return "", nil
	}
	img, err := imaging.Decode(bytes.NewReader(data))
	if err != nil {
		return "", nil
	}
	avatar := imaging.Fill(img, 100, 100, imaging.Center, imaging.Lanczos)
	if err := writeImageAtomic(path, avatar, imaging.JPEG); err != nil {
		return "", nil
	}
	return public, nil
}

func randomName() (string, error) {
	raw, err := randomBytes(16)
	if err != nil {
		return "", err
	}
	const alphabet = "0123456789abcdef"
	result := make([]byte, len(raw)*2)
	for i, b := range raw {
		result[i*2] = alphabet[b>>4]
		result[i*2+1] = alphabet[b&0x0f]
	}
	return string(result), nil
}

func randomBytes(size int) ([]byte, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return nil, err
	}
	return value, nil
}

func uniquePositive(values []int) []int {
	seen := make(map[int]struct{}, len(values))
	result := make([]int, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
