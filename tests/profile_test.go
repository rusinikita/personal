package tests

// Covers the MCP tools from docs/functions/profile-spec.md:
// get_profile, edit_profile.

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/stretchr/testify/require"

	"personal/action/profile"
	"personal/domain"
	"personal/gateways"
)

// createProfileUser seeds the test's user with a unique name.
func (s *IntegrationTestSuite) createProfileUser(ctx context.Context) int64 {
	userID := gateways.UserIDFromContext(ctx)
	s.createLoginUser(userID, fmt.Sprintf("user-%d", userID), "s3cret")
	return userID
}

func settingByKey(t require.TestingT, p profile.ProfileResult, key string) profile.SettingValue {
	for _, sv := range p.Settings {
		if sv.Key == key {
			return sv
		}
	}
	require.Fail(t, "setting not found", key)
	return profile.SettingValue{}
}

func (s *IntegrationTestSuite) storedSettings(ctx context.Context) map[string]json.RawMessage {
	user, err := s.Repo().GetUser(ctx, domain.UserFilter{ID: gateways.UserIDFromContext(ctx)})
	require.NoError(s.T(), err)
	require.NotNil(s.T(), user)
	return user.Settings
}

func (s *IntegrationTestSuite) TestGetProfile() {
	ctx := s.Context()
	userID := s.createProfileUser(ctx)

	s.Run("fresh user shows all settings at defaults", func() {
		_, out, err := profile.GetProfile(ctx, nil, profile.GetProfileInput{})
		s.Require().NoError(err)
		s.Equal(fmt.Sprintf("user-%d", userID), out.Profile.Name)
		s.Len(out.Profile.Settings, len(profile.Settings))
		for _, sv := range out.Profile.Settings {
			s.Equal(sv.Default, sv.Value, sv.Key)
		}
		s.Equal(int64(0), settingByKey(s.T(), out.Profile, "manifest_doc_id").Value)
		s.Equal(int64(6), settingByKey(s.T(), out.Profile, "max_active_activities").Value)
	})

	s.Run("changed setting shows its value, manifest shows the document title", func() {
		docID := s.createDoc(ctx, "My manifest")
		_, _, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{
			"max_active_activities_per_progress_type": 4,
			"manifest_doc_id":                         docID,
		}})
		s.Require().NoError(err)

		_, out, err := profile.GetProfile(ctx, nil, profile.GetProfileInput{})
		s.Require().NoError(err)
		s.Equal(int64(4), settingByKey(s.T(), out.Profile, "max_active_activities_per_progress_type").Value)
		manifest := settingByKey(s.T(), out.Profile, "manifest_doc_id")
		s.Equal(docID, manifest.Value)
		s.Equal("My manifest", manifest.DocTitle)
	})

	s.Run("limit_exempt_activity_ids lists activities with names, a deleted activity left out", func() {
		past := time.Now().AddDate(0, 0, -1)
		journal := s.seedActivity(ctx, "Journal", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
		planning := s.seedActivity(ctx, "Weekly planning", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
		s.setProfileSettings(ctx, map[string]any{"limit_exempt_activity_ids": []int64{journal, planning}})
		s.Require().NoError(s.Repo().DeleteActivity(ctx, planning, userID))

		_, out, err := profile.GetProfile(ctx, nil, profile.GetProfileInput{})
		s.Require().NoError(err)
		s.Equal([]profile.SettingActivity{{ID: journal, Name: "Journal"}}, settingByKey(s.T(), out.Profile, "limit_exempt_activity_ids").Activities)
	})
}

func (s *IntegrationTestSuite) TestEditProfile() {
	ctx := s.Context()
	s.createProfileUser(ctx)
	ownDoc := s.createDoc(ctx, "Own doc")
	foreignDoc := s.createDoc(s.otherUserContext(ctx), "Foreign doc")

	s.Run("one setting changes, others stay", func() {
		_, out, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"max_active_activities": 8}})
		s.Require().NoError(err)
		s.Equal(int64(8), settingByKey(s.T(), out.Profile, "max_active_activities").Value)
		s.Equal(int64(3), settingByKey(s.T(), out.Profile, "max_active_activities_per_progress_type").Value)
		s.Equal(json.RawMessage("8"), s.storedSettings(ctx)["max_active_activities"])
	})

	s.Run("value equal to default removes the key", func() {
		_, _, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"max_active_activities": 6}})
		s.Require().NoError(err)
		s.NotContains(s.storedSettings(ctx), "max_active_activities")
	})

	s.Run("set and clear manifest_doc_id", func() {
		_, out, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"manifest_doc_id": ownDoc}})
		s.Require().NoError(err)
		s.Equal(ownDoc, settingByKey(s.T(), out.Profile, "manifest_doc_id").Value)

		_, out, err = profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"manifest_doc_id": 0}})
		s.Require().NoError(err)
		s.Equal(int64(0), settingByKey(s.T(), out.Profile, "manifest_doc_id").Value)
		s.NotContains(s.storedSettings(ctx), "manifest_doc_id")
	})

	past := time.Now().AddDate(0, 0, -1)
	activeA := s.seedActivity(ctx, "Active A", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
	activeB := s.seedActivity(ctx, "Active B", domain.ProgressTypeMood, domain.ActivityStatusActive, past)
	pausedID := s.seedActivity(ctx, "Paused", domain.ProgressTypeMood, domain.ActivityStatusPaused, past)
	foreignActivity := s.seedActivity(s.otherUserContext(ctx), "Foreign", domain.ProgressTypeMood, domain.ActivityStatusActive, past)

	s.Run("set, replace and clear limit_exempt_activity_ids", func() {
		_, out, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"limit_exempt_activity_ids": []int64{activeA, activeA}}})
		s.Require().NoError(err)
		s.Equal([]profile.SettingActivity{{ID: activeA, Name: "Active A"}}, settingByKey(s.T(), out.Profile, "limit_exempt_activity_ids").Activities)
		s.Equal(json.RawMessage(fmt.Sprintf("[%d]", activeA)), s.storedSettings(ctx)["limit_exempt_activity_ids"])

		_, out, err = profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"limit_exempt_activity_ids": []any{float64(activeB)}}})
		s.Require().NoError(err)
		s.Equal([]profile.SettingActivity{{ID: activeB, Name: "Active B"}}, settingByKey(s.T(), out.Profile, "limit_exempt_activity_ids").Activities)

		_, out, err = profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"limit_exempt_activity_ids": []int64{}}})
		s.Require().NoError(err)
		s.Empty(settingByKey(s.T(), out.Profile, "limit_exempt_activity_ids").Activities)
		s.NotContains(s.storedSettings(ctx), "limit_exempt_activity_ids")
	})

	failures := []struct {
		name     string
		settings map[string]any
		wantErr  string
	}{
		{"empty settings", map[string]any{}, "settings is required"},
		{"unknown key", map[string]any{"max_ideas": 3}, "unknown setting"},
		{"value below min", map[string]any{"max_active_activities_per_progress_type": 0}, "between 1 and 50"},
		{"value above max", map[string]any{"max_active_activities_per_progress_type": 51}, "between 1 and 50"},
		{"other user's document", map[string]any{"manifest_doc_id": foreignDoc}, "not found"},
		{"non-existent document", map[string]any{"manifest_doc_id": foreignDoc + 1000}, "not found"},
		{"paused activity", map[string]any{"limit_exempt_activity_ids": []int64{pausedID}}, "is not active"},
		{"other user's activity", map[string]any{"limit_exempt_activity_ids": []int64{foreignActivity}}, "not found"},
		{"non-existent activity", map[string]any{"limit_exempt_activity_ids": []int64{foreignActivity + 1000}}, "not found"},
		{"number instead of array", map[string]any{"limit_exempt_activity_ids": activeA}, "must be an array"},
		{"array instead of number", map[string]any{"max_active_activities_per_progress_type": []int64{3}}, "must be an integer"},
		{"one invalid key among valid ones", map[string]any{"max_active_activities_per_progress_type": 2, "max_active_activities": 99}, "between 1 and 50"},
	}
	for _, tt := range failures {
		s.Run(tt.name, func() {
			before := s.storedSettings(ctx)
			_, _, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: tt.settings})
			s.Require().Error(err)
			s.Contains(err.Error(), tt.wantErr)
			s.Equal(before, s.storedSettings(ctx))
		})
	}
}

func (s *IntegrationTestSuite) TestEditProfile_DiaryActivity() {
	ctx := s.Context()
	s.createProfileUser(ctx)
	diary := s.createActivity(ctx, "Дневник и заметки", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))

	s.Run("set shows the activity name", func() {
		_, out, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"diary_activity_id": diary}})
		s.Require().NoError(err)
		sv := settingByKey(s.T(), out.Profile, "diary_activity_id")
		s.Equal(diary, sv.Value)
		s.Equal("Дневник и заметки", sv.ActivityName)
		s.JSONEq(fmt.Sprintf("%d", diary), string(s.storedSettings(ctx)["diary_activity_id"]))

		id, err := profile.DiaryActivityID(ctx, s.Repo(), gateways.UserIDFromContext(ctx))
		s.Require().NoError(err)
		s.Equal(diary, id)
	})

	s.Run("another user's or a non-existent activity fails and changes nothing", func() {
		foreign := s.createActivity(s.otherUserContext(ctx), "Чужая", domain.ProgressTypeHabitProgress, time.Now())
		for _, id := range []int64{foreign, 999999999} {
			_, _, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"diary_activity_id": id}})
			s.Require().Error(err)
			s.Contains(err.Error(), "not found")
		}
		s.JSONEq(fmt.Sprintf("%d", diary), string(s.storedSettings(ctx)["diary_activity_id"]))
	})

	s.Run("0 clears it", func() {
		_, out, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]any{"diary_activity_id": 0}})
		s.Require().NoError(err)
		s.Equal(int64(0), settingByKey(s.T(), out.Profile, "diary_activity_id").Value)
		s.NotContains(s.storedSettings(ctx), "diary_activity_id")
	})
}
