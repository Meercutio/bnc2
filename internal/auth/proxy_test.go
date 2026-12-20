package auth

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPTrustBoundary(t *testing.T) {
	proxies, err := ParseTrustedProxyCIDRs(DefaultTrustedProxyCIDRs)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ peer, header, want string }{
		{"127.0.0.1:1234", "192.0.2.1", "192.0.2.1"},
		{"[::1]:1234", "::ffff:192.0.2.1", "192.0.2.1"},
		{"192.0.2.2:1234", "192.0.2.1", "192.0.2.2"},
		{"127.0.0.1:1234", "192.0.2.1, 192.0.2.2", "127.0.0.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-Real-IP", tc.header)
		r.Header.Set("X-Forwarded-For", "198.51.100.10")
		if got := ClientIP(r, proxies); got != tc.want {
			t.Errorf("peer=%s header=%s got=%s want=%s", tc.peer, tc.header, got, tc.want)
		}
	}
	if _, err := ParseTrustedProxyCIDRs("not-a-cidr"); err == nil {
		t.Fatal("invalid CIDR accepted")
	}
	if p, err := ParseTrustedProxyCIDRs(""); err != nil || len(p) != 0 {
		t.Fatal("empty configuration must disable proxy trust")
	}
}
