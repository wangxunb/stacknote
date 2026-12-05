package security

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "correct-horse-battery") {
		t.Fatal("valid password was rejected")
	}
	if CheckPassword(hash, "wrong-password") {
		t.Fatal("invalid password was accepted")
	}
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("short password should fail")
	}
}

func TestLimiter(t *testing.T) {
	limiter := NewLimiter(2, time.Minute)
	if !limiter.Allow("a").Allowed || !limiter.Allow("a").Allowed {
		t.Fatal("first two requests should pass")
	}
	if limiter.Allow("a").Allowed {
		t.Fatal("third request should be blocked")
	}
	if !limiter.Allow("b").Allowed {
		t.Fatal("different key should not be blocked")
	}
}

func TestLimiterConcurrentAccess(t *testing.T) {
	limiter := NewLimiter(1000, time.Minute)
	var wg sync.WaitGroup
	for worker := 0; worker < 32; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				limiter.Allow(fmt.Sprintf("key-%d-%d", worker, i%5))
			}
		}(worker)
	}
	wg.Wait()
}

func TestLimiterEntryCap(t *testing.T) {
	limiter := NewLimiter(5, time.Minute)
	for i := 0; i < maxLimiterEntries+500; i++ {
		limiter.Allow(fmt.Sprintf("distinct-%d", i))
	}
	limiter.mu.Lock()
	size := len(limiter.items)
	limiter.mu.Unlock()
	if size > maxLimiterEntries {
		t.Fatalf("limiter map grew past its cap: %d", size)
	}
}

func TestClientIPUsesRightmostForwardedEntry(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.5:1234"
	request.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9")
	if got := ClientIP(request, true); got != "203.0.113.9" {
		t.Fatalf("spoofable leftmost entry must not be trusted, got %q", got)
	}
	if got := ClientIP(request, false); got != "10.0.0.5" {
		t.Fatalf("untrusted proxy should fall back to RemoteAddr, got %q", got)
	}
}

func TestIsLoopbackHost(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1":                true,
		"127.0.0.1:8080":           true,
		"localhost":                true,
		"localhost:8080":           true,
		"LOCALHOST":                true,
		"::1":                      true,
		"[::1]:8080":               true,
		"127.0.0.2":                true,
		"tutorial.example.com":     false,
		"tutorial.example.com:443": false,
		"":                         false,
		"0.0.0.0":                  false,
		"10.0.0.5":                 false,
	}
	for host, want := range cases {
		if got := IsLoopbackHost(host); got != want {
			t.Errorf("IsLoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestForwardedForChain(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.5")
	request.Header.Set("X-Real-IP", "198.51.100.7")
	chain := ForwardedForChain(request)
	if len(chain) != 3 || chain[0] != "203.0.113.9" || chain[2] != "198.51.100.7" {
		t.Fatalf("unexpected chain: %v", chain)
	}
	empty := ForwardedForChain(httptest.NewRequest(http.MethodGet, "/", nil))
	if len(empty) != 0 {
		t.Fatalf("expected no forwarded IPs, got %v", empty)
	}
}
