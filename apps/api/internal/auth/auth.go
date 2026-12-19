package auth

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/dendianugerah/velld/internal/common/response"
)

type AuthHandler struct {
	authService *AuthService
	loginLimit  *loginLimiter
}

func NewAuthHandler(authService *AuthService) *AuthHandler {
	return &AuthHandler{authService: authService, loginLimit: newLoginLimiter(10, 1024, time.Minute)}
}

const maxLoginBodyBytes = 8 << 10

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if ip := net.ParseIP(peer); ip != nil {
		peer = ip.String()
	}
	if wait := h.loginLimit.reserve(peer, time.Now()); wait > 0 {
		w.Header().Set("Retry-After", strconv.FormatInt(int64((wait+time.Second-1)/time.Second), 10))
		response.SendError(w, http.StatusTooManyRequests, "Too many login attempts")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var req *LoginRequest
	err = decoder.Decode(&req)
	if err == nil {
		var extra json.RawMessage
		if err = decoder.Decode(&extra); err == io.EOF {
			err = nil
		} else if err == nil {
			response.SendError(w, http.StatusBadRequest, "Invalid request body")
			return
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		response.SendError(w, http.StatusRequestEntityTooLarge, "Login request body is too large")
		return
	}
	if err != nil || req == nil {
		response.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	token, err := h.authService.Login(req.Username, req.Password)
	if errors.Is(err, errInvalidCredentials) {
		response.SendError(w, http.StatusUnauthorized, "Invalid username or password")
		return
	}
	if err != nil {
		response.SendPublicError(w, r, http.StatusInternalServerError, "Could not sign in", err)
		return
	}

	response.SendSuccess(w, "Login successful", LoginResponse{Token: token})
}

func (h *AuthHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	username, err := h.authService.GetProfile(r.Context())
	if err != nil {
		response.SendPublicError(w, r, http.StatusUnauthorized, "Unauthorized", err)
		return
	}

	response.SendSuccess(w, "Profile retrieved successfully", ProfileResponse{Username: username})
}
