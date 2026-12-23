package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/pahan-fe/lite-streaming/backend/internal/model"
	"golang.org/x/crypto/bcrypt"
)

type UserRepo interface {
	Create(ctx context.Context, user *model.User) error
}

type AuthService struct {
	repo UserRepo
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

func (s *AuthService) Login(ctx context.Context, email string, password string) (string, string, string, error) {
	return "", "", "", nil
}

func NewAuthService(repo UserRepo) *AuthService {
	return &AuthService{repo: repo}
}
