package workout

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"personal/domain"
	"personal/gateways"
	"personal/util"
)

var EditExerciseMCPDefinition = mcp.Tool{
	Name: "edit_exercise",
	Annotations: &mcp.ToolAnnotations{
		DestructiveHint: util.Ptr(true),
		IdempotentHint:  true,
		Title:           "Edit exercise",
	},
	Description: `Edit the name, equipment type, description, and/or archived flag of an existing exercise.

At least one of name, equipment_type, description, or archived must be provided.

Archiving hides a long-unused exercise from list_exercises and the web exercise selector; its sets, history and personal records stay. search_exercises still finds archived exercises (with archived: true) — un-archive one instead of creating a duplicate. Duplicates are cleaned up with merge_exercises, there is no delete.

Equipment types: machine, barbell, dumbbells, bodyweight

Parameters:
- exercise_id: ID of the exercise to edit
- name: New name (optional)
- equipment_type: New equipment type (optional)
- description: New description of form/setup notes (optional); pass an empty string to clear it
- archived: true to archive, false to un-archive (optional)

Returns the updated exercise object.`,
}

type EditExerciseInput struct {
	ExerciseID    int64   `json:"exercise_id" jsonschema:"Exercise ID"`
	Name          string  `json:"name,omitempty" jsonschema:"New exercise name (optional)"`
	EquipmentType string  `json:"equipment_type,omitempty" jsonschema:"New equipment type (optional): machine|barbell|dumbbells|bodyweight"`
	Description   *string `json:"description,omitempty" jsonschema:"New description of form/setup notes (optional); empty string clears it"`
	Archived      *bool   `json:"archived,omitempty" jsonschema:"true archives the exercise, false un-archives it (optional)"`
}

type EditExerciseOutput struct {
	ID            int64   `json:"id"`
	UserID        int64   `json:"user_id"`
	Name          string  `json:"name"`
	EquipmentType string  `json:"equipment_type"`
	Description   string  `json:"description,omitempty"`
	Archived      bool    `json:"archived"`
	CreatedAt     string  `json:"created_at"`
	LastUsedAt    *string `json:"last_used_at"`
}

func EditExercise(ctx context.Context, _ *mcp.CallToolRequest, input EditExerciseInput) (*mcp.CallToolResult, EditExerciseOutput, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, EditExerciseOutput{}, fmt.Errorf("database not available in context")
	}

	userID := gateways.UserIDFromContext(ctx)
	if userID == 0 {
		return nil, EditExerciseOutput{}, fmt.Errorf("user_id not available in context")
	}

	if strings.TrimSpace(input.Name) == "" && strings.TrimSpace(input.EquipmentType) == "" && input.Description == nil && input.Archived == nil {
		return nil, EditExerciseOutput{}, fmt.Errorf("at least one of name, equipment_type, description, or archived must be provided")
	}

	if input.EquipmentType != "" && !domain.EquipmentType(input.EquipmentType).IsValid() {
		return nil, EditExerciseOutput{}, fmt.Errorf("equipment_type must be one of: machine, barbell, dumbbells, bodyweight (got: %s)", input.EquipmentType)
	}

	ex, err := db.GetExercise(ctx, input.ExerciseID, userID)
	if err != nil {
		return nil, EditExerciseOutput{}, fmt.Errorf("failed to get exercise: %w", err)
	}
	if ex == nil {
		return nil, EditExerciseOutput{}, fmt.Errorf("exercise not found: id=%d", input.ExerciseID)
	}

	if strings.TrimSpace(input.Name) != "" {
		ex.Name = strings.TrimSpace(input.Name)
	}
	if input.EquipmentType != "" {
		ex.EquipmentType = domain.EquipmentType(input.EquipmentType)
	}
	if input.Description != nil {
		ex.Description = strings.TrimSpace(*input.Description)
	}
	if input.Archived != nil {
		ex.Archived = *input.Archived
	}

	if err := db.UpdateExercise(ctx, ex); err != nil {
		return nil, EditExerciseOutput{}, fmt.Errorf("failed to update exercise: %w", err)
	}

	updated, err := db.GetExercise(ctx, ex.ID, userID)
	if err != nil {
		return nil, EditExerciseOutput{}, fmt.Errorf("failed to fetch updated exercise: %w", err)
	}

	output := EditExerciseOutput{
		ID:            updated.ID,
		UserID:        updated.UserID,
		Name:          updated.Name,
		EquipmentType: string(updated.EquipmentType),
		Description:   updated.Description,
		Archived:      updated.Archived,
		CreatedAt:     updated.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if updated.LastUsedAt != nil {
		s := updated.LastUsedAt.Format("2006-01-02T15:04:05Z07:00")
		output.LastUsedAt = &s
	}

	return nil, output, nil
}
