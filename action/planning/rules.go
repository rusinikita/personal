// Package planning holds the plan of a period: a focus and an ordered queue
// of work blocks, laid out in time by their type on every read (see
// docs/functions/planning-spec.md).
package planning

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"personal/action/ideas"
	"personal/action/progress"
	"personal/domain"
	"personal/gateways"
)

// displayTimezone is where plan dates are shown.
const displayTimezone = "Asia/Nicosia"

var (
	displayLocationOnce sync.Once
	displayLocation     *time.Location
	displayLocationErr  error
)

// location is the display timezone, loaded once.
func location() (*time.Location, error) {
	displayLocationOnce.Do(func() {
		displayLocation, displayLocationErr = time.LoadLocation(displayTimezone)
	})
	return displayLocation, displayLocationErr
}

// commentSeparator goes between a block's title and the comment given when
// it is marked done.
const commentSeparator = "\n\n"

// errBlockNotFound is a missing or another user's block; the web handlers
// answer it with 404.
var errBlockNotFound = errors.New("plan block not found")

// BlockInput is one block to add to a plan, shared by create_plan and
// add_plan_blocks.
type BlockInput struct {
	ActivityID int64  `json:"activity_id" jsonschema:"Activity worked on; 70 «Еженедельное планирование» for the planning block and for a spike on a new idea"`
	Title      string `json:"title" jsonschema:"What the block is, in the user's words; becomes the note of the point"`
	Priority   string `json:"priority" jsonschema:"vital (the week stands on it), important (should happen) or optional (can be sacrificed)"`
	StepID     *int64 `json:"step_id,omitempty" jsonschema:"Optional active step of the activity the block is narrowed to"`
	IdeaID     *int64 `json:"idea_id,omitempty" jsonschema:"Spike: an idea in status spike this block thinks about"`
	TypeID     *int64 `json:"type_id,omitempty" jsonschema:"Block type (list_plan_block_types); sets when the block is laid out. Omitted = the built-in default type: 60 min, any time, at most 2 a day"`
	NotBefore  string `json:"not_before,omitempty" jsonschema:"Optional bound (ISO8601): the block's slot starts no earlier, inside its type's window"`
	NotAfter   string `json:"not_after,omitempty" jsonschema:"Optional bound (ISO8601), in the future: the block's slot ends no later, inside its type's window"`
}

// unplannedAfter is how long after the plan's creation an added block counts
// as unplanned.
const unplannedAfter = 6 * time.Hour

func now() time.Time {
	return time.Now().UTC()
}

func parsePriority(raw string) (domain.PlanBlockPriority, error) {
	for _, p := range domain.PlanBlockPriorities {
		if string(p) == raw {
			return p, nil
		}
	}
	return "", fmt.Errorf("invalid priority %q: use vital, important or optional", raw)
}

// validateBlock checks one new block and returns it ready to write.
func validateBlock(ctx context.Context, db gateways.DB, userID int64, input BlockInput) (domain.PlanBlock, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return domain.PlanBlock{}, fmt.Errorf("block title is required")
	}
	priority, err := parsePriority(input.Priority)
	if err != nil {
		return domain.PlanBlock{}, err
	}

	activity, err := db.GetActivity(ctx, input.ActivityID, userID)
	if err != nil {
		return domain.PlanBlock{}, fmt.Errorf("database error: %w", err)
	}
	if activity == nil {
		return domain.PlanBlock{}, fmt.Errorf("activity %d not found", input.ActivityID)
	}
	if activity.Status != domain.ActivityStatusActive && activity.Status != domain.ActivityStatusPaused {
		return domain.PlanBlock{}, fmt.Errorf("activity %d «%s» is %s, only an active or paused activity can be planned", activity.ID, activity.Name, activity.Status)
	}

	block := domain.PlanBlock{UserID: userID, ActivityID: activity.ID, Title: title, Priority: priority}
	if input.StepID != nil {
		if err := checkStep(ctx, db, userID, activity.ID, *input.StepID); err != nil {
			return domain.PlanBlock{}, err
		}
		block.StepID = input.StepID
	}
	if input.IdeaID != nil {
		if err := checkSpikeIdea(ctx, db, userID, *input.IdeaID); err != nil {
			return domain.PlanBlock{}, err
		}
		block.IdeaID = input.IdeaID
	}
	if input.TypeID != nil {
		if _, err := getBlockType(ctx, db, userID, *input.TypeID); err != nil {
			return domain.PlanBlock{}, err
		}
		block.TypeID = input.TypeID
	}
	if block.NotBefore, err = parseBound("not_before", input.NotBefore); err != nil {
		return domain.PlanBlock{}, err
	}
	if block.NotAfter, err = parseBound("not_after", input.NotAfter); err != nil {
		return domain.PlanBlock{}, err
	}
	if err := checkBounds(ctx, db, userID, block, now()); err != nil {
		return domain.PlanBlock{}, err
	}
	return block, nil
}

// parseBound parses an optional ISO8601 bound; empty = none.
func parseBound(name, raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("invalid %s format, expected RFC3339: %w", name, err)
	}
	t = t.UTC()
	return &t, nil
}

// checkBounds requires not_after in the future and after not_before, and at
// least one slot of the block's type inside the bounds; no bounds pass.
func checkBounds(ctx context.Context, db gateways.DB, userID int64, block domain.PlanBlock, at time.Time) error {
	if !block.Bounded() {
		return nil
	}
	if block.NotAfter != nil && !block.NotAfter.After(at) {
		return fmt.Errorf("not_after must be in the future")
	}
	if block.NotBefore != nil && block.NotAfter != nil && !block.NotAfter.After(*block.NotBefore) {
		return fmt.Errorf("not_after must be after not_before")
	}
	blockType := DefaultType()
	if block.TypeID != nil {
		t, err := getBlockType(ctx, db, userID, *block.TypeID)
		if err != nil {
			return err
		}
		blockType = *t
	}
	loc, err := location()
	if err != nil {
		return fmt.Errorf("failed to load timezone: %w", err)
	}
	if !FitsBounds(blockType, block.NotBefore, block.NotAfter, at, loc) {
		sch := blockType.Schedule
		return fmt.Errorf("no %d-minute slot of type «%s» (%s–%s) fits inside the block's bounds: widen them or pick another type", sch.DurationMinutes, blockType.Name, sch.WindowStart, sch.WindowEnd)
	}
	return nil
}

// checkStep requires an active step of the block's activity.
func checkStep(ctx context.Context, db gateways.DB, userID, activityID, stepID int64) error {
	step, err := db.GetStep(ctx, stepID, userID)
	if err != nil {
		return fmt.Errorf("database error: %w", err)
	}
	if step == nil || step.ActivityID != activityID {
		return fmt.Errorf("step %d not found for activity %d", stepID, activityID)
	}
	if step.Status != domain.StepStatusActive {
		return fmt.Errorf("step %d «%s» is not active", step.ID, step.Name)
	}
	return nil
}

// checkSpikeIdea requires the user's idea in status spike.
func checkSpikeIdea(ctx context.Context, db gateways.DB, userID, ideaID int64) error {
	idea, err := db.GetIdea(ctx, ideaID, userID)
	if err != nil {
		return fmt.Errorf("database error: %w", err)
	}
	if idea == nil {
		return fmt.Errorf("idea %d not found", ideaID)
	}
	if idea.Status != domain.IdeaStatusSpike {
		return fmt.Errorf("idea %d is in status %s, a spike block needs an idea in status spike", idea.ID, idea.Status)
	}
	return nil
}

// validateBlocks checks every block before anything is written.
func validateBlocks(ctx context.Context, db gateways.DB, userID int64, inputs []BlockInput) ([]domain.PlanBlock, error) {
	if len(inputs) == 0 {
		return nil, fmt.Errorf("blocks are required: give at least one block")
	}
	blocks := make([]domain.PlanBlock, len(inputs))
	for i, input := range inputs {
		block, err := validateBlock(ctx, db, userID, input)
		if err != nil {
			return nil, fmt.Errorf("block %d: %w", i+1, err)
		}
		blocks[i] = block
	}
	return blocks, nil
}

func expired(plan *domain.Plan, at time.Time) bool {
	return !plan.EndsAt.After(at)
}

// withBlocks fills plan.Blocks in queue order, laid out at now.
func withBlocks(ctx context.Context, db gateways.DB, userID int64, plan *domain.Plan) (*domain.Plan, error) {
	blocks, err := db.ListPlanBlocks(ctx, []int64{plan.ID}, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to load plan blocks: %w", err)
	}
	plan.Blocks = blocks
	for i := range plan.Blocks {
		plan.Blocks[i].Unplanned = plan.Blocks[i].CreatedAt.After(plan.CreatedAt.Add(unplannedAfter))
	}
	types, err := db.ListPlanBlockTypes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to load block types: %w", err)
	}
	loc, err := location()
	if err != nil {
		return nil, fmt.Errorf("failed to load timezone: %w", err)
	}
	LayOut(plan, types, now(), loc)
	return plan, nil
}

// firstPlan returns the first plan of filter with its blocks, nil when none.
func firstPlan(ctx context.Context, db gateways.DB, filter domain.PlanFilter) (*domain.Plan, error) {
	filter.Limit = 1
	plans, err := db.ListPlans(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to load plans: %w", err)
	}
	if len(plans) == 0 {
		return nil, nil
	}
	return withBlocks(ctx, db, filter.UserID, &plans[0])
}

// openPlan is the plan with ends_at after at, with its blocks; nil when none.
func openPlan(ctx context.Context, db gateways.DB, userID int64, at time.Time) (*domain.Plan, error) {
	return firstPlan(ctx, db, domain.PlanFilter{UserID: userID, OpenAt: &at})
}

// requireOpenPlan is openPlan that fails when there is none.
func requireOpenPlan(ctx context.Context, db gateways.DB, userID int64, at time.Time) (*domain.Plan, error) {
	plan, err := openPlan(ctx, db, userID, at)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, fmt.Errorf("there is no open plan: the last one has ended, create a new one with create_plan")
	}
	return plan, nil
}

// shownPlan is the plan the screens and get_plan show by default: the open
// plan, else the newest one (expired); nil when the user has no plans.
func shownPlan(ctx context.Context, db gateways.DB, userID int64, at time.Time) (*domain.Plan, error) {
	plan, err := openPlan(ctx, db, userID, at)
	if err != nil || plan != nil {
		return plan, err
	}
	return firstPlan(ctx, db, domain.PlanFilter{UserID: userID})
}

func blockIndex(plan *domain.Plan, blockID int64) int {
	for i := range plan.Blocks {
		if plan.Blocks[i].ID == blockID {
			return i
		}
	}
	return -1
}

// pendingBlock finds a pending block of the open plan. A block of an ended
// plan or a done block fails with a clear error; a missing or another user's
// block fails with errBlockNotFound.
func pendingBlock(ctx context.Context, db gateways.DB, userID, blockID int64, at time.Time) (*domain.Plan, *domain.PlanBlock, error) {
	plan, err := openPlan(ctx, db, userID, at)
	if err != nil {
		return nil, nil, err
	}
	if plan != nil {
		if i := blockIndex(plan, blockID); i >= 0 {
			block := &plan.Blocks[i]
			if block.Done() {
				return nil, nil, fmt.Errorf("block %d «%s» is already done", block.ID, block.Title)
			}
			return plan, block, nil
		}
	}

	_, b, err := findBlock(ctx, db, userID, blockID)
	if err != nil {
		return nil, nil, err
	}
	return nil, nil, fmt.Errorf("block %d «%s» belongs to a plan that has ended", b.ID, b.Title)
}

// findBlock finds one of the user's blocks in any plan and returns it with
// its plan, laid out at now; errBlockNotFound for a missing or another
// user's block.
func findBlock(ctx context.Context, db gateways.DB, userID, blockID int64) (*domain.Plan, *domain.PlanBlock, error) {
	plans, err := db.ListPlans(ctx, domain.PlanFilter{UserID: userID})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load plans: %w", err)
	}
	planIDs := make([]int64, len(plans))
	for i, p := range plans {
		planIDs[i] = p.ID
	}
	blocks, err := db.ListPlanBlocks(ctx, planIDs, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load plan blocks: %w", err)
	}
	for _, b := range blocks {
		if b.ID != blockID {
			continue
		}
		for i := range plans {
			if plans[i].ID != b.PlanID {
				continue
			}
			plan, err := withBlocks(ctx, db, userID, &plans[i])
			if err != nil {
				return nil, nil, err
			}
			return plan, &plan.Blocks[blockIndex(plan, blockID)], nil
		}
	}
	return nil, nil, errBlockNotFound
}

// otherPendingOnStep reports whether another pending block of the plan has
// block's step.
func otherPendingOnStep(plan *domain.Plan, block *domain.PlanBlock) bool {
	for _, b := range plan.Blocks {
		if b.ID != block.ID && !b.Done() && b.StepID != nil && *b.StepID == *block.StepID {
			return true
		}
	}
	return false
}

// markBlockDone is the one path behind mark_plan_block_done and the tablet's
// done buttons: a progress point with the title (and the comment) as its
// note, the same text appended to a spike's idea, then the block linked to
// the point. Everything is checked before the first write.
func markBlockDone(ctx context.Context, db gateways.DB, userID, blockID int64, value int, comment string) (*domain.PlanBlock, *domain.ActivityPoint, error) {
	plan, block, err := pendingBlock(ctx, db, userID, blockID, now())
	if err != nil {
		return nil, nil, err
	}

	note := block.Title
	if c := strings.TrimSpace(strings.ReplaceAll(comment, "\r\n", "\n")); c != "" {
		note += commentSeparator + c
	}

	// A repeatable step is recorded as executed; a one_time step is closed
	// by the plan's last pending block on it. A step closed since planning is
	// skipped.
	var executedStepID *int64
	var closeStep *domain.Step
	if block.StepID != nil {
		step, err := db.GetStep(ctx, *block.StepID, userID)
		if err != nil {
			return nil, nil, fmt.Errorf("database error: %w", err)
		}
		if step != nil && step.Status == domain.StepStatusActive {
			switch {
			case step.Type == domain.StepTypeRepeatable:
				executedStepID = block.StepID
			case step.Type == domain.StepTypeOneTime && !otherPendingOnStep(plan, block):
				closeStep = step
			}
		}
	}

	if block.IdeaID != nil {
		idea, err := db.GetIdea(ctx, *block.IdeaID, userID)
		if err != nil {
			return nil, nil, fmt.Errorf("database error: %w", err)
		}
		if idea == nil {
			return nil, nil, fmt.Errorf("idea %d of the spike not found", *block.IdeaID)
		}
		if idea.Status == domain.IdeaStatusResolved {
			return nil, nil, fmt.Errorf("idea %d of the spike is resolved, its outcome can't be appended", idea.ID)
		}
	}

	point, err := progress.CreatePoint(ctx, db, userID, block.ActivityID, value, note, nil, time.Time{}, executedStepID)
	if err != nil {
		return nil, nil, err
	}

	if block.IdeaID != nil {
		if _, err := ideas.ApplyUpdate(ctx, db, userID, ideas.UpdateIdeaInput{IdeaID: *block.IdeaID, AppendBody: &note}); err != nil {
			return nil, nil, err
		}
	}

	block.ProgressPointID = &point.ID
	if err := db.UpdatePlanBlock(ctx, block); err != nil {
		return nil, nil, fmt.Errorf("failed to update plan block: %w", err)
	}

	if closeStep != nil {
		closedAt := now()
		closeStep.Status = domain.StepStatusFinished
		closeStep.ClosedAt = &closedAt
		closeStep.CompletedByProgressPointID = &point.ID
		if err := db.UpdateStep(ctx, closeStep); err != nil {
			return nil, nil, fmt.Errorf("failed to close step: %w", err)
		}
	}

	if _, err := withBlocks(ctx, db, userID, plan); err != nil {
		return nil, nil, err
	}
	return &plan.Blocks[blockIndex(plan, blockID)], point, nil
}

// activeTypes are the plan's active types at the time (see ActiveTypes); next
// reports that they are the next window, not an open one.
func activeTypes(ctx context.Context, db gateways.DB, userID int64, plan *domain.Plan, at time.Time) (active []domain.PlanBlockType, next bool, err error) {
	types, err := db.ListPlanBlockTypes(ctx, userID)
	if err != nil {
		return nil, false, fmt.Errorf("failed to load block types: %w", err)
	}
	loc, err := location()
	if err != nil {
		return nil, false, fmt.Errorf("failed to load timezone: %w", err)
	}
	active, next = ActiveTypes(plan, types, at, loc)
	return active, next, nil
}

func isActive(active []domain.PlanBlockType, typeID int64) bool {
	for _, t := range active {
		if t.ID == typeID {
			return true
		}
	}
	return false
}

// firstPendingOfType is the first pending block without bounds of the type
// in queue order.
func firstPendingOfType(plan *domain.Plan, typeID int64) *domain.PlanBlock {
	for i := range plan.Blocks {
		b := &plan.Blocks[i]
		if !b.Done() && !b.Bounded() && typeKey(*b) == typeID {
			return b
		}
	}
	return nil
}

// raiseBlock swaps a pending block without bounds of the open plan with the
// first such block of its type, so the two also swap their slots.
func raiseBlock(ctx context.Context, db gateways.DB, userID, blockID int64) error {
	plan, block, err := pendingBlock(ctx, db, userID, blockID, now())
	if err != nil {
		return err
	}
	if block.Bounded() {
		return fmt.Errorf("block %d «%s» has time bounds and can't be raised: change its bounds instead", block.ID, block.Title)
	}
	active, _, err := activeTypes(ctx, db, userID, plan, now())
	if err != nil {
		return err
	}
	if !isActive(active, typeKey(*block)) {
		return fmt.Errorf("block %d «%s» can't be raised now: only blocks of an open window, or between windows of the next one, can", block.ID, block.Title)
	}
	first := firstPendingOfType(plan, typeKey(*block))
	if first.ID == block.ID {
		return fmt.Errorf("block %d «%s» is already the first pending block of its type", block.ID, block.Title)
	}
	if err := db.SwapPlanBlocks(ctx, block.ID, first.ID, userID); err != nil {
		return fmt.Errorf("failed to raise block: %w", err)
	}
	return nil
}
