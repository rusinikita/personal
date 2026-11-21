// Package profile holds the user's profile: key-value settings with
// defaults in code (see docs/functions/profile-spec.md).
package profile

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"personal/domain"
	"personal/gateways"
)

// SettingKind says how a setting value is validated.
type SettingKind string

const (
	SettingInt SettingKind = "int" // integer in [Min, Max]
	SettingDoc SettingKind = "doc" // id of the user's own document, 0 = none
)

// Setting is one known settings key with its kind, default and range.
type Setting struct {
	Key         string
	Kind        SettingKind
	Description string
	Default     int64
	Min         int64 // int only
	Max         int64 // int only
}

// Settings are every known key, in display order.
var Settings = []Setting{
	{Key: "manifest_doc_id", Kind: SettingDoc, Description: "Document that holds the user's manifest (0 = none)"},
	{Key: "max_active_activities", Kind: SettingInt, Description: "Max active activities in total", Default: 6, Min: 1, Max: 50},
	{Key: "max_active_activities_per_progress_type", Kind: SettingInt, Description: "Max active activities per progress_type", Default: 3, Min: 1, Max: 50},
	{Key: "max_achievements", Kind: SettingInt, Description: "Max achievements", Default: 6, Min: 1, Max: 50},
}

// SettingValue is a setting as shown to the user: effective value and default.
type SettingValue struct {
	Key         string `json:"key" jsonschema:"Setting key"`
	Description string `json:"description" jsonschema:"What the setting controls"`
	Value       int64  `json:"value" jsonschema:"Effective value"`
	Default     int64  `json:"default" jsonschema:"Default value"`
	DocTitle    string `json:"doc_title,omitempty" jsonschema:"For a document setting: title of the referenced document"`
}

// ProfileResult is the profile as returned by get_profile and edit_profile.
type ProfileResult struct {
	Name     string         `json:"name" jsonschema:"Login name"`
	Settings []SettingValue `json:"settings" jsonschema:"Every known setting with its effective value"`
}

func findSetting(key string) (Setting, bool) {
	for _, s := range Settings {
		if s.Key == key {
			return s, true
		}
	}
	return Setting{}, false
}

func knownKeys() string {
	keys := make([]string, len(Settings))
	for i, s := range Settings {
		keys[i] = s.Key
	}
	return strings.Join(keys, ", ")
}

// loadUser fetches the caller's user row.
func loadUser(ctx context.Context, db gateways.DB, userID int64) (*domain.User, error) {
	user, err := db.GetUser(ctx, domain.UserFilter{ID: userID})
	if err != nil {
		return nil, fmt.Errorf("database error: %w", err)
	}
	if user == nil {
		return nil, fmt.Errorf("user not found")
	}
	return user, nil
}

// buildProfile resolves every known setting to its effective value; a doc
// setting that no longer points to the user's own document reads as 0.
func buildProfile(ctx context.Context, db gateways.DB, user *domain.User) (*ProfileResult, error) {
	result := &ProfileResult{Name: user.Name, Settings: make([]SettingValue, 0, len(Settings))}
	for _, s := range Settings {
		value := s.Default
		if raw, ok := user.Settings[s.Key]; ok {
			if err := json.Unmarshal(raw, &value); err != nil {
				value = s.Default
			}
		}

		sv := SettingValue{Key: s.Key, Description: s.Description, Value: value, Default: s.Default}
		if s.Kind == SettingDoc && value != 0 {
			doc, err := db.GetDoc(ctx, value, user.ID)
			if err != nil {
				return nil, fmt.Errorf("database error: %w", err)
			}
			if doc == nil {
				sv.Value = 0
			} else {
				sv.DocTitle = doc.Title
			}
		}
		result.Settings = append(result.Settings, sv)
	}
	return result, nil
}

// getProfile is shared by get_profile and GET /web/profile.
func getProfile(ctx context.Context, db gateways.DB, userID int64) (*ProfileResult, error) {
	user, err := loadUser(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	return buildProfile(ctx, db, user)
}

// editProfile is shared by edit_profile and POST /web/profile: validates
// every given key first, then writes them all at once. A value equal to the
// default removes the key from storage.
func editProfile(ctx context.Context, db gateways.DB, userID int64, settings map[string]int64) (*ProfileResult, error) {
	if len(settings) == 0 {
		return nil, fmt.Errorf("settings is required: give at least one key (known keys: %s)", knownKeys())
	}

	keys := make([]string, 0, len(settings))
	for key := range settings {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		if err := validateSetting(ctx, db, userID, key, settings[key]); err != nil {
			return nil, err
		}
	}

	user, err := loadUser(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	if user.Settings == nil {
		user.Settings = map[string]json.RawMessage{}
	}

	for _, key := range keys {
		s, _ := findSetting(key)
		value := settings[key]
		if value == s.Default {
			delete(user.Settings, key)
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		user.Settings[key] = raw
	}

	if err := db.UpdateUser(ctx, user); err != nil {
		return nil, fmt.Errorf("failed to update profile: %w", err)
	}

	return getProfile(ctx, db, userID)
}

func validateSetting(ctx context.Context, db gateways.DB, userID int64, key string, value int64) error {
	s, ok := findSetting(key)
	if !ok {
		return fmt.Errorf("unknown setting %q (known keys: %s)", key, knownKeys())
	}

	switch s.Kind {
	case SettingInt:
		if value < s.Min || value > s.Max {
			return fmt.Errorf("%s must be between %d and %d", key, s.Min, s.Max)
		}
	case SettingDoc:
		if value < 0 {
			return fmt.Errorf("%s must be a document id or 0", key)
		}
		if value == 0 {
			return nil
		}
		doc, err := db.GetDoc(ctx, value, userID)
		if err != nil {
			return fmt.Errorf("database error: %w", err)
		}
		if doc == nil {
			return fmt.Errorf("%s: document %d not found", key, value)
		}
	}
	return nil
}
