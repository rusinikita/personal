package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var ListPlanBlockTypesMCPDefinition = mcp.Tool{
	Name: "list_plan_block_types",
	Annotations: &mcp.ToolAnnotations{
		ReadOnlyHint:   true,
		IdempotentHint: true,
		Title:          "List plan block types",
	},
	Description: `List the user's plan block types, earliest window first, each with its schedule and the number of pending blocks of the open plan it has.

A block type says when its blocks are laid out: duration_minutes, weekdays (1 = Monday .. 7 = Sunday), one window window_start–window_end (HH:MM, Asia/Nicosia) and an optional max_per_day. A block without a type_id is of the built-in «default» type: 60 min, any time of any day, at most 2 a day; it isn't listed here and no type can be named «default».`,
}

type ListPlanBlockTypesInput struct{}

type ListPlanBlockTypesOutput struct {
	Types []BlockTypeResult `json:"types" jsonschema:"Block types, earliest window first"`
}

func ListPlanBlockTypes(ctx context.Context, _ *mcp.CallToolRequest, _ ListPlanBlockTypesInput) (*mcp.CallToolResult, ListPlanBlockTypesOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, ListPlanBlockTypesOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, ListPlanBlockTypesOutput{}, fmt.Errorf("user_id not available in context")
	}

	types, err := listBlockTypes(ctx, db, userID)
	if err != nil {
		return nil, ListPlanBlockTypesOutput{}, err
	}
	if types == nil {
		types = []BlockTypeResult{}
	}
	return nil, ListPlanBlockTypesOutput{Types: types}, nil
}
