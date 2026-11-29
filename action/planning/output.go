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
	Title           string `json:"title" jsonschema:"What the block is, in the user's words"`
	Priority        string `json:"priority" jsonschema:"vital, important or optional"`
	ProgressPointID *int64 `json:"progress_point_id,omitempty" jsonschema:"Progress point the block was done as; absent while pending"`
	DoneAt          string `json:"done_at,omitempty" jsonschema:"When the block was done (ISO8601)"`
}

// PlanResult is a plan with its blocks.
type PlanResult struct {
	ID             int64         `json:"id" jsonschema:"Plan ID"`
	Focus          string        `json:"focus" jsonschema:"What must happen for the period to count as a success"`
	CreatedAt      string        `json:"created_at" jsonschema:"Start of the period (ISO8601)"`
	EndsAt         string        `json:"ends_at" jsonschema:"End of the period (ISO8601)"`
	Expired        bool          `json:"expired" jsonschema:"true when ends_at has passed: time to draw conclusions and plan the next period"`
	CurrentBlockID *int64        `json:"current_block_id,omitempty" jsonschema:"First pending block in queue order; absent for an expired plan or when every block is done"`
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
		Title:           b.Title,
		Priority:        string(b.Priority),
		ProgressPointID: b.ProgressPointID,
	}
	if b.StepName != nil {
		r.StepName = *b.StepName
	}
	if b.DoneAt != nil {
		r.DoneAt = b.DoneAt.Format(time.RFC3339)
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
	if !r.Expired {
		if current := currentBlock(plan); current != nil {
			r.CurrentBlockID = &current.ID
		}
	}
	return r
}
