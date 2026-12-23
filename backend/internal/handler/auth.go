package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/pahan-fe/lite-streaming/backend/internal/auth"
	"github.com/pahan-fe/lite-streaming/backend/internal/model"
	"github.com/pahan-fe/lite-streaming/backend/internal/service"
)

type AuthHandler struct {
	service *service.AuthService
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) HandleRegister(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req registerRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)

		return
	}

	if !strings.Contains(req.Email, "@") || len(req.Password) < 8 || len(req.Password) > 72 {
		http.Error(w, "Invalid email or password (8-72 characters)", http.StatusBadRequest)

		return
	}

	user, err := h.service.Register(ctx, req.Email, req.Password)
	if errors.Is(err, model.ErrEmailTaken) {
		http.Error(w, "Email already taken", http.StatusConflict)

		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "Something went wrong", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)

	json.NewEncoder(w).Encode(user)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req loginRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)

		return
	}

	user, accessToken, refreshToken, err := h.service.Login(ctx, req.Email, req.Password)
	if errors.Is(err, model.ErrInvalidCredentials) {
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)

		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "Something went wrong", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)

		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    accessToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(auth.AccessTTL.Seconds()),
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(auth.RefreshTTL.Seconds()),
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)

	json.NewEncoder(w).Encode(user)
}

func NewAuthHandler(service *service.AuthService) *AuthHandler {
	return &AuthHandler{service: service}
}
