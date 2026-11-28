package achievements

import (
	"context"
	"fmt"
	"strings"
	"time"

	"personal/action/profile"
	"personal/domain"
	"personal/gateways"
)

// counts reports whether an achievement takes a slot of the limit: it hasn't
// expired yet (no deadline or the deadline not passed), met or not.
func counts(g domain.Achievement, now time.Time) bool {
	return g.EndsAt == nil || !g.EndsAt.Before(now)
}

// checkAchievementLimit is the one limit check shared by create_achievement and
// update_achievement (see docs/functions/achievements-spec.md). before is nil on
// create; after is the achievement as it will be written. Returns "" when the
// write doesn't add to the count, otherwise the error message for the caller.
func checkAchievementLimit(ctx context.Context, db gateways.DB, userID int64, before *domain.Achievement, after domain.Achievement) (string, error) {
	now := time.Now().UTC()
	if !counts(after, now) || (before != nil && counts(*before, now)) {
		return "", nil
	}

	limits, err := profile.LoadLimits(ctx, db, userID)
	if err != nil {
		return "", err
	}

	all, err := db.ListAchievements(ctx, domain.AchievementFilter{UserID: userID})
	if err != nil {
		return "", fmt.Errorf("database error: %w", err)
	}
	var counted []string
	for _, g := range all {
		if before != nil && g.ID == before.ID {
			continue
		}
		if counts(g, now) {
			counted = append(counted, fmt.Sprintf("%d «%s»", g.ID, g.Name))
		}
	}

	if len(counted) < limits.MaxAchievements {
		return "", nil
	}
	return fmt.Sprintf("achievement limit reached (%d of %d): %s; close one first by setting its ends_at",
		len(counted), limits.MaxAchievements, strings.Join(counted, ", ")), nil
}
