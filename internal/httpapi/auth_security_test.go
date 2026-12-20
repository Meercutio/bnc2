package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/bc-mvp/internal/auth"
	"example.com/bc-mvp/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type authTestUsers struct {
	created []store.User
	lookups int
}

func (s *authTestUsers) CreateWithStats(_ context.Context, user store.User, _ int) error {
	s.created = append(s.created, user)
	return nil
}
func (s *authTestUsers) GetByEmail(_ context.Context, email string) (store.User, error) {
	s.lookups++
	for _, user := range s.created {
		if user.Email == email {
			return user, nil
		}
	}
	return store.User{}, store.ErrUserNotFound
}
func (s *authTestUsers) GetByID(context.Context, string) (store.User, error) {
	return store.User{}, store.ErrUserNotFound
}

func TestLoginLimitsRequestsBeforeDatabase(t *testing.T) {
	h := &AuthHandler{}
	for i := 0; i < 31; i++ {
		r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{}`))
		r.RemoteAddr = "192.0.2.10:1234"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Login(w, r)
		want := http.StatusBadRequest
		if i == 30 {
			want = http.StatusTooManyRequests
		}
		if w.Code != want {
			t.Fatalf("request %d: status=%d want=%d", i+1, w.Code, want)
		}
		if i == 30 && w.Header().Get("Retry-After") == "" {
			t.Fatal("rate response needs Retry-After")
		}
	}
}

func TestOneCharacterPasswordStillRegisters(t *testing.T) {
	users := &authTestUsers{}
	h := &AuthHandler{Users: users, Auth: auth.NewService([]byte("test-only-signing-key-for-unit-tests")), TokenTTL: time.Minute}
	r := httptest.NewRequest("POST", "/api/auth/register", strings.NewReader(`{"email":"audit@example.test","displayName":"audit","password":"x"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.Register(w, r)
	if w.Code != http.StatusCreated || len(users.created) != 1 {
		t.Fatalf("registration status=%d count=%d", w.Code, len(users.created))
	}
	if err := bcrypt.CompareHashAndPassword([]byte(users.created[0].PasswordHash), []byte("x")); err != nil {
		t.Fatal("one-character password no longer accepted")
	}
	r = httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":"audit@example.test","password":"x"}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.Login(w, r)
	if w.Code != http.StatusOK || len(w.Result().Cookies()) != 1 {
		t.Fatal("one-character login failed")
	}
}

func TestAccountLimitAcrossIPsAndRecovery(t *testing.T) {
	users := &authTestUsers{}
	h := &AuthHandler{Users: users}
	now := time.Now()
	h.protection().now = func() time.Time { return now }
	for i := 0; i < 11; i++ {
		r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":" AUDIT@EXAMPLE.TEST ","password":"x"}`))
		r.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", i+1)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Login(w, r)
		want := http.StatusUnauthorized
		if i == 10 {
			want = http.StatusTooManyRequests
		}
		if w.Code != want {
			t.Fatalf("attempt %d: status %d", i, w.Code)
		}
	}
	if users.lookups != 10 {
		t.Fatal("throttled request reached database")
	}
	now = now.Add(time.Minute)
	if !h.protection().allowAccount(httptest.NewRecorder(), "login", "audit@example.test") {
		t.Fatal("budget did not recover")
	}
}

func TestAuthLimitsBoundedAndConcurrent(t *testing.T) {
	h := &AuthHandler{}
	s := h.protection()
	now := time.Now()
	s.now = func() time.Time { return now }
	for i := 0; i < maxAuthKeys; i++ {
		if !s.allow(fmt.Sprint(i), 1) {
			t.Fatal("unexpected capacity limit")
		}
	}
	if s.allow("overflow", 1) || len(s.budgets) != maxAuthKeys {
		t.Fatal("unbounded limiter")
	}
	now = now.Add(time.Minute)
	if !s.allow("new-window", 1) || len(s.budgets) != 1 {
		t.Fatal("expired budgets did not recover capacity")
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted := 0
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.allow("concurrent", 10) {
				mu.Lock()
				accepted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if accepted != 10 {
		t.Fatalf("concurrent accepted=%d", accepted)
	}
	var releases []func()
	for i := 0; i < 4; i++ {
		release, ok := s.acquireHash(httptest.NewRecorder())
		if !ok {
			t.Fatal("missing hash slot")
		}
		releases = append(releases, release)
	}
	if _, ok := s.acquireHash(httptest.NewRecorder()); ok {
		t.Fatal("unbounded bcrypt concurrency")
	}
	for _, release := range releases {
		release()
	}
	if release, ok := s.acquireHash(httptest.NewRecorder()); !ok {
		t.Fatal("hash slot not released")
	} else {
		release()
	}
}

func TestAuthProxyIPBudgetsAreIndependent(t *testing.T) {
	p, _ := auth.ParseTrustedProxyCIDRs(auth.DefaultTrustedProxyCIDRs)
	h := &AuthHandler{TrustedProxies: p}
	s := h.protection()
	for i := 0; i < 30; i++ {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("X-Real-IP", "192.0.2.1")
		if !s.allowIP(httptest.NewRecorder(), r, "login") {
			t.Fatal("early limit")
		}
	}
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "127.0.0.1:5678"
	r.Header.Set("X-Real-IP", "192.0.2.2")
	if !s.allowIP(httptest.NewRecorder(), r, "login") {
		t.Fatal("clients share proxy budget")
	}
}

func TestRegistrationBudgets(t *testing.T) {
	h := &AuthHandler{}
	s := h.protection()
	for i := 0; i < 4; i++ {
		allowed := s.allowAccount(httptest.NewRecorder(), "register", "user@example.test")
		if allowed != (i < 3) {
			t.Fatal("wrong register account budget")
		}
	}
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	for i := 0; i < 11; i++ {
		if s.allowIP(httptest.NewRecorder(), r, "register") != (i < 10) {
			t.Fatal("wrong register IP budget")
		}
	}
}
