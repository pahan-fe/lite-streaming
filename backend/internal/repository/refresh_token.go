package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/pahan-fe/lite-streaming/backend/internal/model"
)

type RefreshTokenRepository struct {
	db *sqlx.DB
}

func (r *RefreshTokenRepository) Create(ctx context.Context, token *model.RefreshToken) error {
	_, err := r.db.NamedExecContext(ctx, `
		INSERT INTO refresh_tokens (id, user_id, expires_at, created_at)
		VALUES(:id, :user_id, :expires_at, :created_at)`,
		token,
	)
	if err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}

	return nil
}
func (r *RefreshTokenRepository) GetByID(ctx context.Context, id string) (*model.RefreshToken, error) {
	var token model.RefreshToken
	err := r.db.GetContext(ctx, &token, "SELECT * FROM refresh_tokens WHERE id = $1", id)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get token by id: %w", err)
	}

	return &token, nil
}

func (r *RefreshTokenRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM refresh_tokens WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete token by id: %w", err)
	}

	return nil
}

func NewRefreshTokenRepository(db *sqlx.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{db: db}
}
