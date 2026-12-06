package middleware

import (
	"net/http"
	"strings"
	"unicode"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type AuthMiddleware struct {
	jwtSecret []byte
}

func NewAuthMiddleware(jwtSecret string) *AuthMiddleware {
	return &AuthMiddleware{jwtSecret: []byte(jwtSecret)}
}

func (m *AuthMiddleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := r.Header.Values("Authorization")
		if len(headers) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		tokenString, ok := strings.CutPrefix(headers[0], "Bearer ")
		if !ok || tokenString == "" || strings.IndexFunc(tokenString, unicode.IsSpace) >= 0 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		claims := &common.AuthClaims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return m.jwtSecret, nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())

		if err != nil || !token.Valid || claims.UserID == uuid.Nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r.WithContext(common.WithAuthClaims(r.Context(), claims)))
	})
}
