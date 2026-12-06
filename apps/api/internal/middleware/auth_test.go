package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestRequireAuth(t *testing.T) {
	const secret = "test-signing-material"
	userID := uuid.New()
	exp := time.Now().Add(time.Hour).Unix()
	sign := func(alg jwt.SigningMethod, id any, expiry int64, key string) string {
		t.Helper()
		claims := jwt.MapClaims{"username": "operator"}
		if id != nil {
			claims["user_id"] = id
		}
		if expiry != 0 {
			claims["exp"] = expiry
		}
		token, err := jwt.NewWithClaims(alg, claims).SignedString([]byte(key))
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	valid := sign(jwt.SigningMethodHS256, userID, exp, secret)
	handler := NewAuthMiddleware(secret).RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, err := common.GetUserIDFromContext(r.Context())
		claims, ok := common.GetAuthClaims(r.Context())
		if err != nil || got != userID || !ok || claims.Username != "operator" {
			t.Errorf("verified user/claims missing: %v, %v", got, err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		name    string
		headers []string
		want    int
	}{
		{"valid", []string{"Bearer " + valid}, http.StatusNoContent},
		{"missing", nil, http.StatusUnauthorized},
		{"empty token", []string{"Bearer "}, http.StatusUnauthorized},
		{"missing prefix", []string{valid}, http.StatusUnauthorized},
		{"wrong scheme case", []string{"bearer " + valid}, http.StatusUnauthorized},
		{"multiple spaces", []string{"Bearer  " + valid}, http.StatusUnauthorized},
		{"tab separator", []string{"Bearer\t" + valid}, http.StatusUnauthorized},
		{"trailing space", []string{"Bearer " + valid + " "}, http.StatusUnauthorized},
		{"duplicate header", []string{"Bearer " + valid, "Bearer " + valid}, http.StatusUnauthorized},
		{"wrong signature", []string{"Bearer " + sign(jwt.SigningMethodHS256, userID, exp, "different-key")}, http.StatusUnauthorized},
		{"wrong algorithm", []string{"Bearer " + sign(jwt.SigningMethodHS384, userID, exp, secret)}, http.StatusUnauthorized},
		{"missing expiry", []string{"Bearer " + sign(jwt.SigningMethodHS256, userID, 0, secret)}, http.StatusUnauthorized},
		{"expired", []string{"Bearer " + sign(jwt.SigningMethodHS256, userID, time.Now().Add(-time.Hour).Unix(), secret)}, http.StatusUnauthorized},
		{"missing id", []string{"Bearer " + sign(jwt.SigningMethodHS256, nil, exp, secret)}, http.StatusUnauthorized},
		{"bad id", []string{"Bearer " + sign(jwt.SigningMethodHS256, "bad", exp, secret)}, http.StatusUnauthorized},
		{"zero id", []string{"Bearer " + sign(jwt.SigningMethodHS256, uuid.Nil, exp, secret)}, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/auth/profile", nil)
			for _, header := range tc.headers {
				r.Header.Add("Authorization", header)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
}
