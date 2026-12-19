package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestLogin(t *testing.T) {
	const secret = "test-signing-material"
	db := openAuthTestDB(t, filepath.Join(t.TempDir(), "users.db"))
	service := NewAuthService(NewAuthRepository(db), secret)
	if _, err := service.BootstrapAdmin("operator", "correct-password"); err != nil {
		t.Fatal(err)
	}
	if cost, err := bcrypt.Cost([]byte(dummyPasswordHash)); err != nil || cost != bcrypt.DefaultCost {
		t.Fatalf("dummy bcrypt cost = %d, %v", cost, err)
	}
	handler := NewAuthHandler(service)
	login := func(body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		handler.Login(w, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("login status = %d, want %d", w.Code, status)
		}
		return w
	}
	unknown := login(`{"username":"missing","password":"incorrect"}`, http.StatusUnauthorized)
	wrong := login(`{"username":"operator","password":"incorrect"}`, http.StatusUnauthorized)
	if unknown.Body.String() != wrong.Body.String() || !strings.Contains(wrong.Body.String(), "Invalid username or password") {
		t.Fatal("wrong password and unknown user must receive the same response")
	}
	for _, body := range []string{`{}` + "x", `{} {}`, `{"extra":true}`, `null`, `[]`} {
		login(body, http.StatusBadRequest)
	}
	login(`{"password":"`+strings.Repeat("x", maxLoginBodyBytes)+`"}`, http.StatusRequestEntityTooLarge)
	login(`{}`+strings.Repeat(" ", maxLoginBodyBytes), http.StatusRequestEntityTooLarge)

	w := login(`{"username":"operator","password":"correct-password"}`, http.StatusOK)
	var resp struct{ Data LoginResponse }
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	var claims common.AuthClaims
	token, err := jwt.ParseWithClaims(resp.Data.Token, &claims, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !token.Valid || claims.Username != "operator" || claims.UserID == uuid.Nil {
		t.Fatalf("invalid issued token: %v", err)
	}
	if username, err := service.GetProfile(common.WithAuthClaims(t.Context(), &claims)); err != nil || username != "operator" {
		t.Fatalf("profile from issued claims = %q, %v", username, err)
	}
}

func TestLoginDoesNotExposeRepositoryErrors(t *testing.T) {
	db := openAuthTestDB(t, filepath.Join(t.TempDir(), "users.db"))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	handler := NewAuthHandler(NewAuthService(NewAuthRepository(db), "test"))
	w := httptest.NewRecorder()
	handler.Login(w, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"operator","password":"test-password"}`)))
	if w.Code != http.StatusInternalServerError || w.Body.String() != `{"message":"Could not sign in"}`+"\n" {
		t.Fatalf("repository failure response = %d, %q", w.Code, w.Body.String())
	}
}

func TestLoginRateLimitUsesPeerHost(t *testing.T) {
	handler := NewAuthHandler(nil)
	handler.loginLimit = newLoginLimiter(2, 4, time.Minute)
	for i, host := range []string{"192.0.2.1:2000", "192.0.2.1:2001", "192.0.2.1:2002", "192.0.2.2:2000"} {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("bad JSON"))
		req.RemoteAddr = host
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i))
		w := httptest.NewRecorder()
		handler.Login(w, req)
		if i == 2 {
			if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
				t.Fatalf("limited request status = %d, Retry-After = %q", w.Code, w.Header().Get("Retry-After"))
			}
		} else if w.Code != http.StatusBadRequest {
			t.Fatalf("non-limited request status = %d", w.Code)
		}
	}
}

func TestLoginLimiterBounded(t *testing.T) {
	const maxPeers = 8
	limiter := newLoginLimiter(1, maxPeers, time.Minute)
	now := time.Now()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() { limiter.reserve(fmt.Sprint(i), now) })
	}
	wg.Wait()
	if got := len(limiter.peers); got != maxPeers {
		t.Fatalf("cached peers = %d, want %d", got, maxPeers)
	}
	if wait := limiter.reserve("another", now); wait != time.Minute {
		t.Fatalf("new peer wait at capacity = %s", wait)
	}
	if wait := limiter.reserve("another", now.Add(time.Minute)); wait != 0 || len(limiter.peers) != 1 {
		t.Fatalf("expired entries not cleared: wait = %s, peers = %d", wait, len(limiter.peers))
	}
}
