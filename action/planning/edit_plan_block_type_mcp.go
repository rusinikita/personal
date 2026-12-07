package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
	"personal/gateways"
)

var EditPlanBlockTypeMCPDefinition = mcp.Tool{
	Name: "edit_plan_block_type",
	Annotations: &mcp.ToolAnnotations{
		Title: "Edit a plan block type",
	},
	Description: `Partial update of a plan block type: only the given fields change. A call with no fields fails.

Inputs:
- type_id: required
- name: (optional) new unique name
- schedule: (optional) replaces the whole schedule, same fields and rules as in create_plan_block_type; a schedule without max_per_day clears the limit

The new values apply to the layout of blocks right away.`,
}

type EditPlanBlockTypeInput struct {
	TypeID   int64                     `json:"type_id" jsonschema:"Block type ID"`
	Name     *string                   `json:"name,omitempty" jsonschema:"New unique name"`
	Schedule *domain.PlanBlockSchedule `json:"schedule,omitempty" jsonschema:"New schedule, replaces the whole schedule"`
}

type EditPlanBlockTypeOutput struct {
	Type BlockTypeResult `json:"type" jsonschema:"The updated block type"`
}

func EditPlanBlockType(ctx context.Context, _ *mcp.CallToolRequest, input EditPlanBlockTypeInput) (*mcp.CallToolResult, EditPlanBlockTypeOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, EditPlanBlockTypeOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, EditPlanBlockTypeOutput{}, fmt.Errorf("user_id not available in context")
	}

	blockType, err := updateBlockType(ctx, db, userID, input.TypeID, input.Name, input.Schedule)
	if err != nil {
		return nil, EditPlanBlockTypeOutput{}, err
	}
	pending, err := pendingCounts(ctx, db, userID)
	if err != nil {
		return nil, EditPlanBlockTypeOutput{}, err
	}
	return nil, EditPlanBlockTypeOutput{Type: blockTypeToResult(*blockType, pending[blockType.ID])}, nil
}
