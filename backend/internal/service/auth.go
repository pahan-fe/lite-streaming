package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/pahan-fe/lite-streaming/backend/internal/auth"
	"github.com/pahan-fe/lite-streaming/backend/internal/model"
	"golang.org/x/crypto/bcrypt"
)

type UserRepo interface {
	Create(ctx context.Context, user *model.User) error
	GetByEmail(ctx context.Context, email string) (*model.User, error)
}

type TokenGenerator interface {
	GenerateAccessToken(userID string) (string, error)
}

type RefreshTokenRepo interface {
	Create(ctx context.Context, token *model.RefreshToken) error
}

type AuthService struct {
	repo        UserRepo
	tokens      TokenGenerator
	refreshRepo RefreshTokenRepo
}

func (s *AuthService) Register(ctx context.Context, email string, password string) (*model.User, error) {
	encryptedPass, encryptedRrr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if encryptedRrr != nil {
		return nil, fmt.Errorf("Encrypted password error %w", encryptedRrr)
	}

	user := &model.User{
		ID:           uuid.New().String(),
		Email:        email,
		PasswordHash: string(encryptedPass),
		CreatedAt:    time.Now(),
	}

	createUserErr := s.repo.Create(ctx, user)
	if createUserErr != nil {
		return nil, createUserErr
	}

	return user, nil
}

func (s *AuthService) Login(ctx context.Context, email string, password string) (*model.User, string, string, error) {
	user, emailErr := s.repo.GetByEmail(ctx, email)
	if errors.Is(emailErr, model.ErrNotFound) {
		return nil, "", "", model.ErrInvalidCredentials
	}
	if emailErr != nil {
		return nil, "", "", fmt.Errorf("get user by email error %w", emailErr)
	}

	passwordErr := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password))
	if passwordErr != nil {
		return nil, "", "", model.ErrInvalidCredentials
	}

	accessToken, accessTokenErr := s.tokens.GenerateAccessToken(user.ID)
	if accessTokenErr != nil {
		return nil, "", "", fmt.Errorf("generate token error %w", accessTokenErr)
	}
	refreshToken := auth.GenerateRefreshToken()

	createRefreshTokenErr := s.refreshRepo.Create(ctx, &model.RefreshToken{
		ID:        refreshToken,
		UserId:    user.ID,
		ExpiresAt: time.Now().Add(auth.RefreshTTL),
		CreatedAt: time.Now(),
	})
	if createRefreshTokenErr != nil {
		return nil, "", "", fmt.Errorf("save refresh token: %w", createRefreshTokenErr)
	}

	return user, accessToken, refreshToken, nil
}

func NewAuthService(repo UserRepo, tokens TokenGenerator, refreshRepo RefreshTokenRepo) *AuthService {
	return &AuthService{repo: repo, tokens: tokens, refreshRepo: refreshRepo}
}
