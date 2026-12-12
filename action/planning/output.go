package planning

import (
	"time"

	"personal/domain"
)

// BlockResult is one plan block as returned by the planning MCP tools.
type BlockResult struct {
	ID              int64  `json:"id" jsonschema:"Block ID"`
	Position        int    `json:"position" jsonschema:"Place in the queue"`
	ActivityID      int64  `json:"activity_id" jsonschema:"Activity worked on"`
	ActivityName    string `json:"activity_name" jsonschema:"Activity name"`
	StepID          *int64 `json:"step_id,omitempty" jsonschema:"Step the block is narrowed to"`
	StepName        string `json:"step_name,omitempty" jsonschema:"Step name"`
	IdeaID          *int64 `json:"idea_id,omitempty" jsonschema:"Idea of a spike block"`
	TypeID          *int64 `json:"type_id,omitempty" jsonschema:"Block type; absent for the built-in default type (type_name «default»)"`
	TypeName        string `json:"type_name,omitempty" jsonschema:"Block type name"`
	Title           string `json:"title" jsonschema:"What the block is, in the user's words"`
	Priority        string `json:"priority" jsonschema:"vital, important or optional"`
	ProgressPointID *int64 `json:"progress_point_id,omitempty" jsonschema:"Progress point the block was done as; absent while pending"`
	DoneAt          string `json:"done_at,omitempty" jsonschema:"When the block was done (ISO8601)"`
	StartsAt        string `json:"starts_at,omitempty" jsonschema:"Start of the block's slot (ISO8601), computed from its type and bounds at the time of the call; in the past for a missed block; absent when it has no time"`
	EndsAt          string `json:"ends_at,omitempty" jsonschema:"End of the block's slot (ISO8601)"`
	CreatedAt       string `json:"created_at" jsonschema:"When the block was added to the plan (ISO8601)"`
	Unplanned       bool   `json:"unplanned,omitempty" jsonschema:"true when the block was added more than 6 hours after the plan was created"`
	NotBefore       string `json:"not_before,omitempty" jsonschema:"Bound (ISO8601): the slot starts no earlier"`
	NotAfter        string `json:"not_after,omitempty" jsonschema:"Bound (ISO8601): the slot ends no later"`
	Missed          bool   `json:"missed,omitempty" jsonschema:"true when the block's bounds have passed while it was pending: it stays at its last slot inside them, in the past, and isn't the current block"`
}

// PlanResult is a plan with its blocks.
type PlanResult struct {
	ID             int64         `json:"id" jsonschema:"Plan ID"`
	Focus          string        `json:"focus" jsonschema:"What must happen for the period to count as a success"`
	CreatedAt      string        `json:"created_at" jsonschema:"Start of the period (ISO8601)"`
	EndsAt         string        `json:"ends_at" jsonschema:"End of the period (ISO8601)"`
	Expired        bool          `json:"expired" jsonschema:"true when ends_at has passed: time to draw conclusions and plan the next period"`
	CurrentBlockID *int64        `json:"current_block_id,omitempty" jsonschema:"The pending block whose slot is now or comes next (with no slots, the first pending one); absent for an expired plan or when every block is done"`
	Blocks         []BlockResult `json:"blocks" jsonschema:"Blocks in queue order"`
}

func blockToResult(b domain.PlanBlock) BlockResult {
	r := BlockResult{
		ID:              b.ID,
		Position:        b.Position,
		ActivityID:      b.ActivityID,
		ActivityName:    b.ActivityName,
		StepID:          b.StepID,
		IdeaID:          b.IdeaID,
		TypeID:          b.TypeID,
		Title:           b.Title,
		Priority:        string(b.Priority),
		ProgressPointID: b.ProgressPointID,
		CreatedAt:       b.CreatedAt.Format(time.RFC3339),
		Unplanned:       b.Unplanned,
		Missed:          b.Missed,
	}
	if b.NotBefore != nil {
		r.NotBefore = b.NotBefore.Format(time.RFC3339)
	}
	if b.NotAfter != nil {
		r.NotAfter = b.NotAfter.Format(time.RFC3339)
	}
	if b.StepName != nil {
		r.StepName = *b.StepName
	}
	if b.TypeName != nil {
		r.TypeName = *b.TypeName
	}
	if b.DoneAt != nil {
		r.DoneAt = b.DoneAt.Format(time.RFC3339)
	}
	if b.StartsAt != nil && b.EndsAt != nil {
		r.StartsAt = b.StartsAt.Format(time.RFC3339)
		r.EndsAt = b.EndsAt.Format(time.RFC3339)
	}
	return r
}

func planToResult(plan *domain.Plan, at time.Time) PlanResult {
	r := PlanResult{
		ID:        plan.ID,
		Focus:     plan.Focus,
		CreatedAt: plan.CreatedAt.Format(time.RFC3339),
		EndsAt:    plan.EndsAt.Format(time.RFC3339),
		Expired:   expired(plan, at),
		Blocks:    make([]BlockResult, len(plan.Blocks)),
	}
	for i, b := range plan.Blocks {
		r.Blocks[i] = blockToResult(b)
	}
	if current := CurrentBlock(plan, at); current != nil {
		r.CurrentBlockID = &current.ID
	}
	return r
}
