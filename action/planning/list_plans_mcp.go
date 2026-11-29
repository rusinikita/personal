package planning

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
	"personal/gateways"
)

var ListPlansMCPDefinition = mcp.Tool{
	Name: "list_plans",
	Annotations: &mcp.ToolAnnotations{
		ReadOnlyHint:   true,
		IdempotentHint: true,
		Title:          "List plans",
	},
	Description: `List the user's plans without blocks, newest ends_at first, with done / total block counts per priority.

Use this tool for a review of past periods; read one plan's blocks with get_plan(plan_id).

Parameters (all optional):
- ends_from / ends_to: ISO8601 window on ends_at (from inclusive, to exclusive)`,
}

type ListPlansInput struct {
	EndsFrom string `json:"ends_from,omitempty" jsonschema:"ISO8601, ends_at >= ends_from"`
	EndsTo   string `json:"ends_to,omitempty" jsonschema:"ISO8601, ends_at < ends_to"`
}

// PriorityCount is how many blocks of one priority a plan has and how many
// of them are done.
type PriorityCount struct {
	Priority string `json:"priority" jsonschema:"vital, important or optional"`
	Done     int    `json:"done" jsonschema:"Done blocks of this priority"`
	Total    int    `json:"total" jsonschema:"All blocks of this priority"`
}

// PlanSummary is a plan without its blocks.
type PlanSummary struct {
	ID        int64           `json:"id" jsonschema:"Plan ID"`
	Focus     string          `json:"focus" jsonschema:"What must happen for the period to count as a success"`
	CreatedAt string          `json:"created_at" jsonschema:"Start of the period (ISO8601)"`
	EndsAt    string          `json:"ends_at" jsonschema:"End of the period (ISO8601)"`
	Expired   bool            `json:"expired" jsonschema:"true when ends_at has passed"`
	Blocks    []PriorityCount `json:"blocks" jsonschema:"Done / total blocks per priority: vital, important, optional"`
}

type ListPlansOutput struct {
	Plans []PlanSummary `json:"plans" jsonschema:"Plans, newest ends_at first"`
}

func ListPlans(ctx context.Context, _ *mcp.CallToolRequest, input ListPlansInput) (*mcp.CallToolResult, ListPlansOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, ListPlansOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, ListPlansOutput{}, fmt.Errorf("user_id not available in context")
	}

	filter := domain.PlanFilter{UserID: userID}
	if input.EndsFrom != "" {
		from, err := time.Parse(time.RFC3339, input.EndsFrom)
		if err != nil {
			return nil, ListPlansOutput{}, fmt.Errorf("invalid ends_from format, expected RFC3339: %w", err)
		}
		from = from.UTC()
		filter.EndsFrom = &from
	}
	if input.EndsTo != "" {
		to, err := time.Parse(time.RFC3339, input.EndsTo)
		if err != nil {
			return nil, ListPlansOutput{}, fmt.Errorf("invalid ends_to format, expected RFC3339: %w", err)
		}
		to = to.UTC()
		filter.EndsTo = &to
	}

	plans, err := db.ListPlans(ctx, filter)
	if err != nil {
		return nil, ListPlansOutput{}, fmt.Errorf("failed to list plans: %w", err)
	}

	planIDs := make([]int64, len(plans))
	for i, p := range plans {
		planIDs[i] = p.ID
	}
	blocks, err := db.ListPlanBlocks(ctx, planIDs, userID)
	if err != nil {
		return nil, ListPlansOutput{}, fmt.Errorf("failed to load plan blocks: %w", err)
	}
	counts := map[int64]map[domain.PlanBlockPriority]*PriorityCount{}
	for _, b := range blocks {
		if counts[b.PlanID] == nil {
			counts[b.PlanID] = map[domain.PlanBlockPriority]*PriorityCount{}
		}
		c := counts[b.PlanID][b.Priority]
		if c == nil {
			c = &PriorityCount{Priority: string(b.Priority)}
			counts[b.PlanID][b.Priority] = c
		}
		c.Total++
		if b.Done() {
			c.Done++
		}
	}

	at := now()
	output := ListPlansOutput{Plans: make([]PlanSummary, len(plans))}
	for i, p := range plans {
		summary := PlanSummary{
			ID:        p.ID,
			Focus:     p.Focus,
			CreatedAt: p.CreatedAt.Format(time.RFC3339),
			EndsAt:    p.EndsAt.Format(time.RFC3339),
			Expired:   expired(&p, at),
			Blocks:    make([]PriorityCount, 0, len(domain.PlanBlockPriorities)),
		}
		for _, priority := range domain.PlanBlockPriorities {
			c := PriorityCount{Priority: string(priority)}
			if found := counts[p.ID][priority]; found != nil {
				c = *found
			}
			summary.Blocks = append(summary.Blocks, c)
		}
		output.Plans[i] = summary
	}
	return nil, output, nil
}
