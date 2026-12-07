package planning

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var EditPlanBlockMCPDefinition = mcp.Tool{
	Name: "edit_plan_block",
	Annotations: &mcp.ToolAnnotations{
		Title: "Edit a pending block of the open plan",
	},
	Description: `Partial update of a pending block of the open plan: only the given fields change. A call with no fields fails.

Inputs:
- block_id: required
- title: (optional) new title, in the user's words
- priority: (optional) vital, important or optional
- step_id: (optional) an active step of the block's activity; 0 clears it
- idea_id: (optional) an idea in status spike; 0 clears it
- type_id: (optional) another block type (list_plan_block_types); can't be cleared

The activity can't change: delete the block and add a new one. A done block or a block of an ended plan fails.`,
}

type EditPlanBlockInput struct {
	BlockID  int64   `json:"block_id" jsonschema:"Block ID"`
	Title    *string `json:"title,omitempty" jsonschema:"New title"`
	Priority *string `json:"priority,omitempty" jsonschema:"vital, important or optional"`
	StepID   *int64  `json:"step_id,omitempty" jsonschema:"Active step of the block's activity; 0 clears it"`
	IdeaID   *int64  `json:"idea_id,omitempty" jsonschema:"Idea in status spike; 0 clears it"`
	TypeID   *int64  `json:"type_id,omitempty" jsonschema:"Another block type; can't be cleared"`
}

type EditPlanBlockOutput struct {
	Block BlockResult `json:"block" jsonschema:"The updated block"`
}

func EditPlanBlock(ctx context.Context, _ *mcp.CallToolRequest, input EditPlanBlockInput) (*mcp.CallToolResult, EditPlanBlockOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, EditPlanBlockOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, EditPlanBlockOutput{}, fmt.Errorf("user_id not available in context")
	}

	if input.Title == nil && input.Priority == nil && input.StepID == nil && input.IdeaID == nil && input.TypeID == nil {
		return nil, EditPlanBlockOutput{}, fmt.Errorf("at least one of title, priority, step_id, idea_id or type_id is required")
	}

	plan, block, err := pendingBlock(ctx, db, userID, input.BlockID, now())
	if err != nil {
		return nil, EditPlanBlockOutput{}, err
	}

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return nil, EditPlanBlockOutput{}, fmt.Errorf("title cannot be empty")
		}
		block.Title = title
	}
	if input.Priority != nil {
		priority, err := parsePriority(*input.Priority)
		if err != nil {
			return nil, EditPlanBlockOutput{}, err
		}
		block.Priority = priority
	}
	if input.StepID != nil {
		if *input.StepID == 0 {
			block.StepID = nil
		} else {
			if err := checkStep(ctx, db, userID, block.ActivityID, *input.StepID); err != nil {
				return nil, EditPlanBlockOutput{}, err
			}
			block.StepID = input.StepID
		}
	}
	if input.IdeaID != nil {
		if *input.IdeaID == 0 {
			block.IdeaID = nil
		} else {
			if err := checkSpikeIdea(ctx, db, userID, *input.IdeaID); err != nil {
				return nil, EditPlanBlockOutput{}, err
			}
			block.IdeaID = input.IdeaID
		}
	}

	if input.TypeID != nil {
		if _, err := getBlockType(ctx, db, userID, *input.TypeID); err != nil {
			return nil, EditPlanBlockOutput{}, err
		}
		block.TypeID = input.TypeID
	}

	if err := db.UpdatePlanBlock(ctx, block); err != nil {
		return nil, EditPlanBlockOutput{}, fmt.Errorf("failed to update block: %w", err)
	}

	if _, err := withBlocks(ctx, db, userID, plan); err != nil {
		return nil, EditPlanBlockOutput{}, err
	}
	return nil, EditPlanBlockOutput{Block: blockToResult(plan.Blocks[blockIndex(plan, input.BlockID)])}, nil
}
