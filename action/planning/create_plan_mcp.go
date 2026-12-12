package planning

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
	"personal/gateways"
)

var CreatePlanMCPDefinition = mcp.Tool{
	Name: "create_plan",
	Annotations: &mcp.ToolAnnotations{
		Title: "Create the plan of a period",
	},
	Description: `Create the plan of the next period at the planning ritual: a focus and an ordered queue of work blocks. Blocks are not placed in time by hand: each block has a type, and pending blocks are laid out in their type's weekly window from now on, on every read (see get_plan).

A user has at most one open plan (ends_at in the future). An open plan is ended now (ends_at = now) in the same transaction.

Inputs:
- focus: required, the answer to «Что должно случиться, чтобы период считался успешным?» in the user's words
- ends_at: required, ISO8601, in the future
- blocks: required, non-empty, queued in the given order. Each block:
  - activity_id: an active or paused activity; 70 «Еженедельное планирование» for the planning block and for a spike on a new idea
  - title: what the block is, in the user's words; becomes the note of the point when the block is done
  - priority: vital (the week stands on it), important (should happen) or optional (can be sacrificed); also decides who gets a slot where windows of two types overlap
  - type_id: (optional) a block type from list_plan_block_types (create one with create_plan_block_type); omitted = the built-in «default» type: 60 min, any time of any day, at most 2 a day; within a type, blocks go in queue order
  - step_id: (optional) an active step of that activity
  - idea_id: (optional) spike: an idea in status spike; for an idea about an existing activity use that activity, for a new idea (go / no-go) use 70
  - not_before / not_after: (optional) ISO8601 time bounds that narrow the type's window: the slot starts no earlier than not_before and ends no later than not_after (in the future). A meeting at a fixed hour is a block bounded to exactly that hour; at least one slot of the type must fit inside the bounds. Bounded blocks are laid out first, whatever their priority, and can't be raised
Repeating work is repeated blocks, not a counter. Every plan has a vital block of 70 for the ritual that plans the next period, with not_before set to the start of the last day(s) the ritual can happen on, so it isn't laid out in the first ritual window right after the plan is made.

Every block is validated before anything is written: one bad block fails the whole plan and the open plan stays open.`,
}

type CreatePlanInput struct {
	Focus  string       `json:"focus" jsonschema:"What must happen for the period to count as a success, in the user's words"`
	EndsAt string       `json:"ends_at" jsonschema:"End of the period (ISO8601), in the future"`
	Blocks []BlockInput `json:"blocks" jsonschema:"Blocks in queue order, at least one"`
}

type CreatePlanOutput struct {
	Plan PlanResult `json:"plan" jsonschema:"Created plan with its blocks"`
}

func CreatePlan(ctx context.Context, _ *mcp.CallToolRequest, input CreatePlanInput) (*mcp.CallToolResult, CreatePlanOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, CreatePlanOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, CreatePlanOutput{}, fmt.Errorf("user_id not available in context")
	}

	at := now()
	focus := strings.TrimSpace(input.Focus)
	if focus == "" {
		return nil, CreatePlanOutput{}, fmt.Errorf("focus is required")
	}
	endsAt, err := parseFutureEndsAt(input.EndsAt, at)
	if err != nil {
		return nil, CreatePlanOutput{}, err
	}
	blocks, err := validateBlocks(ctx, db, userID, input.Blocks)
	if err != nil {
		return nil, CreatePlanOutput{}, err
	}

	plan := &domain.Plan{UserID: userID, Focus: focus, EndsAt: endsAt, Blocks: blocks}
	if _, err := db.CreatePlan(ctx, plan, at); err != nil {
		return nil, CreatePlanOutput{}, fmt.Errorf("failed to create plan: %w", err)
	}

	if _, err := withBlocks(ctx, db, userID, plan); err != nil {
		return nil, CreatePlanOutput{}, err
	}
	return nil, CreatePlanOutput{Plan: planToResult(plan, at)}, nil
}

// parseFutureEndsAt parses an ISO8601 ends_at that must be after at.
func parseFutureEndsAt(raw string, at time.Time) (time.Time, error) {
	if raw == "" {
		return time.Time{}, fmt.Errorf("ends_at is required")
	}
	endsAt, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid ends_at format, expected RFC3339: %w", err)
	}
	endsAt = endsAt.UTC()
	if !endsAt.After(at) {
		return time.Time{}, fmt.Errorf("ends_at must be in the future")
	}
	return endsAt, nil
}
