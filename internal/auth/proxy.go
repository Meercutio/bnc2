package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

const DefaultTrustedProxyCIDRs = "127.0.0.1/32,::1/128"

func ParseTrustedProxyCIDRs(raw string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	if strings.TrimSpace(raw) == "" {
		return prefixes, nil
	}
	for _, value := range strings.Split(raw, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
		prefixes = append(prefixes, p.Masked())
	}
	return prefixes, nil
}

func peerIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, _ := netip.ParseAddr(host)
	return ip.Unmap()
}

func IsTrustedProxy(r *http.Request, prefixes []netip.Prefix) bool {
	ip := peerIP(r)
	for _, p := range prefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func ClientIP(r *http.Request, prefixes []netip.Prefix) string {
	// nginx overwrites X-Real-IP; an arbitrary X-Forwarded-For chain is not trusted.
	if IsTrustedProxy(r, prefixes) {
		if ip, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
			return ip.Unmap().String()
		}
	}
	return peerIP(r).String()
}
