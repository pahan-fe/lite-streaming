package repository

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/lib/pq/pqerror"
	"github.com/pahan-fe/lite-streaming/backend/internal/model"
)

type UserRepository struct {
	db *sqlx.DB
}

func (r *UserRepository) Create(ctx context.Context, user *model.User) error {
	_, err := r.db.NamedExecContext(ctx, `
		INSERT into users (id, email, password_hash, created_at) 
		VALUES (:id, :email, :password_hash, :created_at)`,
		user)

	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pqerror.UniqueViolation {
		return model.ErrEmailTaken
	}

	if err != nil {
		return err
	}

	return nil
}

func NewUserRepository(db *sqlx.DB) *UserRepository {
	return &UserRepository{db: db}
}
