package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dendianugerah/velld/internal/common"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	repo      *AuthRepository
	jwtSecret []byte
}

var errInvalidCredentials = errors.New("invalid credentials")

const dummyPasswordHash = "$2a$10$7EqJtq98hPqEX7fNZaFWoO5XSeH1z7Zf6BH.O0FAcLwS3eZ3F861y"

func NewAuthService(repo *AuthRepository, jwtSecret string) *AuthService {
	return &AuthService{
		repo:      repo,
		jwtSecret: []byte(jwtSecret),
	}
}

func (s *AuthService) Login(username, password string) (string, error) {
	if len(password) > 72 {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), nil)
		return "", errInvalidCredentials
	}
	user, err := s.repo.GetUserByUsername(username)
	if errors.Is(err, errUserNotFound) {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(password))
		return "", errInvalidCredentials
	}
	if err != nil {
		return "", fmt.Errorf("look up login user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return "", errInvalidCredentials
		}
		return "", fmt.Errorf("verify login password hash: %w", err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, common.AuthClaims{
		UserID:   user.ID,
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
		},
	})

	return token.SignedString(s.jwtSecret)
}

func (s *AuthService) GetProfile(ctx context.Context) (string, error) {
	if claims, ok := common.GetAuthClaims(ctx); ok {
		if claims.Username == "" {
			return "", errors.New("invalid token claims")
		}
		return claims.Username, nil
	}

	claims, ok := ctx.Value("user").(jwt.MapClaims)

	if !ok {
		return "", errors.New("invalid token")
	}

	username, ok := claims["username"].(string)
	if !ok {
		return "", errors.New("invalid token claims")
	}

	return username, nil
}

func (s *AuthService) BootstrapAdmin(username, password string) (bool, error) {
	if err := common.ValidateAdminCredentials(username, password); err != nil {
		return false, err
	}
	count, err := s.repo.CountUsers()
	if err != nil {
		return false, fmt.Errorf("count users for admin bootstrap: %w", err)
	}
	if count != 0 {
		return false, nil
	}
	if username == "" || password == "" {
		return false, errors.New("ADMIN_USERNAME_CREDENTIAL and ADMIN_PASSWORD_CREDENTIAL are required to bootstrap an empty user database")
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, fmt.Errorf("hash initial admin password: %w", err)
	}
	payload := User{
		ID:        uuid.New(),
		Username:  username,
		Password:  string(hashedPassword),
		CreatedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	created, err := s.repo.createInitialUser(payload)
	if err != nil {
		return false, fmt.Errorf("create initial admin: %w", err)
	}
	return created, nil
}
