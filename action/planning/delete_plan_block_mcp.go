package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
	"personal/util"
)

var DeletePlanBlockMCPDefinition = mcp.Tool{
	Name: "delete_plan_block",
	Annotations: &mcp.ToolAnnotations{
		DestructiveHint: util.Ptr(true),
		Title:           "Delete a pending block of the open plan",
	},
	Description: `Hard-delete a pending block of the open plan.

A done block fails (delete its progress point with delete_progress_point first, which makes it pending again), and so does a block of an ended plan.`,
}

type DeletePlanBlockInput struct {
	BlockID int64 `json:"block_id" jsonschema:"Block ID"`
}

type DeletePlanBlockOutput struct {
	DeletedBlockID int64 `json:"deleted_block_id" jsonschema:"ID of the deleted block"`
}

func DeletePlanBlock(ctx context.Context, _ *mcp.CallToolRequest, input DeletePlanBlockInput) (*mcp.CallToolResult, DeletePlanBlockOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, DeletePlanBlockOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, DeletePlanBlockOutput{}, fmt.Errorf("user_id not available in context")
	}

	if _, _, err := pendingBlock(ctx, db, userID, input.BlockID, now()); err != nil {
		return nil, DeletePlanBlockOutput{}, err
	}
	if err := db.DeletePlanBlock(ctx, input.BlockID, userID); err != nil {
		return nil, DeletePlanBlockOutput{}, fmt.Errorf("failed to delete block: %w", err)
	}

	return nil, DeletePlanBlockOutput{DeletedBlockID: input.BlockID}, nil
}
