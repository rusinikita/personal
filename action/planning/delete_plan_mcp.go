package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
	"personal/util"
)

var DeletePlanMCPDefinition = mcp.Tool{
	Name: "delete_plan",
	Annotations: &mcp.ToolAnnotations{
		DestructiveHint: util.Ptr(true),
		Title:           "Delete a plan",
	},
	Description: `Hard-delete a plan and its blocks; the progress points of done blocks stay.

Deleting the open plan does not reopen the previous one.`,
}

type DeletePlanInput struct {
	PlanID int64 `json:"plan_id" jsonschema:"Plan ID"`
}

type DeletePlanOutput struct {
	DeletedPlanID int64 `json:"deleted_plan_id" jsonschema:"ID of the deleted plan"`
}

func DeletePlan(ctx context.Context, _ *mcp.CallToolRequest, input DeletePlanInput) (*mcp.CallToolResult, DeletePlanOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, DeletePlanOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, DeletePlanOutput{}, fmt.Errorf("user_id not available in context")
	}

	plan, err := db.GetPlan(ctx, input.PlanID, userID)
	if err != nil {
		return nil, DeletePlanOutput{}, fmt.Errorf("database error: %w", err)
	}
	if plan == nil {
		return nil, DeletePlanOutput{}, fmt.Errorf("plan not found")
	}
	if err := db.DeletePlan(ctx, plan.ID, userID); err != nil {
		return nil, DeletePlanOutput{}, fmt.Errorf("failed to delete plan: %w", err)
	}

	return nil, DeletePlanOutput{DeletedPlanID: plan.ID}, nil
}
