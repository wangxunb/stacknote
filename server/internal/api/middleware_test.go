package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"stacknote/internal/config"
)

func TestVisitorCookieIsSigned(t *testing.T) {
	server := &Server{cfg: config.Config{SessionSecret: "test-secret-value-with-enough-length"}}
	token := "0123456789abcdef0123456789abcdef"
	signed := server.signVisitorToken(token)
	if server.verifyVisitorCookie(signed) != token {
		t.Fatal("signed cookie should verify")
	}
	if server.verifyVisitorCookie(token) != "" {
		t.Fatal("unsigned cookie must be rejected so identities cannot be minted freely")
	}
	if server.verifyVisitorCookie(token+".deadbeef") != "" {
		t.Fatal("bad signature must be rejected")
	}

	var seen string
	handler := server.withVisitor(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = visitorFrom(r).Cookie
	}))

	request := httptest.NewRequest(http.MethodGet, "/api/tutorials", nil)
	request.AddCookie(&http.Cookie{Name: "sn_visitor", Value: signed})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if seen != token {
		t.Fatalf("signed cookie should be accepted, got %q", seen)
	}
	if len(recorder.Result().Cookies()) != 0 {
		t.Fatal("valid cookie should not be reissued")
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/tutorials", nil)
	request.AddCookie(&http.Cookie{Name: "sn_visitor", Value: token})
	handler.ServeHTTP(recorder, request)
	if seen == token {
		t.Fatal("unsigned cookie must not be trusted")
	}
	if len(recorder.Result().Cookies()) == 0 {
		t.Fatal("unsigned visitor cookie should be replaced with a signed one")
	}
}

func TestImageVariantPaths(t *testing.T) {
	base := "/media/images/2026/11/0123456789abcdef0123456789abcdef-960.jpg"
	paths := imageVariantPaths(base)
	if len(paths) != 3 {
		t.Fatalf("unexpected variants: %v", paths)
	}
	for _, want := range []string{
		"/media/images/2026/11/0123456789abcdef0123456789abcdef-480.jpg",
		"/media/images/2026/11/0123456789abcdef0123456789abcdef-960.jpg",
		"/media/images/2026/11/0123456789abcdef0123456789abcdef-1600.jpg",
	} {
		found := false
		for _, got := range paths {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing variant %s in %v", want, paths)
		}
	}
	// 原图宽度不是 480/960/1600 时也要覆盖到。
	odd := imageVariantPaths("/media/images/2026/11/0123456789abcdef0123456789abcdef-1200.png")
	if len(odd) != 4 {
		t.Fatalf("original-width variant should be included: %v", odd)
	}
	if got := imageVariantPaths("/media/images/2026/11/evil.png"); len(got) != 1 || got[0] != "/media/images/2026/11/evil.png" {
		t.Fatalf("non-upload path should only map to itself: %v", got)
	}
}
