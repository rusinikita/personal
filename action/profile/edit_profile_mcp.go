package profile

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/gateways"
)

var EditProfileMCPDefinition = mcp.Tool{
	Name: "edit_profile",
	Annotations: &mcp.ToolAnnotations{
		Title: "Change the user's settings",
	},
	Description: `Change one or more of the user's settings. Only the given keys change; a value equal to the default resets the key.

Inputs:
- settings: required, key → value, at least one key. Keys and ranges are listed by get_profile:
  - manifest_doc_id: id of one of the user's documents (from list_docs), 0 clears it
  - max_active_activities, max_active_activities_per_progress_type, max_achievements: integer 1–50
  - limit_exempt_activity_ids: array of ids of the user's active activities left out of the WIP limits (service activities); replaces the whole list, [] clears it
  - diary_activity_id: id of one of the user's activities the plan page's diary form logs to, 0 clears it

An unknown key, a value of the wrong shape or out of range, a document or activity (diary_activity_id) that is not the user's own, or an activity that is not the user's own active activity fails, and nothing is changed.`}

type EditProfileInput struct {
	Settings map[string]any `json:"settings" jsonschema:"Settings to change: key → integer, or array of activity ids for limit_exempt_activity_ids"`
}

type EditProfileOutput struct {
	Profile ProfileResult `json:"profile" jsonschema:"The updated profile"`
}

func EditProfile(ctx context.Context, _ *mcp.CallToolRequest, input EditProfileInput) (*mcp.CallToolResult, EditProfileOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, EditProfileOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, EditProfileOutput{}, fmt.Errorf("user_id not available in context")
	}

	edits, err := editsFromJSON(input.Settings)
	if err != nil {
		return nil, EditProfileOutput{}, err
	}

	profile, err := editProfile(ctx, db, userID, edits)
	if err != nil {
		return nil, EditProfileOutput{}, err
	}

	return nil, EditProfileOutput{Profile: *profile}, nil
}
