package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"example.com/bc-mvp/internal/auth"
)

const authWindow = time.Minute
const maxAuthKeys = 4096

type authBudget struct {
	count   int
	expires time.Time
}

type authSecurity struct {
	mu        sync.Mutex
	budgets   map[string]authBudget
	nextSweep time.Time
	now       func() time.Time
	hashing   chan struct{}
	proxies   []netip.Prefix
}

func (h *AuthHandler) protection() *authSecurity {
	h.securityOnce.Do(func() {
		h.security = &authSecurity{budgets: make(map[string]authBudget), now: time.Now,
			hashing: make(chan struct{}, 4), proxies: append([]netip.Prefix(nil), h.TrustedProxies...)}
	})
	return h.security
}

func (s *authSecurity) allow(key string, limit int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if !now.Before(s.nextSweep) {
		for key, budget := range s.budgets {
			if !now.Before(budget.expires) {
				delete(s.budgets, key)
			}
		}
		s.nextSweep = now.Add(authWindow)
	}
	b, exists := s.budgets[key]
	if exists && !now.Before(b.expires) {
		b = authBudget{}
	}
	if b.count == 0 {
		if !exists && len(s.budgets) >= maxAuthKeys {
			return false
		}
		b.expires = now.Add(authWindow)
	}
	if b.count >= limit {
		return false
	}
	b.count++
	s.budgets[key] = b
	return true
}

func authThrottled(w http.ResponseWriter, retry string) {
	w.Header().Set("Retry-After", retry)
	writeError(w, http.StatusTooManyRequests, "rate_limited", "too many authentication attempts")
}

func (s *authSecurity) allowIP(w http.ResponseWriter, r *http.Request, route string) bool {
	limit := 30
	if route == "register" {
		limit = 10
	}
	if !s.allow(route+":ip:"+auth.ClientIP(r, s.proxies), limit) {
		authThrottled(w, "60")
		return false
	}
	return true
}

func (s *authSecurity) allowAccount(w http.ResponseWriter, route, email string) bool {
	digest := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	limit := 10
	if route == "register" {
		limit = 3
	}
	if !s.allow(route+":account:"+hex.EncodeToString(digest[:]), limit) {
		authThrottled(w, "60")
		return false
	}
	return true
}

func (s *authSecurity) acquireHash(w http.ResponseWriter) (func(), bool) {
	// Bound expensive password work without keeping an unbounded waiting queue.
	select {
	case s.hashing <- struct{}{}:
		return func() { <-s.hashing }, true
	default:
		authThrottled(w, "1")
		return nil, false
	}
}
