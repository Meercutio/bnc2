package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/bc-mvp/internal/auth"
)

func TestJSONRejectsSimpleContentType(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	var dst struct{}
	if err := decodeJSONBody(w, r, &dst); err == nil || w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain accepted: status=%d", w.Code)
	}
}

func TestBrowserMutationBoundary(t *testing.T) {
	proxies, _ := auth.ParseTrustedProxyCIDRs(auth.DefaultTrustedProxyCIDRs)
	for _, tc := range []struct {
		name, method, peer, origin, requested, site, proto string
		want                                               int
	}{
		{"safe GET", "GET", "192.0.2.1:1", "https://other.test", "", "", "", 204},
		{"form POST", "POST", "127.0.0.1:1", "", "", "", "", 403},
		{"headless POST", "POST", "192.0.2.1:1", "", "XMLHttpRequest", "", "", 204},
		{"same origin", "POST", "192.0.2.1:1", "http://game.test", "XMLHttpRequest", "same-origin", "", 204},
		{"proxy HTTPS", "POST", "127.0.0.1:1", "https://game.test", "XMLHttpRequest", "same-origin", "https", 204},
		{"forged proxy scheme", "POST", "192.0.2.1:1", "https://game.test", "XMLHttpRequest", "", "https", 403},
		{"wrong origin", "POST", "127.0.0.1:1", "https://other.test", "XMLHttpRequest", "", "https", 403},
		{"wrong port", "POST", "192.0.2.1:1", "http://game.test:8000", "XMLHttpRequest", "", "", 403},
		{"opaque origin", "POST", "127.0.0.1:1", "null", "XMLHttpRequest", "", "", 403},
		{"origin path", "POST", "127.0.0.1:1", "http://game.test/path", "XMLHttpRequest", "", "", 403},
		{"fetch metadata", "DELETE", "127.0.0.1:1", "", "XMLHttpRequest", "cross-site", "", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := BrowserMutations(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(204) }), proxies)
			r := httptest.NewRequest(tc.method, "http://game.test/", nil)
			r.RemoteAddr = tc.peer
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("X-Requested-With", tc.requested)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header.Set("X-Forwarded-Proto", tc.proto)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want || called != (tc.want == 204) {
				t.Fatalf("status=%d handler called=%v", w.Code, called)
			}
		})
	}
}

func TestProtectedAuthRequests(t *testing.T) {
	users := &authTestUsers{}
	h := &AuthHandler{Users: users}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/login", h.Login)
	mux.HandleFunc("/api/auth/logout", h.Logout)
	protected := BrowserMutations(mux, nil)
	for _, path := range []string{"/api/auth/login", "/api/auth/logout"} {
		r := httptest.NewRequest("POST", path, strings.NewReader(`{"email":"user@example.test","password":"x"}`))
		r.Header.Set("Origin", "https://attacker.test")
		r.Header.Set("Content-Type", "text/plain")
		w := httptest.NewRecorder()
		protected.ServeHTTP(w, r)
		if w.Code != 403 || users.lookups != 0 || len(w.Result().Cookies()) != 0 {
			t.Fatal("cross-origin auth changed state")
		}
	}
	r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":"user@example.test","password":"x"}`))
	r.Header.Set("X-Requested-With", "XMLHttpRequest")
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()
	protected.ServeHTTP(w, r)
	if w.Code != 401 || users.lookups != 1 {
		t.Fatal("legitimate client broken")
	}
}
