package planning

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var MarkPlanBlockDoneMCPDefinition = mcp.Tool{
	Name: "mark_plan_block_done",
	Annotations: &mcp.ToolAnnotations{
		Title: "Mark a plan block done",
	},
	Description: `Mark a pending block of the open plan done: creates a progress point on the block's activity and links it to the block.

Inputs:
- block_id: required; any pending block, not only the current one
- value: (optional) -2..+2, default +1
- comment: (optional) the user's own words; the note of the point is the block's title, followed by the comment

A repeatable step of the block is recorded as executed (executed_step_id); a one_time step stays open and is closed with edit_step as usual.
For a spike block, the same text is appended to the idea's body (the spike outcome).
The planning block of 70 «Еженедельное планирование» marked done with a comment is the ritual summary point.

A done block or a block of an ended plan fails, and so does a value out of range; nothing is written then.
Deleting the point (delete_progress_point) makes the block pending again.`,
}

type MarkPlanBlockDoneInput struct {
	BlockID int64  `json:"block_id" jsonschema:"Block ID"`
	Value   *int   `json:"value,omitempty" jsonschema:"Progress value from -2 to +2, default +1"`
	Comment string `json:"comment,omitempty" jsonschema:"The user's own words, added to the note after the block's title"`
}

// CreatedPoint is the progress point a block was done as.
type CreatedPoint struct {
	ID             int64  `json:"id" jsonschema:"Progress point ID"`
	ActivityID     int64  `json:"activity_id" jsonschema:"Activity of the point"`
	Value          int    `json:"value" jsonschema:"Progress value"`
	Note           string `json:"note" jsonschema:"Block title, followed by the comment"`
	ProgressAt     string `json:"progress_at" jsonschema:"When the point was logged (ISO8601)"`
	ExecutedStepID *int64 `json:"executed_step_id,omitempty" jsonschema:"Repeatable step recorded as executed"`
}

type MarkPlanBlockDoneOutput struct {
	Block    BlockResult  `json:"block" jsonschema:"The done block"`
	Progress CreatedPoint `json:"progress" jsonschema:"The created progress point"`
}

// defaultDoneValue is the value of a point when a block is marked done
// without one.
const defaultDoneValue = 1

func MarkPlanBlockDone(ctx context.Context, _ *mcp.CallToolRequest, input MarkPlanBlockDoneInput) (*mcp.CallToolResult, MarkPlanBlockDoneOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, MarkPlanBlockDoneOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, MarkPlanBlockDoneOutput{}, fmt.Errorf("user_id not available in context")
	}

	value := defaultDoneValue
	if input.Value != nil {
		value = *input.Value
	}

	block, point, err := markBlockDone(ctx, db, userID, input.BlockID, value, input.Comment)
	if err != nil {
		return nil, MarkPlanBlockDoneOutput{}, err
	}

	return nil, MarkPlanBlockDoneOutput{
		Block: blockToResult(*block),
		Progress: CreatedPoint{
			ID:             point.ID,
			ActivityID:     point.ActivityID,
			Value:          point.Value,
			Note:           point.Note,
			ProgressAt:     point.ProgressAt.Format(time.RFC3339),
			ExecutedStepID: point.ExecutedStepID,
		},
	}, nil
}
