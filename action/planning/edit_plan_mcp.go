package planning

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var EditPlanMCPDefinition = mcp.Tool{
	Name: "edit_plan",
	Annotations: &mcp.ToolAnnotations{
		Title: "Edit the open plan",
	},
	Description: `Partial update of the open plan: only the given fields change. A call with no fields fails.

Inputs (all optional):
- focus: new focus, in the user's words
- ends_at: new end of the period (ISO8601), stays in the future
- block_order: ids of all pending blocks of the plan in the new queue order; done blocks keep their places

An ended plan can't be edited.`,
}

type EditPlanInput struct {
	Focus      *string `json:"focus,omitempty" jsonschema:"New focus"`
	EndsAt     *string `json:"ends_at,omitempty" jsonschema:"New end of the period (ISO8601), in the future"`
	BlockOrder []int64 `json:"block_order,omitempty" jsonschema:"Ids of all pending blocks in the new queue order"`
}

type EditPlanOutput struct {
	Plan PlanResult `json:"plan" jsonschema:"The updated plan with its blocks"`
}

func EditPlan(ctx context.Context, _ *mcp.CallToolRequest, input EditPlanInput) (*mcp.CallToolResult, EditPlanOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, EditPlanOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, EditPlanOutput{}, fmt.Errorf("user_id not available in context")
	}

	if input.Focus == nil && input.EndsAt == nil && input.BlockOrder == nil {
		return nil, EditPlanOutput{}, fmt.Errorf("at least one of focus, ends_at or block_order is required")
	}

	at := now()
	plan, err := requireOpenPlan(ctx, db, userID, at)
	if err != nil {
		return nil, EditPlanOutput{}, err
	}

	if input.Focus != nil {
		focus := strings.TrimSpace(*input.Focus)
		if focus == "" {
			return nil, EditPlanOutput{}, fmt.Errorf("focus cannot be empty")
		}
		plan.Focus = focus
	}
	if input.EndsAt != nil {
		endsAt, err := parseFutureEndsAt(*input.EndsAt, at)
		if err != nil {
			return nil, EditPlanOutput{}, err
		}
		plan.EndsAt = endsAt
	}

	// The pending blocks' places in the queue, filled in the new order;
	// done blocks keep theirs.
	var slots []int
	pending := map[int64]int{}
	for i, b := range plan.Blocks {
		if !b.Done() {
			slots = append(slots, b.Position)
			pending[b.ID] = i
		}
	}
	if input.BlockOrder != nil {
		if len(input.BlockOrder) != len(pending) {
			return nil, EditPlanOutput{}, fmt.Errorf("block_order must list all %d pending blocks of the plan exactly once", len(pending))
		}
		seen := map[int64]bool{}
		for _, id := range input.BlockOrder {
			if _, ok := pending[id]; !ok {
				return nil, EditPlanOutput{}, fmt.Errorf("block %d is not a pending block of the open plan", id)
			}
			if seen[id] {
				return nil, EditPlanOutput{}, fmt.Errorf("block %d is listed twice in block_order", id)
			}
			seen[id] = true
		}
	}

	if input.Focus != nil || input.EndsAt != nil {
		if err := db.UpdatePlan(ctx, plan); err != nil {
			return nil, EditPlanOutput{}, fmt.Errorf("failed to update plan: %w", err)
		}
	}
	for i, id := range input.BlockOrder {
		block := &plan.Blocks[pending[id]]
		if block.Position == slots[i] {
			continue
		}
		block.Position = slots[i]
		if err := db.UpdatePlanBlock(ctx, block); err != nil {
			return nil, EditPlanOutput{}, fmt.Errorf("failed to reorder blocks: %w", err)
		}
	}

	if _, err := withBlocks(ctx, db, userID, plan); err != nil {
		return nil, EditPlanOutput{}, err
	}
	return nil, EditPlanOutput{Plan: planToResult(plan, at)}, nil
}
