package domain

import (
	"encoding/json"
	"time"
)

// User is a login and its profile (see docs/functions/profile-spec.md).
type User struct {
	ID           int64
	Name         string
	PasswordHash string
	Settings     map[string]json.RawMessage // changed values only; defaults live in action/profile
	CreatedAt    time.Time
}

// UserFilter selects one user: by ID (profile, token refresh) or by Name (login).
type UserFilter struct {
	ID   int64
	Name string
}
