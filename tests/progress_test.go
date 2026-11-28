package tests

import (
	"context"
	"fmt"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/profile"
	"personal/action/progress"
	"personal/domain"
	"personal/gateways"
)

func (s *IntegrationTestSuite) TestGetActivityList_Empty() {
	ctx := s.Context()

	// Call get_activity_list with no activities
	_, output, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), output.Activities)
}

// TestGetActivityList_IncludesLifePartIDs covers the life_part_ids field
// added to get_activity_list's per-activity output — previously
// create_activity/edit_activity could write life_part_ids but nothing let
// the AI read them back.
func (s *IntegrationTestSuite) TestGetActivityList_IncludesLifePartIDs() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()
	now := time.Now()

	careerID := s.createLifePart(ctx, "Career", "Work and professional growth")

	categorized, err := db.CreateActivity(ctx, &domain.Activity{
		UserID:        userID,
		Name:          "Ship personal tracker",
		LifePartIDs:   []int64{careerID},
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -5),
	})
	require.NoError(s.T(), err)
	uncategorized, err := db.CreateActivity(ctx, &domain.Activity{
		UserID:        userID,
		Name:          "Uncategorized",
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -5),
	})
	require.NoError(s.T(), err)

	_, output, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)
	require.Len(s.T(), output.Activities, 2)

	byID := map[int64]progress.ActivityItem{}
	for _, a := range output.Activities {
		byID[a.ID] = a
	}
	assert.Equal(s.T(), []int64{careerID}, byID[categorized].LifePartIDs)
	assert.Empty(s.T(), byID[uncategorized].LifePartIDs)
}

// --- list_life_parts -----------------------------------------------------

func (s *IntegrationTestSuite) TestListLifeParts_Empty() {
	ctx := s.Context()

	_, output, err := progress.ListLifeParts(ctx, nil, progress.ListLifePartsInput{})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), output.LifeParts)
}

func (s *IntegrationTestSuite) TestListLifeParts_ReturnsSeededRowsSortedByName() {
	ctx := s.Context()

	s.createLifePart(ctx, "Health", "Fitness and wellbeing")
	careerID := s.createLifePart(ctx, "Career", "Work and professional growth")

	_, output, err := progress.ListLifeParts(ctx, nil, progress.ListLifePartsInput{})
	require.NoError(s.T(), err)
	require.Len(s.T(), output.LifeParts, 2)

	assert.Equal(s.T(), careerID, output.LifeParts[0].ID)
	assert.Equal(s.T(), "Career", output.LifeParts[0].Name)
	assert.Equal(s.T(), "Work and professional growth", output.LifeParts[0].Description)
	assert.Equal(s.T(), "Health", output.LifeParts[1].Name)
}

func (s *IntegrationTestSuite) TestGetActivityList_WithActivities() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()
	now := time.Now()

	// Create 3 activities with different frequencies and progress points
	activity1 := &domain.Activity{
		UserID:        userID,
		Name:          "Daily Mood",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -5),
	}
	id1, err := db.CreateActivity(ctx, activity1)
	require.NoError(s.T(), err)

	// Add progress point 2 days ago -> distance = -1 (overdue)
	point1 := &domain.ActivityPoint{
		ActivityID: id1,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -2),
	}
	_, err = db.CreateProgress(ctx, point1)
	require.NoError(s.T(), err)

	activity2 := &domain.Activity{
		UserID:        userID,
		Name:          "Weekly Review",
		ProgressType:  domain.ProgressTypeHabitProgress,
		FrequencyDays: 7,
		StartedAt:     now.AddDate(0, 0, -10),
	}
	id2, err := db.CreateActivity(ctx, activity2)
	require.NoError(s.T(), err)

	// Add progress point 3 days ago -> distance = +4 (due in 4 days)
	point2 := &domain.ActivityPoint{
		ActivityID: id2,
		UserID:     userID,
		Value:      2,
		ProgressAt: now.AddDate(0, 0, -3),
	}
	_, err = db.CreateProgress(ctx, point2)
	require.NoError(s.T(), err)

	activity3 := &domain.Activity{
		UserID:        userID,
		Name:          "Project Alpha",
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -3),
	}
	id3, err := db.CreateActivity(ctx, activity3)
	require.NoError(s.T(), err)

	// Add progress point 1 day ago -> distance = 0 (due today)
	point3 := &domain.ActivityPoint{
		ActivityID: id3,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -1),
	}
	_, err = db.CreateProgress(ctx, point3)
	require.NoError(s.T(), err)

	// Call get_activity_list
	_, output, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)
	require.Len(s.T(), output.Activities, 3)

	// Verify order: sorted by days until check-in (distance)
	// Daily Mood: -2 days + 1 = -1 (overdue by 1 day) - should be 1st
	// Project Alpha: -1 day + 1 = 0 (due today) - should be 2nd
	// Weekly Review: -3 days + 7 = +4 (due in 4 days) - should be 3rd
	assert.Equal(s.T(), id1, output.Activities[0].ID)
	assert.Equal(s.T(), "Daily Mood", output.Activities[0].Name)
	assert.Equal(s.T(), 1, output.Activities[0].FrequencyDays)

	assert.Equal(s.T(), id3, output.Activities[1].ID)
	assert.Equal(s.T(), "Project Alpha", output.Activities[1].Name)
	assert.Equal(s.T(), 1, output.Activities[1].FrequencyDays)

	assert.Equal(s.T(), id2, output.Activities[2].ID)
	assert.Equal(s.T(), "Weekly Review", output.Activities[2].Name)
	assert.Equal(s.T(), 7, output.Activities[2].FrequencyDays)
}

func (s *IntegrationTestSuite) TestGetActivityList_OnlyActive() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	// Create active activity (started 1 day ago to avoid timezone/precision issues)
	activeActivity := &domain.Activity{
		UserID:        userID,
		Name:          "Active Goal",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now().AddDate(0, 0, -1),
	}
	activeID, err := db.CreateActivity(ctx, activeActivity)
	require.NoError(s.T(), err)

	// Create finished activity
	endedAt := time.Now()
	finishedActivity := &domain.Activity{
		UserID:        userID,
		Name:          "Finished Goal",
		ProgressType:  domain.ProgressTypeMood,
		Status:        domain.ActivityStatusFinished,
		FrequencyDays: 1,
		StartedAt:     time.Now().AddDate(0, 0, -30),
		EndedAt:       &endedAt,
	}
	_, err = db.CreateActivity(ctx, finishedActivity)
	require.NoError(s.T(), err)

	// Call get_activity_list (should only return active)
	_, output, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)
	require.Len(s.T(), output.Activities, 1)
	assert.Equal(s.T(), activeID, output.Activities[0].ID)
	assert.Equal(s.T(), "Active Goal", output.Activities[0].Name)
}

func (s *IntegrationTestSuite) TestGetProgressTypeExamples() {
	ctx := s.Context()

	// Call get_progress_type_examples
	_, output, err := progress.GetProgressTypeExamples(ctx, nil, progress.ProgressTypeExamplesInput{})
	require.NoError(s.T(), err)

	// Verify all progress types are present
	require.Len(s.T(), output.Examples, 4)

	// Check mood mappings
	moodMapping := output.Examples[0]
	assert.Equal(s.T(), "mood", moodMapping.ProgressType)
	assert.Len(s.T(), moodMapping.Mappings, 3) // weather, light, colors

	// Check habit_progress mappings
	habitMapping := output.Examples[1]
	assert.Equal(s.T(), "habit_progress", habitMapping.ProgressType)
	assert.Len(s.T(), habitMapping.Mappings, 2) // consistency, garden

	// Check project_progress mappings
	projectMapping := output.Examples[2]
	assert.Equal(s.T(), "project_progress", projectMapping.ProgressType)
	assert.Len(s.T(), projectMapping.Mappings, 2) // momentum, journey

	// Check promise_state mappings
	promiseMapping := output.Examples[3]
	assert.Equal(s.T(), "promise_state", promiseMapping.ProgressType)
	assert.Len(s.T(), promiseMapping.Mappings, 2) // awareness, flame
}

func (s *IntegrationTestSuite) TestCreateProgressPoint_Success() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	// Create activity
	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	// Create progress point
	hoursLeft := 5.5
	input := progress.CreateProgressPointInput{
		ActivityID: activityID,
		Value:      2,
		Note:       "Feeling great today",
		HoursLeft:  &hoursLeft,
	}

	_, output, err := progress.CreateProgressPoint(ctx, nil, input)
	require.NoError(s.T(), err)
	assert.Greater(s.T(), output.Progress.ID, int64(0))
	assert.Equal(s.T(), 2, output.Progress.Value)
	assert.Equal(s.T(), "Feeling great today", output.Progress.Note)
	assert.NotNil(s.T(), output.Progress.HoursLeft)
	assert.Equal(s.T(), 5.5, *output.Progress.HoursLeft)

	// Verify in database
	points, err := db.ListProgress(ctx, domain.ProgressFilter{
		UserID:     userID,
		ActivityID: activityID,
		Limit:      10,
	})
	require.NoError(s.T(), err)
	require.Len(s.T(), points, 1)
	assert.Equal(s.T(), 2, points[0].Value)
	assert.Equal(s.T(), "Feeling great today", points[0].Note)
}

func (s *IntegrationTestSuite) TestCreateProgressPoint_InvalidValue() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	// Create activity
	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	// Try to create progress point with invalid value
	input := progress.CreateProgressPointInput{
		ActivityID: activityID,
		Value:      5, // Invalid: must be -2 to +2
	}

	_, _, err = progress.CreateProgressPoint(ctx, nil, input)
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "value must be between -2 and +2")
}

func (s *IntegrationTestSuite) TestGetActivityStats() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	// Create activity
	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now().AddDate(0, 0, -60), // 60 days ago
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	// Create progress points at different times
	now := time.Now()

	// Point 1: 45 days ago
	point1 := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      -1,
		ProgressAt: now.AddDate(0, 0, -45),
	}
	_, err = db.CreateProgress(ctx, point1)
	require.NoError(s.T(), err)

	// Point 2: 20 days ago
	point2 := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -20),
	}
	_, err = db.CreateProgress(ctx, point2)
	require.NoError(s.T(), err)

	// Point 3: 5 days ago
	point3 := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      2,
		ProgressAt: now.AddDate(0, 0, -5),
	}
	_, err = db.CreateProgress(ctx, point3)
	require.NoError(s.T(), err)

	// Point 4: today
	point4 := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      2,
		ProgressAt: now,
	}
	_, err = db.CreateProgress(ctx, point4)
	require.NoError(s.T(), err)

	// Call get_activity_stats
	input := progress.GetActivityStatsInput{
		ActivityID: activityID,
	}
	_, output, err := progress.GetActivityStats(ctx, nil, input)
	require.NoError(s.T(), err)

	// Verify last 3 points (ordered by progress_at DESC)
	require.Len(s.T(), output.Last3Points, 3)
	assert.Equal(s.T(), 2, output.Last3Points[0].Value) // Most recent
	assert.Equal(s.T(), 2, output.Last3Points[1].Value) // 5 days ago
	assert.Equal(s.T(), 1, output.Last3Points[2].Value) // 20 days ago

	// Verify overall stats (all 4 points)
	assert.Equal(s.T(), 4, output.TrendOverall.Count)
	assert.Equal(s.T(), 1.0, output.TrendOverall.Average) // (-1 + 1 + 2 + 2) / 4 = 1.0

	// Verify last month stats (3 points: 20 days, 5 days, today)
	assert.Equal(s.T(), 3, output.TrendLastMonth.Count)

	// Verify last week stats (2 points: 5 days, today)
	assert.Equal(s.T(), 2, output.TrendLastWeek.Count)
}

func (s *IntegrationTestSuite) TestEditActivity_MarkFinished() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Project",
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	status := "finished"
	endedAt := time.Now().UTC().Format(time.RFC3339)
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID: activityID,
		Status:     &status,
		EndedAt:    &endedAt,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "finished", output.Activity.Status)

	// Verify persisted
	finished, err := db.GetActivity(ctx, activityID, userID)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), domain.ActivityStatusFinished, finished.Status)
	require.NotNil(s.T(), finished.EndedAt)

	// Verify it no longer appears in the active list
	_, listOutput, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), listOutput.Activities)
}

func (s *IntegrationTestSuite) TestEditActivity_MarkPausedWithDeferredUntil() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Habit",
		ProgressType:  domain.ProgressTypeHabitProgress,
		FrequencyDays: 1,
		StartedAt:     time.Now().AddDate(0, 0, -1),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	status := "paused"
	deferredUntil := time.Now().AddDate(0, 0, 14).UTC().Format(time.RFC3339)
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:    activityID,
		Status:        &status,
		DeferredUntil: &deferredUntil,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "paused", output.Activity.Status)
	assert.NotEmpty(s.T(), output.Activity.DeferredUntil)

	updated, err := db.GetActivity(ctx, activityID, userID)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), domain.ActivityStatusPaused, updated.Status)
	require.NotNil(s.T(), updated.DeferredUntil)

	// Paused activities are excluded from the active list...
	_, listOutput, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), listOutput.Activities)
	// ...but returned separately in paused_activities.
	require.Len(s.T(), listOutput.PausedActivities, 1)
	assert.Equal(s.T(), activityID, listOutput.PausedActivities[0].ID)
	assert.NotEmpty(s.T(), listOutput.PausedActivities[0].DeferredUntil)
}

func (s *IntegrationTestSuite) TestEditActivity_InvalidStatus() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	invalidStatus := "cancelled"
	_, _, err = progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID: activityID,
		Status:     &invalidStatus,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "invalid status")
}

func (s *IntegrationTestSuite) TestDeleteActivity_Success() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Project",
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	_, output, err := progress.DeleteActivity(ctx, nil, progress.DeleteActivityInput{ActivityID: activityID})
	require.NoError(s.T(), err)
	assert.True(s.T(), output.Success)

	deleted, err := db.GetActivity(ctx, activityID, userID)
	require.NoError(s.T(), err)
	assert.Nil(s.T(), deleted)
}

func (s *IntegrationTestSuite) TestDeleteActivity_NotFound() {
	ctx := s.Context()

	_, _, err := progress.DeleteActivity(ctx, nil, progress.DeleteActivityInput{ActivityID: 999999})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "activity not found")
}

func (s *IntegrationTestSuite) TestDeleteActivity_BlockedByAchievementReference() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Meditation",
		ProgressType:  domain.ProgressTypeHabitProgress,
		FrequencyDays: 1,
		StartedAt:     time.Now().AddDate(0, 0, -14),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	unit := "check-ins"
	_, err = db.CreateAchievement(ctx, &domain.Achievement{
		UserID:          userID,
		Name:            "Meditate 30 Times",
		AchievementType: domain.AchievementTypeActivityOccurrenceCount,
		ActivityID:      &activityID,
		TargetValue:     30,
		CurrentValue:    0,
		Unit:            &unit,
		StartsAt:        time.Now().AddDate(0, 0, -14),
	})
	require.NoError(s.T(), err)

	_, _, err = progress.DeleteActivity(ctx, nil, progress.DeleteActivityInput{ActivityID: activityID})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "achievement still references it")

	// Verify the activity is still there.
	stillThere, err := db.GetActivity(ctx, activityID, userID)
	require.NoError(s.T(), err)
	require.NotNil(s.T(), stillThere)
}

func (s *IntegrationTestSuite) TestCreateActivity_Success() {
	ctx := s.Context()

	// Use a past started_at to avoid clock skew with Docker Postgres container
	startedAt := time.Now().AddDate(0, 0, -1).UTC().Format(time.RFC3339)
	input := progress.CreateActivityInput{
		Name:          "User Outreach",
		ProgressType:  "project_progress",
		FrequencyDays: 1,
		StartedAt:     startedAt,
	}
	_, output, err := progress.CreateActivity(ctx, nil, input)
	require.NoError(s.T(), err)
	assert.Greater(s.T(), output.Activity.ID, int64(0))
	assert.Equal(s.T(), "User Outreach", output.Activity.Name)
	assert.Equal(s.T(), "project_progress", output.Activity.ProgressType)
	assert.Equal(s.T(), 1, output.Activity.FrequencyDays)
	assert.Empty(s.T(), output.Activity.Description)
	assert.NotEmpty(s.T(), output.Activity.StartedAt)
	assert.NotEmpty(s.T(), output.Activity.CreatedAt)

	// Verify appears in get_activity_list
	_, listOutput, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)
	require.Len(s.T(), listOutput.Activities, 1)
	assert.Equal(s.T(), output.Activity.ID, listOutput.Activities[0].ID)
}

func (s *IntegrationTestSuite) TestCreateActivity_WithAllFields() {
	ctx := s.Context()

	startedAt := time.Now().AddDate(0, 0, -7).UTC().Format(time.RFC3339)
	input := progress.CreateActivityInput{
		Name:          "Daily Meditation",
		ProgressType:  "habit_progress",
		FrequencyDays: 1,
		Description:   "Morning meditation practice",
		StartedAt:     startedAt,
	}
	_, output, err := progress.CreateActivity(ctx, nil, input)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "Daily Meditation", output.Activity.Name)
	assert.Equal(s.T(), "habit_progress", output.Activity.ProgressType)
	assert.Equal(s.T(), "Morning meditation practice", output.Activity.Description)
}

func (s *IntegrationTestSuite) TestCreateActivity_InvalidProgressType() {
	ctx := s.Context()

	input := progress.CreateActivityInput{
		Name:          "Test",
		ProgressType:  "invalid_type",
		FrequencyDays: 1,
	}
	_, _, err := progress.CreateActivity(ctx, nil, input)
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "invalid progress_type")
}

func (s *IntegrationTestSuite) TestCreateActivity_InvalidFrequencyDays() {
	ctx := s.Context()

	input := progress.CreateActivityInput{
		Name:          "Test",
		ProgressType:  "mood",
		FrequencyDays: 0,
	}
	_, _, err := progress.CreateActivity(ctx, nil, input)
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "frequency_days must be at least 1")
}

func (s *IntegrationTestSuite) TestCreateActivity_EmptyName() {
	ctx := s.Context()

	input := progress.CreateActivityInput{
		Name:          "",
		ProgressType:  "mood",
		FrequencyDays: 1,
	}
	_, _, err := progress.CreateActivity(ctx, nil, input)
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "name is required")
}

func (s *IntegrationTestSuite) TestCreateActivity_FutureStartedAt_NotInList() {
	ctx := s.Context()

	futureStartedAt := time.Now().AddDate(0, 0, 1).UTC().Format(time.RFC3339)
	input := progress.CreateActivityInput{
		Name:          "Future Activity",
		ProgressType:  "project_progress",
		FrequencyDays: 1,
		StartedAt:     futureStartedAt,
	}
	_, output, err := progress.CreateActivity(ctx, nil, input)
	require.NoError(s.T(), err)
	assert.Greater(s.T(), output.Activity.ID, int64(0))

	// Should not appear in get_activity_list (started_at > NOW())
	_, listOutput, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{})
	require.NoError(s.T(), err)
	for _, a := range listOutput.Activities {
		assert.NotEqual(s.T(), output.Activity.ID, a.ID)
	}
}

func (s *IntegrationTestSuite) TestEditActivity_UpdateName() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Old Name",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	newName := "New Name"
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID: activityID,
		Name:       &newName,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "New Name", output.Activity.Name)
	assert.Equal(s.T(), activityID, output.Activity.ID)

	// Verify persisted
	updated, err := db.GetActivity(ctx, activityID, userID)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "New Name", updated.Name)
}

func (s *IntegrationTestSuite) TestEditActivity_UpdateDescription() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Driver's License",
		Description:   "Выписка, теория, занятия, экзамен",
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 7,
		StartedAt:     time.Now().AddDate(0, -6, 0),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	newDesc := "Экзамен сдан, права получены"
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:  activityID,
		Description: &newDesc,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "Экзамен сдан, права получены", output.Activity.Description)
	assert.Equal(s.T(), "Driver's License", output.Activity.Name) // unchanged
}

func (s *IntegrationTestSuite) TestEditActivity_ClearDescription() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test",
		Description:   "Some description",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	emptyDesc := ""
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:  activityID,
		Description: &emptyDesc,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "", output.Activity.Description)
}

func (s *IntegrationTestSuite) TestEditActivity_UpdateFrequencyDays() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Weekly Review",
		ProgressType:  domain.ProgressTypeHabitProgress,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	newFreq := 7
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:    activityID,
		FrequencyDays: &newFreq,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), 7, output.Activity.FrequencyDays)
}

func (s *IntegrationTestSuite) TestEditActivity_UpdateMultipleFields() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Old Name",
		Description:   "Old description",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	newName := "New Name"
	newDesc := "New description"
	newFreq := 7
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:    activityID,
		Name:          &newName,
		Description:   &newDesc,
		FrequencyDays: &newFreq,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "New Name", output.Activity.Name)
	assert.Equal(s.T(), "New description", output.Activity.Description)
	assert.Equal(s.T(), 7, output.Activity.FrequencyDays)
}

func (s *IntegrationTestSuite) TestEditActivity_NotFound() {
	ctx := s.Context()

	newName := "Whatever"
	_, _, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID: 999999,
		Name:       &newName,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "activity not found")
}

func (s *IntegrationTestSuite) TestEditActivity_NoFieldsProvided() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	_, _, err = progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID: activityID,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "at least one field must be provided")
}

func (s *IntegrationTestSuite) TestEditActivity_InvalidFrequencyDays() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	invalidFreq := 0
	_, _, err = progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:    activityID,
		FrequencyDays: &invalidFreq,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "frequency_days must be at least 1")
}

func (s *IntegrationTestSuite) TestEditActivity_UpdateProgressType() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Менторинг и консультации",
		ProgressType:  domain.ProgressTypeHabitProgress,
		FrequencyDays: 7,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	newType := string(domain.ProgressTypePromiseState)
	_, output, err := progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:   activityID,
		ProgressType: &newType,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "promise_state", output.Activity.ProgressType)

	// Verify persisted
	updated, err := db.GetActivity(ctx, activityID, userID)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), domain.ProgressTypePromiseState, updated.ProgressType)
}

func (s *IntegrationTestSuite) TestEditActivity_InvalidProgressType() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	invalidType := "not_a_real_type"
	_, _, err = progress.EditActivity(ctx, nil, progress.EditActivityInput{
		ActivityID:   activityID,
		ProgressType: &invalidType,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "invalid progress_type")
}

func (s *IntegrationTestSuite) TestEditProgressPoint_UpdateValue() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	point := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		Note:       "Original note",
		ProgressAt: time.Now(),
	}
	pointID, err := db.CreateProgress(ctx, point)
	require.NoError(s.T(), err)

	newValue := -1
	_, output, err := progress.EditProgressPoint(ctx, nil, progress.EditProgressPointInput{
		ProgressID: pointID,
		Value:      &newValue,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), -1, output.Progress.Value)
	assert.Equal(s.T(), "Original note", output.Progress.Note) // unchanged

	points, err := db.ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID, Limit: 10})
	require.NoError(s.T(), err)
	require.Len(s.T(), points, 1)
	assert.Equal(s.T(), -1, points[0].Value)
}

func (s *IntegrationTestSuite) TestEditProgressPoint_ClearNote() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	point := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		Note:       "Typo'd note",
		ProgressAt: time.Now(),
	}
	pointID, err := db.CreateProgress(ctx, point)
	require.NoError(s.T(), err)

	emptyNote := ""
	_, output, err := progress.EditProgressPoint(ctx, nil, progress.EditProgressPointInput{
		ProgressID: pointID,
		Note:       &emptyNote,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "", output.Progress.Note)
}

func (s *IntegrationTestSuite) TestEditProgressPoint_UpdateHoursLeftAndProgressAt() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Project",
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 1,
		StartedAt:     time.Now().AddDate(0, 0, -10),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	originalHours := 10.0
	point := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		HoursLeft:  &originalHours,
		ProgressAt: time.Now().AddDate(0, 0, -2),
	}
	pointID, err := db.CreateProgress(ctx, point)
	require.NoError(s.T(), err)

	newHours := 4.5
	newProgressAt := time.Now().AddDate(0, 0, -1).UTC().Format(time.RFC3339)
	_, output, err := progress.EditProgressPoint(ctx, nil, progress.EditProgressPointInput{
		ProgressID: pointID,
		HoursLeft:  &newHours,
		ProgressAt: &newProgressAt,
	})
	require.NoError(s.T(), err)
	require.NotNil(s.T(), output.Progress.HoursLeft)
	assert.Equal(s.T(), 4.5, *output.Progress.HoursLeft)
	assert.NotEmpty(s.T(), output.Progress.ProgressAt)
}

func (s *IntegrationTestSuite) TestEditProgressPoint_NotFound() {
	ctx := s.Context()

	newValue := 1
	_, _, err := progress.EditProgressPoint(ctx, nil, progress.EditProgressPointInput{
		ProgressID: 999999,
		Value:      &newValue,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "progress point not found")
}

func (s *IntegrationTestSuite) TestEditProgressPoint_NoFieldsProvided() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	point := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		ProgressAt: time.Now(),
	}
	pointID, err := db.CreateProgress(ctx, point)
	require.NoError(s.T(), err)

	_, _, err = progress.EditProgressPoint(ctx, nil, progress.EditProgressPointInput{
		ProgressID: pointID,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "at least one field must be provided")
}

func (s *IntegrationTestSuite) TestEditProgressPoint_InvalidValue() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	point := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		ProgressAt: time.Now(),
	}
	pointID, err := db.CreateProgress(ctx, point)
	require.NoError(s.T(), err)

	invalidValue := 5
	_, _, err = progress.EditProgressPoint(ctx, nil, progress.EditProgressPointInput{
		ProgressID: pointID,
		Value:      &invalidValue,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "value must be between -2 and +2")
}

func (s *IntegrationTestSuite) TestEditProgressPoint_RefreshesLastPointAt() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()
	now := time.Now().UTC()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -10),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	point := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -5),
	}
	pointID, err := db.CreateProgress(ctx, point)
	require.NoError(s.T(), err)

	// Backdate the point further than it was created at — a naive
	// "overwrite last_point_at with this edit's progress_at" would still
	// pass here, so this alone doesn't prove recomputation; the real test
	// is TestDeleteProgressPoint_RefreshesLastPointAt below where deleting
	// the newest of two points must fall back to the older one.
	newProgressAt := now.AddDate(0, 0, -8).UTC().Format(time.RFC3339)
	_, _, err = progress.EditProgressPoint(ctx, nil, progress.EditProgressPointInput{
		ProgressID: pointID,
		ProgressAt: &newProgressAt,
	})
	require.NoError(s.T(), err)

	activities, err := db.ListActivities(ctx, domain.ActivityFilter{UserID: userID, Statuses: []domain.ActivityStatus{domain.ActivityStatusActive}})
	require.NoError(s.T(), err)
	require.Len(s.T(), activities, 1)
	require.NotNil(s.T(), activities[0].LastPointAt)
	assert.WithinDuration(s.T(), now.AddDate(0, 0, -8), *activities[0].LastPointAt, time.Second)
}

func (s *IntegrationTestSuite) TestDeleteProgressPoint_Success() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     time.Now(),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	point := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      2,
		Note:       "Duplicate entry",
		ProgressAt: time.Now(),
	}
	pointID, err := db.CreateProgress(ctx, point)
	require.NoError(s.T(), err)

	_, output, err := progress.DeleteProgressPoint(ctx, nil, progress.DeleteProgressPointInput{
		ProgressID: pointID,
	})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), pointID, output.ProgressID)
	assert.Equal(s.T(), 2, output.Value)
	assert.Equal(s.T(), "Duplicate entry", output.Note)

	points, err := db.ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID, Limit: 10})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), points)
}

func (s *IntegrationTestSuite) TestDeleteProgressPoint_NotFound() {
	ctx := s.Context()

	_, _, err := progress.DeleteProgressPoint(ctx, nil, progress.DeleteProgressPointInput{
		ProgressID: 999999,
	})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "progress point not found")
}

func (s *IntegrationTestSuite) TestDeleteProgressPoint_RefreshesLastPointAt() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()
	now := time.Now().UTC()

	activity := &domain.Activity{
		UserID:        userID,
		Name:          "Test Activity",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -10),
	}
	activityID, err := db.CreateActivity(ctx, activity)
	require.NoError(s.T(), err)

	olderPoint := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -5),
	}
	_, err = db.CreateProgress(ctx, olderPoint)
	require.NoError(s.T(), err)

	newerPoint := &domain.ActivityPoint{
		ActivityID: activityID,
		UserID:     userID,
		Value:      2,
		ProgressAt: now.AddDate(0, 0, -1),
	}
	newerPointID, err := db.CreateProgress(ctx, newerPoint)
	require.NoError(s.T(), err)

	// Delete the newest point — last_point_at must fall back to the
	// remaining older point, not stay stuck on the deleted one's timestamp.
	_, _, err = progress.DeleteProgressPoint(ctx, nil, progress.DeleteProgressPointInput{
		ProgressID: newerPointID,
	})
	require.NoError(s.T(), err)

	activities, err := db.ListActivities(ctx, domain.ActivityFilter{UserID: userID, Statuses: []domain.ActivityStatus{domain.ActivityStatusActive}})
	require.NoError(s.T(), err)
	require.Len(s.T(), activities, 1)
	require.NotNil(s.T(), activities[0].LastPointAt)
	assert.WithinDuration(s.T(), now.AddDate(0, 0, -5), *activities[0].LastPointAt, time.Second)
}

func (s *IntegrationTestSuite) TestGetActivityList_SortedByDaysUntilCheckIn() {
	ctx := s.Context()
	db := s.Repo()
	userID := s.UserID()
	now := time.Now()

	// Create Activity 1: "Overdue Daily" - freq=1, point 3 days ago → distance=-2 (should be 1st)
	activity1 := &domain.Activity{
		UserID:        userID,
		Name:          "Overdue Daily",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -10),
	}
	id1, err := db.CreateActivity(ctx, activity1)
	require.NoError(s.T(), err)

	point1 := &domain.ActivityPoint{
		ActivityID: id1,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -3),
	}
	_, err = db.CreateProgress(ctx, point1)
	require.NoError(s.T(), err)

	// Create Activity 2: "Overdue Weekly" - freq=7, point 10 days ago → distance=-3 (should be 2nd)
	activity2 := &domain.Activity{
		UserID:        userID,
		Name:          "Overdue Weekly",
		ProgressType:  domain.ProgressTypeHabitProgress,
		FrequencyDays: 7,
		StartedAt:     now.AddDate(0, 0, -20),
	}
	id2, err := db.CreateActivity(ctx, activity2)
	require.NoError(s.T(), err)

	point2 := &domain.ActivityPoint{
		ActivityID: id2,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -10),
	}
	_, err = db.CreateProgress(ctx, point2)
	require.NoError(s.T(), err)

	// Create Activity 3: "Due Today" - freq=1, point 1 day ago → distance=0 (should be 3rd)
	activity3 := &domain.Activity{
		UserID:        userID,
		Name:          "Due Today",
		ProgressType:  domain.ProgressTypeMood,
		FrequencyDays: 1,
		StartedAt:     now.AddDate(0, 0, -5),
	}
	id3, err := db.CreateActivity(ctx, activity3)
	require.NoError(s.T(), err)

	point3 := &domain.ActivityPoint{
		ActivityID: id3,
		UserID:     userID,
		Value:      2,
		ProgressAt: now.AddDate(0, 0, -1),
	}
	_, err = db.CreateProgress(ctx, point3)
	require.NoError(s.T(), err)

	// Create Activity 4: "Due Soon" - freq=7, point 5 days ago → distance=+2 (should be 4th)
	activity4 := &domain.Activity{
		UserID:        userID,
		Name:          "Due Soon",
		ProgressType:  domain.ProgressTypeProjectProgress,
		FrequencyDays: 7,
		StartedAt:     now.AddDate(0, 0, -15),
	}
	id4, err := db.CreateActivity(ctx, activity4)
	require.NoError(s.T(), err)

	point4 := &domain.ActivityPoint{
		ActivityID: id4,
		UserID:     userID,
		Value:      1,
		ProgressAt: now.AddDate(0, 0, -5),
	}
	_, err = db.CreateProgress(ctx, point4)
	require.NoError(s.T(), err)

	// Create Activity 5: "Due Later" - freq=14, point 8 days ago → distance=+6 (should be 5th)
	activity5 := &domain.Activity{
		UserID:        userID,
		Name:          "Due Later",
		ProgressType:  domain.ProgressTypePromiseState,
		FrequencyDays: 14,
		StartedAt:     now.AddDate(0, 0, -30),
	}
	id5, err := db.CreateActivity(ctx, activity5)
	require.NoError(s.T(), err)

	point5 := &domain.ActivityPoint{
		ActivityID: id5,
		UserID:     userID,
		Value:      2,
		ProgressAt: now.AddDate(0, 0, -8),
	}
	_, err = db.CreateProgress(ctx, point5)
	require.NoError(s.T(), err)

	// Call get_activity_list
	_, output, err := progress.GetActivityList(ctx, nil, progress.GetActivityListInput{ActiveOnly: true})
	require.NoError(s.T(), err)

	// Verify count
	require.Len(s.T(), output.Activities, 5)

	// Verify sorting order by days until check-in (distance calculation)
	// Distance = (last_point_at + frequency_days) - NOW()
	// Activity 2: (-10 days + 7 days) = -3 days (MOST overdue, comes first)
	// Activity 1: (-3 days + 1 day) = -2 days (overdue)
	// Activity 3: (-1 day + 1 day) = 0 days (due today)
	// Activity 4: (-5 days + 7 days) = +2 days (due soon)
	// Activity 5: (-8 days + 14 days) = +6 days (due later)
	assert.Equal(s.T(), "Overdue Weekly", output.Activities[0].Name)
	assert.Equal(s.T(), 7, output.Activities[0].FrequencyDays)

	assert.Equal(s.T(), "Overdue Daily", output.Activities[1].Name)
	assert.Equal(s.T(), 1, output.Activities[1].FrequencyDays)

	assert.Equal(s.T(), "Due Today", output.Activities[2].Name)
	assert.Equal(s.T(), 1, output.Activities[2].FrequencyDays)

	assert.Equal(s.T(), "Due Soon", output.Activities[3].Name)
	assert.Equal(s.T(), 7, output.Activities[3].FrequencyDays)

	assert.Equal(s.T(), "Due Later", output.Activities[4].Name)
	assert.Equal(s.T(), 14, output.Activities[4].FrequencyDays)
}

// --- WIP limit (create_activity / edit_activity) -----------------------------

// seedActivity writes an activity straight to the repository, bypassing the
// WIP-limit check, so tests can fill or overfill a limit.
func (s *IntegrationTestSuite) seedActivity(ctx context.Context, name string, progressType domain.ProgressType, status domain.ActivityStatus, startedAt time.Time) int64 {
	id, err := s.Repo().CreateActivity(ctx, &domain.Activity{
		UserID:        gateways.UserIDFromContext(ctx),
		Name:          name,
		ProgressType:  progressType,
		Status:        status,
		FrequencyDays: 7,
		StartedAt:     startedAt,
	})
	s.Require().NoError(err)
	return id
}

func (s *IntegrationTestSuite) setProfileSettings(ctx context.Context, settings map[string]any) {
	_, _, err := profile.EditProfile(ctx, nil, profile.EditProfileInput{Settings: settings})
	s.Require().NoError(err)
}

func (s *IntegrationTestSuite) TestCreateActivity_Limits() {
	ctx := s.Context()
	s.createProfileUser(ctx)
	past := time.Now().AddDate(0, 0, -1)
	create := func(name, progressType string) (progress.CreateActivityOutput, error) {
		_, out, err := progress.CreateActivity(ctx, nil, progress.CreateActivityInput{
			Name: name, ProgressType: progressType, FrequencyDays: 7, StartedAt: past.UTC().Format(time.RFC3339),
		})
		return out, err
	}
	countActive := func() int {
		active, err := profile.ActiveActivities(ctx, s.Repo(), gateways.UserIDFromContext(ctx))
		s.Require().NoError(err)
		return len(active)
	}

	// Not counted: inactive statuses and another user's activities.
	s.seedActivity(ctx, "Paused one", domain.ProgressTypeHabitProgress, domain.ActivityStatusPaused, past)
	s.seedActivity(ctx, "Finished one", domain.ProgressTypeHabitProgress, domain.ActivityStatusFinished, past)
	s.seedActivity(ctx, "Dropped one", domain.ProgressTypeHabitProgress, domain.ActivityStatusDropped, past)
	other := s.otherUserContext(ctx)
	for i := 0; i < 6; i++ {
		s.seedActivity(other, fmt.Sprintf("Foreign %d", i), domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
	}

	s.Run("per-type limit reached, rejected", func() {
		s.seedActivity(ctx, "Habit A", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
		s.seedActivity(ctx, "Habit B", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
		_, err := create("Habit C", "habit_progress")
		s.Require().NoError(err, "paused, finished, dropped and foreign activities don't count")

		_, err = create("Habit D", "habit_progress")
		s.Require().Error(err)
		s.Contains(err.Error(), "active habit_progress limit reached (3 of 3)")
		s.Contains(err.Error(), "«Habit A»")
		s.Equal(3, countActive())
	})

	s.Run("future-dated active activity counts", func() {
		s.seedActivity(ctx, "Future project", domain.ProgressTypeProjectProgress, domain.ActivityStatusActive, time.Now().AddDate(0, 1, 0))
		s.seedActivity(ctx, "Project B", domain.ProgressTypeProjectProgress, domain.ActivityStatusActive, past)
		s.seedActivity(ctx, "Mood", domain.ProgressTypeMood, domain.ActivityStatusActive, past)
		s.Equal(6, countActive())
	})

	s.Run("total limit reached, rejected with the counted activities listed", func() {
		_, err := create("Promise", "promise_state")
		s.Require().Error(err)
		s.Contains(err.Error(), "active activity limit reached (6 of 6)")
		s.Contains(err.Error(), "«Future project»")
		s.NotContains(err.Error(), "«Paused one»")
		s.Equal(6, countActive())
	})

	s.Run("exempt activity doesn't count", func() {
		active, err := profile.ActiveActivities(ctx, s.Repo(), gateways.UserIDFromContext(ctx))
		s.Require().NoError(err)
		var moodID int64
		for _, a := range active {
			if a.Name == "Mood" {
				moodID = a.ID
			}
		}
		s.setProfileSettings(ctx, map[string]any{"limit_exempt_activity_ids": []int64{moodID}})

		_, err = create("Promise", "promise_state")
		s.Require().NoError(err)
	})

	s.Run("limit changed in settings applies", func() {
		_, err := create("Another promise", "promise_state")
		s.Require().Error(err)

		s.setProfileSettings(ctx, map[string]any{"max_active_activities": 7})
		_, err = create("Another promise", "promise_state")
		s.Require().NoError(err)
	})
}

func (s *IntegrationTestSuite) TestEditActivity_Limits() {
	ctx := s.Context()
	s.createProfileUser(ctx)
	past := time.Now().AddDate(0, 0, -1)
	s.setProfileSettings(ctx, map[string]any{"max_active_activities": 3, "max_active_activities_per_progress_type": 2})

	habitA := s.seedActivity(ctx, "Habit A", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
	s.seedActivity(ctx, "Habit B", domain.ProgressTypeHabitProgress, domain.ActivityStatusActive, past)
	project := s.seedActivity(ctx, "Project", domain.ProgressTypeProjectProgress, domain.ActivityStatusActive, past)
	paused := s.seedActivity(ctx, "Paused project", domain.ProgressTypeProjectProgress, domain.ActivityStatusPaused, past)

	edit := func(input progress.EditActivityInput) error {
		_, _, err := progress.EditActivity(ctx, nil, input)
		return err
	}
	status := func(id int64) domain.ActivityStatus {
		a, err := s.Repo().GetActivity(ctx, id, gateways.UserIDFromContext(ctx))
		s.Require().NoError(err)
		return a.Status
	}

	s.Run("resuming a paused activity at total limit, rejected and unchanged", func() {
		err := edit(progress.EditActivityInput{ActivityID: paused, Status: strPtr("active")})
		s.Require().Error(err)
		s.Contains(err.Error(), "active activity limit reached (3 of 3)")
		s.Equal(domain.ActivityStatusPaused, status(paused))
	})

	s.Run("changing progress type into a full type, rejected", func() {
		err := edit(progress.EditActivityInput{ActivityID: project, ProgressType: strPtr("habit_progress")})
		s.Require().Error(err)
		s.Contains(err.Error(), "active habit_progress limit reached (2 of 2)")
	})

	s.Run("pausing while at limit succeeds, then resuming within limit succeeds", func() {
		s.Require().NoError(edit(progress.EditActivityInput{ActivityID: project, Status: strPtr("paused")}))
		s.Require().NoError(edit(progress.EditActivityInput{ActivityID: paused, Status: strPtr("active")}))
		s.Equal(domain.ActivityStatusActive, status(paused))
	})

	s.Run("renaming while over a lowered limit succeeds", func() {
		s.setProfileSettings(ctx, map[string]any{"max_active_activities": 1})
		s.Require().NoError(edit(progress.EditActivityInput{ActivityID: habitA, Name: strPtr("Habit A renamed")}))
	})

	s.Run("exempt activity resumes when full", func() {
		s.setProfileSettings(ctx, map[string]any{"limit_exempt_activity_ids": []int64{habitA}})
		s.Require().NoError(edit(progress.EditActivityInput{ActivityID: habitA, Status: strPtr("paused")}))
		s.Require().NoError(edit(progress.EditActivityInput{ActivityID: habitA, Status: strPtr("active")}))
		s.Equal(domain.ActivityStatusActive, status(habitA))
	})
}
