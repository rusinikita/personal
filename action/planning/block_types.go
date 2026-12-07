package planning

// Block types: one validation and write path shared by the block type MCP
// tools and the GET /web/plan/types page (see docs/functions/planning-spec.md).

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"personal/domain"
	"personal/gateways"
)

const (
	minBlockMinutes = 5
	maxBlockMinutes = 480
)

// errBlockTypeNotFound is a missing or another user's block type; the web
// handlers answer it with 404.
var errBlockTypeNotFound = errors.New("block type not found")

// BlockTypeResult is a block type as returned by the block type MCP tools.
type BlockTypeResult struct {
	ID            int64                    `json:"id" jsonschema:"Block type ID"`
	Name          string                   `json:"name" jsonschema:"Block type name"`
	Schedule      domain.PlanBlockSchedule `json:"schedule" jsonschema:"Duration, weekly window and daily limit of the type"`
	PendingBlocks int                      `json:"pending_blocks" jsonschema:"Pending blocks of the open plan with this type"`
}

// getBlockType returns the user's block type; errBlockTypeNotFound when it is
// missing or another user's.
func getBlockType(ctx context.Context, db gateways.DB, userID, typeID int64) (*domain.PlanBlockType, error) {
	types, err := db.ListPlanBlockTypes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to load block types: %w", err)
	}
	for i := range types {
		if types[i].ID == typeID {
			return &types[i], nil
		}
	}
	return nil, fmt.Errorf("block type %d: %w", typeID, errBlockTypeNotFound)
}

// validateSchedule checks a schedule and returns it normalized: weekdays
// sorted without duplicates, times as HH:MM.
func validateSchedule(schedule domain.PlanBlockSchedule) (domain.PlanBlockSchedule, error) {
	if schedule.DurationMinutes < minBlockMinutes || schedule.DurationMinutes > maxBlockMinutes {
		return schedule, fmt.Errorf("duration_minutes must be between %d and %d", minBlockMinutes, maxBlockMinutes)
	}
	if len(schedule.Weekdays) == 0 {
		return schedule, fmt.Errorf("weekdays are required: give at least one day, 1 = Monday .. 7 = Sunday")
	}
	seen := map[int]bool{}
	var days []int
	for _, d := range schedule.Weekdays {
		if d < 1 || d > 7 {
			return schedule, fmt.Errorf("invalid weekday %d: use 1 = Monday .. 7 = Sunday", d)
		}
		if !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	sort.Ints(days)
	schedule.Weekdays = days

	start, err := ParseClock(schedule.WindowStart)
	if err != nil {
		return schedule, fmt.Errorf("window_start: %w", err)
	}
	end, err := ParseClock(schedule.WindowEnd)
	if err != nil {
		return schedule, fmt.Errorf("window_end: %w", err)
	}
	if end <= start {
		return schedule, fmt.Errorf("window_end must be after window_start (a window doesn't cross midnight)")
	}
	if end-start < schedule.DurationMinutes {
		return schedule, fmt.Errorf("the window %s–%s is shorter than one block of %d minutes", schedule.WindowStart, schedule.WindowEnd, schedule.DurationMinutes)
	}
	schedule.WindowStart = fmt.Sprintf("%02d:%02d", start/60, start%60)
	schedule.WindowEnd = fmt.Sprintf("%02d:%02d", end/60, end%60)

	if schedule.MaxPerDay != nil && *schedule.MaxPerDay < 1 {
		return schedule, fmt.Errorf("max_per_day must be at least 1, or empty for no limit")
	}
	return schedule, nil
}

// checkTypeName requires a non-empty name no other type of the user has.
func checkTypeName(ctx context.Context, db gateways.DB, userID, typeID int64, raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	if strings.EqualFold(name, DefaultTypeName) {
		return "", fmt.Errorf("«%s» is the built-in type of blocks without a type: pick another name", DefaultTypeName)
	}
	types, err := db.ListPlanBlockTypes(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("failed to load block types: %w", err)
	}
	for _, t := range types {
		if t.ID != typeID && t.Name == name {
			return "", fmt.Errorf("a block type named «%s» already exists", name)
		}
	}
	return name, nil
}

func createBlockType(ctx context.Context, db gateways.DB, userID int64, name string, schedule domain.PlanBlockSchedule) (*domain.PlanBlockType, error) {
	name, err := checkTypeName(ctx, db, userID, 0, name)
	if err != nil {
		return nil, err
	}
	schedule, err = validateSchedule(schedule)
	if err != nil {
		return nil, err
	}
	blockType := &domain.PlanBlockType{UserID: userID, Name: name, Schedule: schedule}
	if _, err := db.CreatePlanBlockType(ctx, blockType); err != nil {
		return nil, fmt.Errorf("failed to create block type: %w", err)
	}
	return blockType, nil
}

// updateBlockType changes the given fields; the schedule is replaced whole.
func updateBlockType(ctx context.Context, db gateways.DB, userID, typeID int64, name *string, schedule *domain.PlanBlockSchedule) (*domain.PlanBlockType, error) {
	if name == nil && schedule == nil {
		return nil, fmt.Errorf("at least one of name or schedule is required")
	}
	blockType, err := getBlockType(ctx, db, userID, typeID)
	if err != nil {
		return nil, err
	}
	if name != nil {
		if blockType.Name, err = checkTypeName(ctx, db, userID, typeID, *name); err != nil {
			return nil, err
		}
	}
	if schedule != nil {
		if blockType.Schedule, err = validateSchedule(*schedule); err != nil {
			return nil, err
		}
	}
	if err := db.UpdatePlanBlockType(ctx, blockType); err != nil {
		return nil, fmt.Errorf("failed to update block type: %w", err)
	}
	return blockType, nil
}

// deleteBlockType deletes a type that no pending block of the open plan has;
// blocks of ended plans become default.
func deleteBlockType(ctx context.Context, db gateways.DB, userID, typeID int64) error {
	blockType, err := getBlockType(ctx, db, userID, typeID)
	if err != nil {
		return err
	}
	pending, err := pendingCounts(ctx, db, userID)
	if err != nil {
		return err
	}
	if n := pending[typeID]; n > 0 {
		return fmt.Errorf("block type «%s» has %d pending blocks in the open plan: move them to another type with edit_plan_block or delete them first", blockType.Name, n)
	}
	if err := db.DeletePlanBlockType(ctx, typeID, userID); err != nil {
		return fmt.Errorf("failed to delete block type: %w", err)
	}
	return nil
}

// pendingCounts is the number of pending blocks of the open plan per type.
func pendingCounts(ctx context.Context, db gateways.DB, userID int64) (map[int64]int, error) {
	counts := map[int64]int{}
	plan, err := openPlan(ctx, db, userID, now())
	if err != nil || plan == nil {
		return counts, err
	}
	for _, b := range plan.Blocks {
		if !b.Done() && b.TypeID != nil {
			counts[*b.TypeID]++
		}
	}
	return counts, nil
}

// listBlockTypes returns the user's types, earliest window first, with their
// pending block counts.
func listBlockTypes(ctx context.Context, db gateways.DB, userID int64) ([]BlockTypeResult, error) {
	types, err := db.ListPlanBlockTypes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to load block types: %w", err)
	}
	pending, err := pendingCounts(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(types, func(i, j int) bool {
		si, _ := ParseClock(types[i].Schedule.WindowStart)
		sj, _ := ParseClock(types[j].Schedule.WindowStart)
		return si < sj
	})
	results := make([]BlockTypeResult, len(types))
	for i, t := range types {
		results[i] = blockTypeToResult(t, pending[t.ID])
	}
	return results, nil
}

func blockTypeToResult(t domain.PlanBlockType, pending int) BlockTypeResult {
	return BlockTypeResult{ID: t.ID, Name: t.Name, Schedule: t.Schedule, PendingBlocks: pending}
}
