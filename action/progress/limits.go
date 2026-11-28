package progress

import (
	"context"
	"fmt"
	"strings"

	"personal/action/profile"
	"personal/domain"
	"personal/gateways"
)

// checkActivityLimits is the one WIP-limit check shared by create_activity and
// edit_activity (see docs/functions/progress-spec.md). before is nil on create;
// after is the activity as it will be written. Returns nil when the write adds
// nothing to any count.
func checkActivityLimits(ctx context.Context, db gateways.DB, userID int64, before *domain.Activity, after domain.Activity) error {
	if after.Status != domain.ActivityStatusActive {
		return nil
	}

	beforeCounted := before != nil && before.Status == domain.ActivityStatusActive
	raisesTotal := !beforeCounted
	raisesType := !beforeCounted || before.ProgressType != after.ProgressType
	if !raisesTotal && !raisesType {
		return nil
	}

	limits, err := profile.LoadLimits(ctx, db, userID)
	if err != nil {
		return err
	}
	if before != nil && limits.ExemptActivityIDs[before.ID] {
		return nil
	}

	active, err := profile.ActiveActivities(ctx, db, userID)
	if err != nil {
		return err
	}

	var counted, sameType []domain.Activity
	for _, a := range active {
		if limits.ExemptActivityIDs[a.ID] || (before != nil && a.ID == before.ID) {
			continue
		}
		counted = append(counted, a)
		if a.ProgressType == after.ProgressType {
			sameType = append(sameType, a)
		}
	}

	if raisesTotal && len(counted) >= limits.MaxActiveActivities {
		return limitError("active activity limit", counted, limits.MaxActiveActivities)
	}
	if raisesType && len(sameType) >= limits.MaxActivePerProgressType {
		return limitError(fmt.Sprintf("active %s limit", after.ProgressType), sameType, limits.MaxActivePerProgressType)
	}
	return nil
}

func limitError(name string, counted []domain.Activity, limit int) error {
	names := make([]string, len(counted))
	for i, a := range counted {
		names[i] = fmt.Sprintf("%d «%s»", a.ID, a.Name)
	}
	return fmt.Errorf("%s reached (%d of %d): %s; pause, finish or drop one first",
		name, len(counted), limit, strings.Join(names, ", "))
}
