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
- settings: required, key → integer value, at least one key. Keys and ranges are listed by get_profile:
  - manifest_doc_id: id of one of the user's documents (from list_docs), 0 clears it
  - max_active_activities, max_active_activities_per_progress_type, max_achievements: 1–50

An unknown key, a value out of range or a document that is not the user's own fails, and nothing is changed.`,
}

type EditProfileInput struct {
	Settings map[string]int64 `json:"settings" jsonschema:"Settings to change: key → integer value"`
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

	profile, err := editProfile(ctx, db, userID, input.Settings)
	if err != nil {
		return nil, EditProfileOutput{}, err
	}

	return nil, EditProfileOutput{Profile: *profile}, nil
}
