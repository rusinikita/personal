package tests

// Covers the MCP tools from docs/functions/profile-spec.md:
// get_profile, edit_profile.

import (
	"context"
	"encoding/json"
	"fmt"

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
		_, _, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]int64{
			"max_achievements": 4,
			"manifest_doc_id":  docID,
		}})
		s.Require().NoError(err)

		_, out, err := profile.GetProfile(ctx, nil, profile.GetProfileInput{})
		s.Require().NoError(err)
		s.Equal(int64(4), settingByKey(s.T(), out.Profile, "max_achievements").Value)
		manifest := settingByKey(s.T(), out.Profile, "manifest_doc_id")
		s.Equal(docID, manifest.Value)
		s.Equal("My manifest", manifest.DocTitle)
	})
}

func (s *IntegrationTestSuite) TestEditProfile() {
	ctx := s.Context()
	s.createProfileUser(ctx)
	ownDoc := s.createDoc(ctx, "Own doc")
	foreignDoc := s.createDoc(s.otherUserContext(ctx), "Foreign doc")

	s.Run("one setting changes, others stay", func() {
		_, out, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]int64{"max_active_activities": 8}})
		s.Require().NoError(err)
		s.Equal(int64(8), settingByKey(s.T(), out.Profile, "max_active_activities").Value)
		s.Equal(int64(3), settingByKey(s.T(), out.Profile, "max_active_activities_per_progress_type").Value)
		s.Equal(json.RawMessage("8"), s.storedSettings(ctx)["max_active_activities"])
	})

	s.Run("value equal to default removes the key", func() {
		_, _, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]int64{"max_active_activities": 6}})
		s.Require().NoError(err)
		s.NotContains(s.storedSettings(ctx), "max_active_activities")
	})

	s.Run("set and clear manifest_doc_id", func() {
		_, out, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]int64{"manifest_doc_id": ownDoc}})
		s.Require().NoError(err)
		s.Equal(ownDoc, settingByKey(s.T(), out.Profile, "manifest_doc_id").Value)

		_, out, err = profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: map[string]int64{"manifest_doc_id": 0}})
		s.Require().NoError(err)
		s.Equal(int64(0), settingByKey(s.T(), out.Profile, "manifest_doc_id").Value)
		s.NotContains(s.storedSettings(ctx), "manifest_doc_id")
	})

	failures := []struct {
		name     string
		settings map[string]int64
		wantErr  string
	}{
		{"empty settings", map[string]int64{}, "settings is required"},
		{"unknown key", map[string]int64{"max_ideas": 3}, "unknown setting"},
		{"value below min", map[string]int64{"max_achievements": 0}, "between 1 and 50"},
		{"value above max", map[string]int64{"max_achievements": 51}, "between 1 and 50"},
		{"other user's document", map[string]int64{"manifest_doc_id": foreignDoc}, "not found"},
		{"non-existent document", map[string]int64{"manifest_doc_id": foreignDoc + 1000}, "not found"},
		{"one invalid key among valid ones", map[string]int64{"max_achievements": 2, "max_active_activities": 99}, "between 1 and 50"},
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
