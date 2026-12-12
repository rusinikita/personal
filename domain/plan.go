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
	TypeID          *int64            `json:"type_id,omitempty" db:"type_id" jsonschema:"Block type; nil only for blocks made before types, which get no time"`
	Position        int               `json:"position" db:"position"`
	ActivityID      int64             `json:"activity_id" db:"activity_id" jsonschema:"Activity worked on; 70 «Еженедельное планирование» for a spike on a new idea"`
	StepID          *int64            `json:"step_id,omitempty" db:"step_id"`
	IdeaID          *int64            `json:"idea_id,omitempty" db:"idea_id" jsonschema:"Set for a spike: the idea in status spike this block thinks about"`
	Title           string            `json:"title" db:"title" jsonschema:"What the block is, in the user's words; becomes the note of the point"`
	Priority        PlanBlockPriority `json:"priority" db:"priority" jsonschema:"vital: the week stands on it; important: should happen; optional: can be sacrificed"`
	NotBefore       *time.Time        `json:"not_before,omitempty" db:"not_before" jsonschema:"Optional bound: the slot starts no earlier, inside the type's window"`
	NotAfter        *time.Time        `json:"not_after,omitempty" db:"not_after" jsonschema:"Optional bound: the slot ends no later, inside the type's window"`
	ProgressPointID *int64            `json:"progress_point_id,omitempty" db:"progress_point_id"` // nil = pending
	CreatedAt       time.Time         `json:"created_at" db:"created_at"`
	// Computed on read from the plan's CreatedAt, never stored
	Unplanned bool      `json:"unplanned,omitempty" db:"-"` // created more than 6h after the plan
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
	// Read-only, filled by ListPlanBlocks
	ActivityName string     `json:"activity_name" db:"activity_name"`
	StepName     *string    `json:"step_name,omitempty" db:"step_name"`
	TypeName     *string    `json:"type_name,omitempty" db:"type_name"`
	DoneAt       *time.Time `json:"done_at,omitempty" db:"done_at"` // created_at of the point
	// Computed by planning.LayOut, never stored; nil = no time (pending in an
	// expired plan)
	StartsAt *time.Time `json:"starts_at,omitempty" db:"-"`
	EndsAt   *time.Time `json:"ends_at,omitempty" db:"-"`
	Missed   bool       `json:"missed,omitempty" db:"-"` // pending, at its last slot inside the bounds, in the past
}

// Bounded reports whether the block has its own time bounds.
func (b PlanBlock) Bounded() bool {
	return b.NotBefore != nil || b.NotAfter != nil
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

// PlanBlockType says how blocks of the type are laid out in time; shared by
// all plans of the user.
type PlanBlockType struct {
	ID        int64             `json:"id" db:"id"`
	UserID    int64             `json:"-" db:"user_id"`
	Name      string            `json:"name" db:"name" jsonschema:"Short name, e.g. quick, work, personal"`
	Schedule  PlanBlockSchedule `json:"schedule" db:"schedule"` // JSONB
	CreatedAt time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt time.Time         `json:"updated_at" db:"updated_at"`
}

// PlanBlockSchedule is when and how long blocks of a type go; stored as JSONB.
// Window times are Asia/Nicosia wall-clock times; a window doesn't cross midnight.
type PlanBlockSchedule struct {
	DurationMinutes int    `json:"duration_minutes" jsonschema:"Length of one block, 5-480 minutes"`
	Weekdays        []int  `json:"weekdays" jsonschema:"Days of the window, ISO: 1 = Monday .. 7 = Sunday"`
	WindowStart     string `json:"window_start" jsonschema:"Window start, HH:MM, Asia/Nicosia"`
	WindowEnd       string `json:"window_end" jsonschema:"Window end, HH:MM, Asia/Nicosia, after the start"`
	MaxPerDay       *int   `json:"max_per_day,omitempty" jsonschema:"At most this many blocks a day; empty = fill the window"`
}
