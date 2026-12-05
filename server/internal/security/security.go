package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

func HashPassword(password string) (string, error) {
	if len(password) < 12 || len(password) > 72 {
		return "", fmt.Errorf("password length must be 12-72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func RandomToken(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func RandomHex(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func SHA256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func HMACHex(secret, value string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func Equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// ClientIP 返回调用方 IP。
// 信任代理时取 X-Forwarded-For 最右侧的合法地址：Nginx 用 $remote_addr 覆盖该头，
// 即使客户端自行携带伪造值，最右侧一项仍由代理写入。取最左侧会被客户端伪造绕过限流。
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(forwarded) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(forwarded[i])
			if net.ParseIP(candidate) != nil {
				return candidate
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && net.ParseIP(host) != nil {
		return host
	}
	if net.ParseIP(r.RemoteAddr) != nil {
		return r.RemoteAddr
	}
	return "unknown"
}

// IsLoopback 判断地址是否为本机回环（127.0.0.0/8 或 ::1）。
// 空字符串、localhost 字样以及解析失败的值一律视为非回环，避免被伪造头绕过。
func IsLoopback(ip string) bool {
	parser := net.ParseIP(strings.TrimSpace(ip))
	if parser == nil {
		return false
	}
	return parser.IsLoopback()
}

// ForwardedForChain 返回 X-Forwarded-For 中所有合法的 IP，
// 供调用方在「是否经过了外部网络」这类判断中使用（包括代理被误配 TRUST_PROXY=false 的情形）。
func ForwardedForChain(r *http.Request) []string {
	result := make([]string, 0, 4)
	for _, part := range strings.Split(r.Header.Get("X-Forwarded-For"), ",") {
		candidate := strings.TrimSpace(part)
		if candidate != "" && net.ParseIP(candidate) != nil {
			result = append(result, candidate)
		}
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" && net.ParseIP(realIP) != nil {
		result = append(result, realIP)
	}
	return result
}

// IsLoopbackHost 判断请求的 Host 头是否指向本机（127.0.0.1 / ::1 / localhost）。
// 这是不依赖反向代理配置的最后一道防线：代理漏写转发头时，Host 仍是真实域名。
func IsLoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	// Host 可能带端口（127.0.0.1:8080、[::1]:8080），也可能不带。
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	parser := net.ParseIP(host)
	return parser != nil && parser.IsLoopback()
}

type LimitResult struct {
	Allowed    bool
	RetryAfter time.Duration
}

type bucket struct {
	start time.Time
	count int
}

type Limiter struct {
	limit  int
	window time.Duration
	mu     sync.Mutex
	items  map[string]bucket
}

func NewLimiter(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, items: make(map[string]bucket)}
}

// Allow 在 HTTP handler 中会被并发调用，items 必须加锁保护。
// 未加锁时并发写 map 会触发 runtime 的 fatal error（不可被 recover 捕获），直接杀死进程。
func (l *Limiter) Allow(key string) LimitResult {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.items[key]
	if !ok || now.Sub(entry.start) >= l.window {
		l.items[key] = bucket{start: now, count: 1}
		if len(l.items) > maxLimiterEntries {
			l.pruneLocked(now)
			if len(l.items) > maxLimiterEntries {
				// 极端情况下清理后仍然超限（大量身份同时在窗口内），
				// 丢弃最旧的条目以保证内存有界。
				l.evictOldestLocked(maxLimiterEntries / 10)
			}
		}
		return LimitResult{Allowed: true}
	}
	if entry.count >= l.limit {
		return LimitResult{Allowed: false, RetryAfter: l.window - now.Sub(entry.start)}
	}
	entry.count++
	l.items[key] = entry
	return LimitResult{Allowed: true}
}

const maxLimiterEntries = 10000

func (l *Limiter) pruneLocked(now time.Time) {
	for key, entry := range l.items {
		if now.Sub(entry.start) >= l.window {
			delete(l.items, key)
		}
	}
}

// evictOldestLocked 在条目数量超过上限时按开始时间淘汰最旧的一批，
// 防止攻击者用大量唯一 key 把内存撑爆。
func (l *Limiter) evictOldestLocked(count int) {
	if count < 1 {
		return
	}
	type candidate struct {
		key   string
		start time.Time
	}
	entries := make([]candidate, 0, len(l.items))
	for key, entry := range l.items {
		entries = append(entries, candidate{key: key, start: entry.start})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].start.Before(entries[j].start) })
	limit := count
	if limit > len(entries) {
		limit = len(entries)
	}
	for _, entry := range entries[:limit] {
		delete(l.items, entry.key)
	}
}
