package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
	"personal/util"
)

var DeletePlanBlockTypeMCPDefinition = mcp.Tool{
	Name: "delete_plan_block_type",
	Annotations: &mcp.ToolAnnotations{
		DestructiveHint: util.Ptr(true),
		Title:           "Delete a plan block type",
	},
	Description: `Delete a plan block type.

Fails while pending blocks of the open plan have it: move them to another type with edit_plan_block or delete them first. Blocks of ended plans become «default».`,
}

type DeletePlanBlockTypeInput struct {
	TypeID int64 `json:"type_id" jsonschema:"Block type ID"`
}

type DeletePlanBlockTypeOutput struct {
	DeletedTypeID int64 `json:"deleted_type_id" jsonschema:"ID of the deleted block type"`
}

func DeletePlanBlockType(ctx context.Context, _ *mcp.CallToolRequest, input DeletePlanBlockTypeInput) (*mcp.CallToolResult, DeletePlanBlockTypeOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, DeletePlanBlockTypeOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, DeletePlanBlockTypeOutput{}, fmt.Errorf("user_id not available in context")
	}

	if err := deleteBlockType(ctx, db, userID, input.TypeID); err != nil {
		return nil, DeletePlanBlockTypeOutput{}, err
	}
	return nil, DeletePlanBlockTypeOutput{DeletedTypeID: input.TypeID}, nil
}
