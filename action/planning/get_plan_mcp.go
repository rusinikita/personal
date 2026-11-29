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
	Description: `Return one plan with all its blocks in queue order, each with activity_name, step_name and done_at when done.

Without plan_id: the open plan, else the newest one with expired = true (time to draw conclusions and plan the next period). No plans at all is an error.

expired: ends_at has passed. current_block_id: the first pending block, the one to work on now; absent for an expired plan or when every block is done.`,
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
