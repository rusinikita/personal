package db

// Users (see docs/functions/profile-spec.md)

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"personal/domain"
)

func (r *repository) CreateUser(ctx context.Context, user *domain.User) error {
	settings, err := marshalUserSettings(user.Settings)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO users (id, name, password_hash, settings)
		VALUES ($1, $2, $3, $4)`,
		user.ID, user.Name, user.PasswordHash, settings)
	return err
}

func (r *repository) GetUser(ctx context.Context, filter domain.UserFilter) (*domain.User, error) {
	if (filter.ID == 0) == (filter.Name == "") {
		return nil, fmt.Errorf("exactly one of ID or Name must be set")
	}

	var (
		user     domain.User
		settings []byte
	)
	err := r.db.QueryRow(ctx, `
		SELECT id, name, password_hash, settings, created_at
		FROM users
		WHERE ($1::bigint = 0 OR id = $1::bigint) AND ($2::text = '' OR name = $2::text)`,
		filter.ID, filter.Name).
		Scan(&user.ID, &user.Name, &user.PasswordHash, &settings, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(settings, &user.Settings); err != nil {
		return nil, fmt.Errorf("decode settings: %w", err)
	}
	return &user, nil
}

func (r *repository) UpdateUser(ctx context.Context, user *domain.User) error {
	settings, err := marshalUserSettings(user.Settings)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `UPDATE users SET settings = $2 WHERE id = $1`, user.ID, settings)
	return err
}

func marshalUserSettings(settings map[string]json.RawMessage) ([]byte, error) {
	if settings == nil {
		settings = map[string]json.RawMessage{}
	}
	return json.Marshal(settings)
}
