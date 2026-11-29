package domain

import "time"

// PlanBlockPriority says how much the period depends on a block (see
// docs/functions/planning-spec.md).
type PlanBlockPriority string

const (
	PlanBlockPriorityVital     PlanBlockPriority = "vital"
	PlanBlockPriorityImportant PlanBlockPriority = "important"
	PlanBlockPriorityOptional  PlanBlockPriority = "optional"
)

// PlanBlockPriorities are every priority, most important first.
var PlanBlockPriorities = []PlanBlockPriority{PlanBlockPriorityVital, PlanBlockPriorityImportant, PlanBlockPriorityOptional}

// Plan is the focus and the queue of work blocks for a period; it is open
// while EndsAt is in the future.
type Plan struct {
	ID        int64       `json:"id" db:"id"`
	UserID    int64       `json:"-" db:"user_id"`
	Focus     string      `json:"focus" db:"focus" jsonschema:"What must happen for the period to count as a success, in the user's words"`
	EndsAt    time.Time   `json:"ends_at" db:"ends_at" jsonschema:"End of the period; the plan is open while ends_at is in the future"`
	CreatedAt time.Time   `json:"created_at" db:"created_at" jsonschema:"Start of the period"`
	UpdatedAt time.Time   `json:"updated_at" db:"updated_at"`
	Blocks    []PlanBlock `json:"blocks" db:"-"`
}

// PlanBlock is one session of work on an activity in a plan's queue; it is
// done when ProgressPointID is set.
type PlanBlock struct {
	ID              int64             `json:"id" db:"id"`
	UserID          int64             `json:"-" db:"user_id"`
	PlanID          int64             `json:"plan_id" db:"plan_id"`
	Position        int               `json:"position" db:"position"`
	ActivityID      int64             `json:"activity_id" db:"activity_id" jsonschema:"Activity worked on; 70 «Еженедельное планирование» for a spike on a new idea"`
	StepID          *int64            `json:"step_id,omitempty" db:"step_id"`
	IdeaID          *int64            `json:"idea_id,omitempty" db:"idea_id" jsonschema:"Set for a spike: the idea in status spike this block thinks about"`
	Title           string            `json:"title" db:"title" jsonschema:"What the block is, in the user's words; becomes the note of the point"`
	Priority        PlanBlockPriority `json:"priority" db:"priority" jsonschema:"vital: the week stands on it; important: should happen; optional: can be sacrificed"`
	ProgressPointID *int64            `json:"progress_point_id,omitempty" db:"progress_point_id"` // nil = pending
	CreatedAt       time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at" db:"updated_at"`
	// Read-only, filled by ListPlanBlocks
	ActivityName string     `json:"activity_name" db:"activity_name"`
	StepName     *string    `json:"step_name,omitempty" db:"step_name"`
	DoneAt       *time.Time `json:"done_at,omitempty" db:"done_at"` // created_at of the point
}

// Done reports whether the block has its progress point.
func (b PlanBlock) Done() bool {
	return b.ProgressPointID != nil
}

// PlanFilter defines query parameters for listing plans
type PlanFilter struct {
	UserID   int64
	OpenAt   *time.Time // ends_at > OpenAt (the open plan)
	EndsFrom *time.Time // ends_at >= EndsFrom
	EndsTo   *time.Time // ends_at < EndsTo
	Limit    int        // 0 = all; ordered by ends_at DESC
}
