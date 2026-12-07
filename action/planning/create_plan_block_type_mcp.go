package planning

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
	"personal/gateways"
)

var CreatePlanBlockTypeMCPDefinition = mcp.Tool{
	Name: "create_plan_block_type",
	Annotations: &mcp.ToolAnnotations{
		Title: "Create a plan block type",
	},
	Description: `Create a plan block type: when blocks of the type are laid out in time.

Inputs:
- name: required, unique, e.g. quick, work, personal
- schedule: required
  - duration_minutes: length of one block, 5-480
  - weekdays: days of the window, at least one, 1 = Monday .. 7 = Sunday (e.g. [2, 5, 6, 7] for Tue, Fri–Sun)
  - window_start, window_end: one time of day, HH:MM, Asia/Nicosia; the end is after the start (no crossing midnight) and the window fits at least one block
  - max_per_day: (optional) at most this many blocks a day; absent = fill the window

Two different times of day are two types.`,
}

type CreatePlanBlockTypeInput struct {
	Name     string                   `json:"name" jsonschema:"Unique name of the type"`
	Schedule domain.PlanBlockSchedule `json:"schedule" jsonschema:"Duration, weekly window and optional daily limit"`
}

type CreatePlanBlockTypeOutput struct {
	Type BlockTypeResult `json:"type" jsonschema:"The created block type"`
}

func CreatePlanBlockType(ctx context.Context, _ *mcp.CallToolRequest, input CreatePlanBlockTypeInput) (*mcp.CallToolResult, CreatePlanBlockTypeOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, CreatePlanBlockTypeOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, CreatePlanBlockTypeOutput{}, fmt.Errorf("user_id not available in context")
	}

	blockType, err := createBlockType(ctx, db, userID, input.Name, input.Schedule)
	if err != nil {
		return nil, CreatePlanBlockTypeOutput{}, err
	}
	return nil, CreatePlanBlockTypeOutput{Type: blockTypeToResult(*blockType, 0)}, nil
}
