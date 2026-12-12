package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var AddPlanBlocksMCPDefinition = mcp.Tool{
	Name: "add_plan_blocks",
	Annotations: &mcp.ToolAnnotations{
		Title: "Add blocks to the open plan",
	},
	Description: `Append blocks to the end of the open plan's queue, in the given order.

Each block has the same fields as in create_plan: activity_id, title, priority, optional type_id (omitted = the built-in «default» type: 60 min, any time of any day, at most 2 a day), step_id, idea_id, not_before and not_after.
Every block is validated before anything is written. An ended plan fails.`,
}

type AddPlanBlocksInput struct {
	Blocks []BlockInput `json:"blocks" jsonschema:"Blocks to append, in queue order, at least one"`
}

type AddPlanBlocksOutput struct {
	Plan PlanResult `json:"plan" jsonschema:"The plan with its blocks"`
}

func AddPlanBlocks(ctx context.Context, _ *mcp.CallToolRequest, input AddPlanBlocksInput) (*mcp.CallToolResult, AddPlanBlocksOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, AddPlanBlocksOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, AddPlanBlocksOutput{}, fmt.Errorf("user_id not available in context")
	}

	at := now()
	plan, err := requireOpenPlan(ctx, db, userID, at)
	if err != nil {
		return nil, AddPlanBlocksOutput{}, err
	}
	blocks, err := validateBlocks(ctx, db, userID, input.Blocks)
	if err != nil {
		return nil, AddPlanBlocksOutput{}, err
	}

	position := 0
	if len(plan.Blocks) > 0 {
		position = plan.Blocks[len(plan.Blocks)-1].Position
	}
	for i := range blocks {
		position++
		blocks[i].PlanID = plan.ID
		blocks[i].Position = position
		if _, err := db.CreatePlanBlock(ctx, &blocks[i]); err != nil {
			return nil, AddPlanBlocksOutput{}, fmt.Errorf("failed to add block: %w", err)
		}
	}

	if _, err := withBlocks(ctx, db, userID, plan); err != nil {
		return nil, AddPlanBlocksOutput{}, err
	}
	return nil, AddPlanBlocksOutput{Plan: planToResult(plan, at)}, nil
}
