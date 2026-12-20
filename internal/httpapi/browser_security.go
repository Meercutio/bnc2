package httpapi

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"example.com/bc-mvp/internal/auth"
)

func BrowserMutations(next http.Handler, proxies []netip.Prefix) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		// A non-simple header prevents form/no-cors requests from mutating cookie sessions.
		if r.Header.Get("X-Requested-With") != "XMLHttpRequest" || strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
			writeError(w, http.StatusForbidden, "csrf_rejected", "same-origin request required")
			return
		}
		if raw := r.Header.Get("Origin"); raw != "" {
			origin, err := url.Parse(raw)
			scheme := "http"
			if r.TLS != nil || (auth.IsTrustedProxy(r, proxies) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")) {
				scheme = "https"
			}
			if err != nil || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || origin.Scheme != scheme || !strings.EqualFold(origin.Host, r.Host) {
				writeError(w, http.StatusForbidden, "csrf_rejected", "same-origin request required")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
