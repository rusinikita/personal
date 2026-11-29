package profile

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var GetProfileMCPDefinition = mcp.Tool{
	Name: "get_profile",
	Annotations: &mcp.ToolAnnotations{
		ReadOnlyHint: true,
		Title:        "Get the user's profile and settings",
	},
	Description: `Read the user's profile: login name and every known setting with its effective value and default.

Settings:
- manifest_doc_id: the document that holds the user's manifest (0 = none); doc_title shows its title. Read the manifest itself with get_doc
- max_active_activities, max_active_activities_per_progress_type, max_achievements: the user's WIP limits, enforced by create_activity, edit_activity, create_achievement and update_achievement
- limit_exempt_activity_ids: activities (with names) left out of both activity limits
- diary_activity_id: the activity the plan page's diary form logs to (0 = no diary form); activity_name shows its name

Change settings with edit_profile.`,
}

type GetProfileInput struct{}

type GetProfileOutput struct {
	Profile ProfileResult `json:"profile" jsonschema:"The user's profile"`
}

func GetProfile(ctx context.Context, _ *mcp.CallToolRequest, _ GetProfileInput) (*mcp.CallToolResult, GetProfileOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, GetProfileOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, GetProfileOutput{}, fmt.Errorf("user_id not available in context")
	}

	profile, err := getProfile(ctx, db, userID)
	if err != nil {
		return nil, GetProfileOutput{}, err
	}

	return nil, GetProfileOutput{Profile: *profile}, nil
}
