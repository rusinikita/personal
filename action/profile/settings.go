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
	SettingInt         SettingKind = "int"        // integer in [Min, Max]
	SettingDoc         SettingKind = "doc"        // id of the user's own document, 0 = none
	SettingOneActivity SettingKind = "activity"   // id of one of the user's own activities, 0 = none
	SettingActivities  SettingKind = "activities" // list of ids of the user's own active activities, default empty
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
	{Key: "limit_exempt_activity_ids", Kind: SettingActivities, Description: "Active activities outside the WIP limits"},
	{Key: "diary_activity_id", Kind: SettingOneActivity, Description: "Activity the plan page's diary form logs to (0 = no diary form)"},
}

// settingEdit is one requested change: Int for int, doc and activity settings, IDs for
// activities settings.
type settingEdit struct {
	Int int64
	IDs []int64
}

// SettingActivity is one activity in an activities setting, shown with its name.
type SettingActivity struct {
	ID   int64  `json:"id" jsonschema:"Activity ID"`
	Name string `json:"name" jsonschema:"Activity name"`
}

// SettingValue is a setting as shown to the user: effective value and default.
type SettingValue struct {
	Key          string            `json:"key" jsonschema:"Setting key"`
	Description  string            `json:"description" jsonschema:"What the setting controls"`
	Value        int64             `json:"value" jsonschema:"Effective value"`
	Default      int64             `json:"default" jsonschema:"Default value"`
	DocTitle     string            `json:"doc_title,omitempty" jsonschema:"For a document setting: title of the referenced document"`
	ActivityName string            `json:"activity_name,omitempty" jsonschema:"For an activity setting: name of the referenced activity"`
	Activities   []SettingActivity `json:"activities,omitempty" jsonschema:"For an activities setting: the listed activities (value and default unused)"`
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

// buildProfile resolves every known setting to its effective value; a doc or
// activity setting that no longer points to the user's own document or
// activity reads as 0.
func buildProfile(ctx context.Context, db gateways.DB, user *domain.User) (*ProfileResult, error) {
	result := &ProfileResult{Name: user.Name, Settings: make([]SettingValue, 0, len(Settings))}
	for _, s := range Settings {
		if s.Kind == SettingActivities {
			activities, err := storedActivities(ctx, db, user, s.Key)
			if err != nil {
				return nil, err
			}
			result.Settings = append(result.Settings, SettingValue{Key: s.Key, Description: s.Description, Activities: activities})
			continue
		}

		value := storedInt(user, s)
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
		if s.Kind == SettingOneActivity && value != 0 {
			activity, err := db.GetActivity(ctx, value, user.ID)
			if err != nil {
				return nil, fmt.Errorf("database error: %w", err)
			}
			if activity == nil {
				sv.Value = 0
			} else {
				sv.ActivityName = activity.Name
			}
		}
		result.Settings = append(result.Settings, sv)
	}
	return result, nil
}

// storedInt is the effective value of an int, doc or activity setting: the stored one,
// or the default when absent or unreadable.
func storedInt(user *domain.User, s Setting) int64 {
	value := s.Default
	if raw, ok := user.Settings[s.Key]; ok {
		if err := json.Unmarshal(raw, &value); err != nil {
			value = s.Default
		}
	}
	return value
}

// storedIDs is the stored id list of an activities setting, empty when absent
// or unreadable.
func storedIDs(user *domain.User, key string) []int64 {
	var ids []int64
	if raw, ok := user.Settings[key]; ok {
		if err := json.Unmarshal(raw, &ids); err != nil {
			return nil
		}
	}
	return ids
}

// storedActivities resolves an activities setting to the user's activities it
// lists; an id that is no longer the user's activity is left out.
func storedActivities(ctx context.Context, db gateways.DB, user *domain.User, key string) ([]SettingActivity, error) {
	activities := []SettingActivity{}
	for _, id := range storedIDs(user, key) {
		activity, err := db.GetActivity(ctx, id, user.ID)
		if err != nil {
			return nil, fmt.Errorf("database error: %w", err)
		}
		if activity != nil {
			activities = append(activities, SettingActivity{ID: activity.ID, Name: activity.Name})
		}
	}
	return activities, nil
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
func editProfile(ctx context.Context, db gateways.DB, userID int64, settings map[string]settingEdit) (*ProfileResult, error) {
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
		var value any = settings[key].Int
		if s.Kind == SettingActivities {
			ids := uniqueIDs(settings[key].IDs)
			if len(ids) == 0 {
				delete(user.Settings, key)
				continue
			}
			value = ids
		} else if settings[key].Int == s.Default {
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

func validateSetting(ctx context.Context, db gateways.DB, userID int64, key string, edit settingEdit) error {
	s, ok := findSetting(key)
	if !ok {
		return fmt.Errorf("unknown setting %q (known keys: %s)", key, knownKeys())
	}

	value := edit.Int
	switch s.Kind {
	case SettingActivities:
		for _, id := range edit.IDs {
			activity, err := db.GetActivity(ctx, id, userID)
			if err != nil {
				return fmt.Errorf("database error: %w", err)
			}
			if activity == nil {
				return fmt.Errorf("%s: activity %d not found", key, id)
			}
			if activity.Status != domain.ActivityStatusActive {
				return fmt.Errorf("%s: activity %d «%s» is not active", key, id, activity.Name)
			}
		}
	case SettingInt:
		if value < s.Min || value > s.Max {
			return fmt.Errorf("%s must be between %d and %d", key, s.Min, s.Max)
		}
	case SettingOneActivity:
		if value < 0 {
			return fmt.Errorf("%s must be an activity id or 0", key)
		}
		if value == 0 {
			return nil
		}
		activity, err := db.GetActivity(ctx, value, userID)
		if err != nil {
			return fmt.Errorf("database error: %w", err)
		}
		if activity == nil {
			return fmt.Errorf("%s: activity %d not found", key, value)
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

func uniqueIDs(ids []int64) []int64 {
	seen := map[int64]bool{}
	unique := []int64{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

// editsFromJSON turns edit_profile's key → JSON value map into setting edits:
// a number for int, doc and activity settings, an array of ids for activities settings.
func editsFromJSON(settings map[string]any) (map[string]settingEdit, error) {
	edits := make(map[string]settingEdit, len(settings))
	for key, value := range settings {
		s, ok := findSetting(key)
		if !ok {
			return nil, fmt.Errorf("unknown setting %q (known keys: %s)", key, knownKeys())
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		var edit settingEdit
		if s.Kind == SettingActivities {
			if err := json.Unmarshal(raw, &edit.IDs); err != nil {
				return nil, fmt.Errorf("%s must be an array of activity ids", key)
			}
		} else if err := json.Unmarshal(raw, &edit.Int); err != nil {
			return nil, fmt.Errorf("%s must be an integer", key)
		}
		edits[key] = edit
	}
	return edits, nil
}

// DiaryActivityID is the activity the plan page's diary form logs to: the
// diary_activity_id setting, or 0 when unset or no longer the user's activity.
func DiaryActivityID(ctx context.Context, db gateways.DB, userID int64) (int64, error) {
	user, err := db.GetUser(ctx, domain.UserFilter{ID: userID})
	if err != nil {
		return 0, fmt.Errorf("database error: %w", err)
	}
	if user == nil {
		return 0, nil
	}
	s, _ := findSetting("diary_activity_id")
	id := storedInt(user, s)
	if id == 0 {
		return 0, nil
	}
	activity, err := db.GetActivity(ctx, id, userID)
	if err != nil {
		return 0, fmt.Errorf("database error: %w", err)
	}
	if activity == nil {
		return 0, nil
	}
	return id, nil
}
