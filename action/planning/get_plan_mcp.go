package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var GetPlanMCPDefinition = mcp.Tool{
	Name: "get_plan",
	Annotations: &mcp.ToolAnnotations{
		ReadOnlyHint:   true,
		IdempotentHint: true,
		Title:          "Get a plan with its blocks",
	},
	Description: `Return one plan with all its blocks in queue order, each with activity_name, step_name, type_name, done_at when done, created_at, unplanned (added more than 6 hours after the plan was created), not_before / not_after when bounded, and starts_at / ends_at when it has a slot.

Without plan_id: the open plan, else the newest one with expired = true (time to draw conclusions and plan the next period). No plans at all is an error.

expired: ends_at has passed. Slots are computed at the time of the call, never stored: each type's pending blocks take the type's slots in queue order from now, back to back from the window start; an undone block slides to the next free slot, past the window end to the next day of the window; a day that reached the type's max_per_day (done blocks included) is skipped; where windows of two types overlap the higher priority wins, on a tie the block earlier in the plan; a block without a type is of the built-in «default» type: 60 min, any time of any day, at most 2 a day (type_name «default»); the layout doesn't stop at ends_at: every pending block gets its nearest slot as if the period went on, so a slot can end after ends_at; pending blocks of an expired plan have no slot. A done block is shown at the slot it was done in.

Bounded blocks (not_before / not_after) are laid out first, each in its earliest free slot inside its bounds, from the later of the window start and not_before; two bounded blocks that can't both fit overlap. A pending block whose bounds have no slot left after now is missed: it stays at its last slot inside the bounds, in the past, and is never the current block; mark it done or move it with edit_plan_block.

current_block_id: the pending block whose slot is now or comes next, missed ones left out (with no slots, the first pending one), the one to work on now; absent for an expired plan or when every block is done.`,
}

type GetPlanInput struct {
	PlanID *int64 `json:"plan_id,omitempty" jsonschema:"Plan ID; default the open plan, else the newest one"`
}

type GetPlanOutput struct {
	Plan PlanResult `json:"plan" jsonschema:"The plan with its blocks"`
}

func GetPlan(ctx context.Context, _ *mcp.CallToolRequest, input GetPlanInput) (*mcp.CallToolResult, GetPlanOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, GetPlanOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, GetPlanOutput{}, fmt.Errorf("user_id not available in context")
	}

	at := now()
	if input.PlanID != nil {
		plan, err := db.GetPlan(ctx, *input.PlanID, userID)
		if err != nil {
			return nil, GetPlanOutput{}, fmt.Errorf("database error: %w", err)
		}
		if plan == nil {
			return nil, GetPlanOutput{}, fmt.Errorf("plan not found")
		}
		if _, err := withBlocks(ctx, db, userID, plan); err != nil {
			return nil, GetPlanOutput{}, err
		}
		return nil, GetPlanOutput{Plan: planToResult(plan, at)}, nil
	}

	plan, err := shownPlan(ctx, db, userID, at)
	if err != nil {
		return nil, GetPlanOutput{}, err
	}
	if plan == nil {
		return nil, GetPlanOutput{}, fmt.Errorf("there are no plans yet: create one with create_plan")
	}
	return nil, GetPlanOutput{Plan: planToResult(plan, at)}, nil
}
