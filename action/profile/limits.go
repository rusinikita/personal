package profile

import (
	"context"
	"fmt"

	"personal/domain"
	"personal/gateways"
)

// Limits are the effective WIP-limit settings, read by progress and achievements.
type Limits struct {
	MaxActiveActivities      int
	MaxActivePerProgressType int
	MaxAchievements          int
	ExemptActivityIDs        map[int64]bool
}

// LoadLimits reads the user's limit settings, defaults applied. A user without
// a users row reads as all defaults.
func LoadLimits(ctx context.Context, db gateways.DB, userID int64) (Limits, error) {
	user, err := db.GetUser(ctx, domain.UserFilter{ID: userID})
	if err != nil {
		return Limits{}, fmt.Errorf("database error: %w", err)
	}
	if user == nil {
		user = &domain.User{ID: userID}
	}

	intSetting := func(key string) int {
		s, _ := findSetting(key)
		return int(storedInt(user, s))
	}

	limits := Limits{
		MaxActiveActivities:      intSetting("max_active_activities"),
		MaxActivePerProgressType: intSetting("max_active_activities_per_progress_type"),
		MaxAchievements:          intSetting("max_achievements"),
		ExemptActivityIDs:        map[int64]bool{},
	}
	for _, id := range storedIDs(user, "limit_exempt_activity_ids") {
		limits.ExemptActivityIDs[id] = true
	}
	return limits, nil
}

// ActiveActivities lists every status=active activity of the user, future-dated
// ones included: what the WIP limit counts and what can be exempted from it.
func ActiveActivities(ctx context.Context, db gateways.DB, userID int64) ([]domain.Activity, error) {
	active := []domain.ActivityStatus{domain.ActivityStatusActive}
	started, err := db.ListActivities(ctx, domain.ActivityFilter{UserID: userID, Statuses: active})
	if err != nil {
		return nil, fmt.Errorf("database error: %w", err)
	}
	future, err := db.ListActivities(ctx, domain.ActivityFilter{UserID: userID, Statuses: active, FutureOnly: true})
	if err != nil {
		return nil, fmt.Errorf("database error: %w", err)
	}
	return append(started, future...), nil
}
