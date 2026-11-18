package tests

// Covers the "Steps" feature from docs/functions/progress-spec.md (backlog:
// steps — concrete, short-horizon next-actions owned by an activity): the
// create_step/edit_step/delete_step/get_step_list MCP tools, plus their web
// surfacing in the browse list, drill-down, and "log a point" form.

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/achievements"
	"personal/action/progress"
	"personal/domain"
	"personal/gateways"
)

// --- create_step --------------------------------------------------------

func (s *IntegrationTestSuite) TestCreateStep_Success() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))

	_, output, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{
		ActivityID: activityID,
		Name:       "Book moving truck",
		Type:       "one_time",
	})
	require.NoError(s.T(), err)
	assert.Greater(s.T(), output.Step.ID, int64(0))
	assert.Equal(s.T(), activityID, output.Step.ActivityID)
	assert.Equal(s.T(), "Book moving truck", output.Step.Name)
	assert.Equal(s.T(), "one_time", output.Step.Type)
	assert.Equal(s.T(), "active", output.Step.Status)
	assert.Empty(s.T(), output.Step.ClosedAt)

	steps, err := s.Repo().ListSteps(ctx, domain.StepFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), steps, 1)
	assert.Nil(s.T(), steps[0].CreatedByProgressPointID, "created_by_progress_point_id stays NULL when not passed")
}

func (s *IntegrationTestSuite) TestCreateStep_CreatedByProgressPoint() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Sailing", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	pointID := s.createPoint(ctx, activityID)
	anotherActivity := s.createActivity(ctx, "Gym", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	anotherActivityPoint := s.createPoint(ctx, anotherActivity)

	otherCtx := s.otherUserContext(ctx)
	foreignPoint := s.createPoint(otherCtx, s.createActivity(otherCtx, "Other", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5)))

	tests := []struct {
		name    string
		pointID int64
		wantErr string
	}{
		{name: "link saved", pointID: pointID},
		{name: "other user's point fails", pointID: foreignPoint, wantErr: "progress point not found"},
		{name: "point of another activity fails", pointID: anotherActivityPoint, wantErr: "another activity"},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			_, output, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{
				ActivityID:               activityID,
				Name:                     "Book a sailing lesson",
				Type:                     "one_time",
				CreatedByProgressPointID: &tt.pointID,
			})
			if tt.wantErr != "" {
				require.Error(s.T(), err)
				assert.Contains(s.T(), err.Error(), tt.wantErr)
				return
			}
			require.NoError(s.T(), err)

			step, err := s.Repo().GetStep(ctx, output.Step.ID, userID)
			require.NoError(s.T(), err)
			require.NotNil(s.T(), step.CreatedByProgressPointID)
			assert.Equal(s.T(), pointID, *step.CreatedByProgressPointID)
		})
	}
}

func (s *IntegrationTestSuite) TestCreateStep_InvalidType() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))

	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "x", Type: "bogus"})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "invalid type")
}

func (s *IntegrationTestSuite) TestCreateStep_EmptyName() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))

	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "   ", Type: "one_time"})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "name is required")
}

func (s *IntegrationTestSuite) TestCreateStep_ActivityNotFound() {
	ctx := s.Context()

	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: 999999999, Name: "x", Type: "one_time"})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "activity not found")
}

// --- edit_step -----------------------------------------------------------

func (s *IntegrationTestSuite) TestEditStep_Rename() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Old name", Type: "one_time"})
	require.NoError(s.T(), err)

	newName := "New name"
	_, output, err := progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID, Name: &newName})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "New name", output.Step.Name)
}

func (s *IntegrationTestSuite) TestEditStep_CloseSetsClosedAt() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)

	status := "finished"
	_, output, err := progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID, Status: &status})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "finished", output.Step.Status)
	assert.NotEmpty(s.T(), output.Step.ClosedAt)
}

func (s *IntegrationTestSuite) TestEditStep_ReopenClearsClosedAt() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)

	finished := "finished"
	_, _, err = progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID, Status: &finished})
	require.NoError(s.T(), err)

	active := "active"
	_, output, err := progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID, Status: &active})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "active", output.Step.Status)
	assert.Empty(s.T(), output.Step.ClosedAt)
}

func (s *IntegrationTestSuite) TestEditStep_LinksCompletedByProgressPoint() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)

	pointID, err := s.Repo().CreateProgress(ctx, &domain.ActivityPoint{ActivityID: activityID, UserID: userID, Value: 1, ProgressAt: time.Now()})
	require.NoError(s.T(), err)

	status := "finished"
	_, output, err := progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID, Status: &status, CompletedByProgressPointID: &pointID})
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "finished", output.Step.Status)

	step, err := s.Repo().GetStep(ctx, created.Step.ID, userID)
	require.NoError(s.T(), err)
	require.NotNil(s.T(), step.CompletedByProgressPointID)
	assert.Equal(s.T(), pointID, *step.CompletedByProgressPointID)
}

func (s *IntegrationTestSuite) TestEditStep_NotFound() {
	ctx := s.Context()
	name := "x"
	_, _, err := progress.EditStep(ctx, nil, progress.EditStepInput{StepID: 999999999, Name: &name})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "step not found")
}

func (s *IntegrationTestSuite) TestEditStep_NoFieldsProvided() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)

	_, _, err = progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "at least one field")
}

// --- delete_step -----------------------------------------------------------

func (s *IntegrationTestSuite) TestDeleteStep_Success() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)

	_, output, err := progress.DeleteStep(ctx, nil, progress.DeleteStepInput{StepID: created.Step.ID})
	require.NoError(s.T(), err)
	assert.True(s.T(), output.Success)

	step, err := s.Repo().GetStep(ctx, created.Step.ID, userID)
	require.NoError(s.T(), err)
	assert.Nil(s.T(), step)
}

func (s *IntegrationTestSuite) TestDeleteStep_ReferencedByAchievement_Rejected() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Greek", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Speaking club", Type: "repeatable"})
	require.NoError(s.T(), err)
	stepID := created.Step.ID

	_, ach, err := achievements.CreateAchievement(ctx, nil, achievements.CreateAchievementInput{Name: "Speaking club 10 times", AchievementType: "step_execution_count", TargetValue: 10, StepID: &stepID})
	require.NoError(s.T(), err)
	require.Empty(s.T(), ach.Error)

	_, _, err = progress.DeleteStep(ctx, nil, progress.DeleteStepInput{StepID: stepID})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "an achievement still references it")

	step, err := s.Repo().GetStep(ctx, stepID, userID)
	require.NoError(s.T(), err)
	assert.NotNil(s.T(), step, "the step must still exist")
}

func (s *IntegrationTestSuite) TestDeleteStep_NotFound() {
	ctx := s.Context()
	_, _, err := progress.DeleteStep(ctx, nil, progress.DeleteStepInput{StepID: 999999999})
	require.Error(s.T(), err)
	assert.Contains(s.T(), err.Error(), "step not found")
}

// --- get_step_list -----------------------------------------------------------

func (s *IntegrationTestSuite) TestGetStepList_DefaultsToActive() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, activeStep, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)
	_, doneStep, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Pack boxes", Type: "repeatable"})
	require.NoError(s.T(), err)

	finished := "finished"
	_, _, err = progress.EditStep(ctx, nil, progress.EditStepInput{StepID: doneStep.Step.ID, Status: &finished})
	require.NoError(s.T(), err)

	_, output, err := progress.GetStepList(ctx, nil, progress.GetStepListInput{})
	require.NoError(s.T(), err)
	require.Len(s.T(), output.Steps, 1)
	assert.Equal(s.T(), activeStep.Step.ID, output.Steps[0].ID)
	assert.Equal(s.T(), "Move apartment", output.Steps[0].ActivityName)
}

func (s *IntegrationTestSuite) TestGetStepList_FilterByActivity() {
	ctx := s.Context()
	activity1 := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	activity2 := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activity1, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)
	_, _, err = progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activity2, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)

	_, output, err := progress.GetStepList(ctx, nil, progress.GetStepListInput{ActivityID: activity1})
	require.NoError(s.T(), err)
	require.Len(s.T(), output.Steps, 1)
	assert.Equal(s.T(), "Book truck", output.Steps[0].Name)
}

func (s *IntegrationTestSuite) TestGetStepList_ExcludesStepsOfInactiveActivity() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)

	s.finishActivity(ctx, activityID, userID, time.Now())

	_, output, err := progress.GetStepList(ctx, nil, progress.GetStepListInput{ActivityID: activityID})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), output.Steps, "a step belonging to a finished activity must never be returned")
}

func (s *IntegrationTestSuite) TestGetStepList_FilterByStatusFinished() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)
	finished := "finished"
	_, _, err = progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID, Status: &finished})
	require.NoError(s.T(), err)

	_, output, err := progress.GetStepList(ctx, nil, progress.GetStepListInput{Status: "finished"})
	require.NoError(s.T(), err)
	require.Len(s.T(), output.Steps, 1)
	assert.Equal(s.T(), "finished", output.Steps[0].Status)
}

// --- Web: browse list, drill-down, and "log a point" form -----------------

func (s *IntegrationTestSuite) TestBrowse_ShowsOpenStepsCompactUnderActiveActivity() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book moving truck", Type: "one_time"})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	req := httptest.NewRequest(http.MethodGet, "/web/progress/browse", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Contains(s.T(), w.Body.String(), "Book moving truck")
}

func (s *IntegrationTestSuite) TestBrowseDetail_ShowsOpenStepsForActiveActivity() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book moving truck", Type: "one_time"})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/web/progress/browse/%d", activityID), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.Contains(s.T(), w.Body.String(), "Book moving truck")
}

func (s *IntegrationTestSuite) TestBrowseDetail_HidesStepsForFinishedActivity() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -20))
	_, _, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book moving truck", Type: "one_time"})
	require.NoError(s.T(), err)

	s.finishActivity(ctx, activityID, userID, time.Now())

	r := s.browseRouter(ctx)
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/web/progress/browse/%d", activityID), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code)
	assert.NotContains(s.T(), w.Body.String(), "Book moving truck", "a finished activity's drill-down must not show its steps")
}

func (s *IntegrationTestSuite) TestBrowseNewPoint_ShowsOpenStepCheckboxesAndNewStepFields() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book moving truck", Type: "one_time"})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/web/progress/browse/%d/points/new", activityID), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(s.T(), body, "Book moving truck")
	assert.Contains(s.T(), body, fmt.Sprintf(`name="close_step_ids" value="%d"`, created.Step.ID))
	assert.Contains(s.T(), body, `name="new_one_time_steps"`)
	assert.Contains(s.T(), body, `name="new_repeatable_steps"`)
}

func (s *IntegrationTestSuite) TestBrowseCreatePoint_ClosesCheckedSteps() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book moving truck", Type: "one_time"})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	form := url.Values{"value": {"1"}, "close_step_ids": {fmt.Sprint(created.Step.ID)}}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/web/progress/browse/%d/points", activityID), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusFound, w.Code)

	step, err := s.Repo().GetStep(ctx, created.Step.ID, userID)
	require.NoError(s.T(), err)
	require.NotNil(s.T(), step)
	assert.Equal(s.T(), domain.StepStatusFinished, step.Status)
	assert.NotNil(s.T(), step.ClosedAt)
	require.NotNil(s.T(), step.CompletedByProgressPointID)

	points, err := s.Repo().ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), points, 1)
	assert.Equal(s.T(), points[0].ID, *step.CompletedByProgressPointID)
}

func (s *IntegrationTestSuite) TestBrowseCreatePoint_QueuesNewStepsFromSemicolonSeparatedFields() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))

	r := s.browseRouter(ctx)
	form := url.Values{
		"value":                {"1"},
		"new_one_time_steps":   {"Book moving truck ; Cancel internet"},
		"new_repeatable_steps": {"Pack a box"},
	}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/web/progress/browse/%d/points", activityID), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusFound, w.Code)

	steps, err := s.Repo().ListSteps(ctx, domain.StepFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), steps, 3)

	byName := make(map[string]domain.Step, len(steps))
	for _, st := range steps {
		byName[st.Name] = st
	}
	require.Contains(s.T(), byName, "Book moving truck")
	require.Contains(s.T(), byName, "Cancel internet")
	require.Contains(s.T(), byName, "Pack a box")
	assert.Equal(s.T(), domain.StepTypeOneTime, byName["Book moving truck"].Type)
	assert.Equal(s.T(), domain.StepTypeOneTime, byName["Cancel internet"].Type)
	assert.Equal(s.T(), domain.StepTypeRepeatable, byName["Pack a box"].Type)

	points, err := s.Repo().ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), points, 1)
	for _, st := range steps {
		require.NotNil(s.T(), st.CreatedByProgressPointID)
		assert.Equal(s.T(), points[0].ID, *st.CreatedByProgressPointID)
	}
}

// --- Repeatable step executions ----------------------------------------------
// A repeatable step is executed (not closed) by a progress point via
// activity_progress.executed_step_id — at most one per point.

func (s *IntegrationTestSuite) TestCreateProgressPoint_ExecutesRepeatableStepWhichStaysActive() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice on Duolingo", Type: "repeatable"})
	require.NoError(s.T(), err)

	stepID := created.Step.ID
	_, output, err := progress.CreateProgressPoint(ctx, nil, progress.CreateProgressPointInput{ActivityID: activityID, Value: 1, ExecutedStepID: &stepID})
	require.NoError(s.T(), err)
	require.NotNil(s.T(), output.Progress.ExecutedStepID)
	assert.Equal(s.T(), stepID, *output.Progress.ExecutedStepID)

	step, err := s.Repo().GetStep(ctx, stepID, userID)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), domain.StepStatusActive, step.Status, "executing a repeatable step must not close it")
	assert.Nil(s.T(), step.ClosedAt)

	_, list, err := progress.GetStepList(ctx, nil, progress.GetStepListInput{ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), list.Steps, 1)
	assert.NotEmpty(s.T(), list.Steps[0].LastExecutedAt)
	assert.Equal(s.T(), 1, list.Steps[0].ExecutionsLast30Days)
}

func (s *IntegrationTestSuite) TestCreateProgressPoint_RejectsExecutingOneTimeStep() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Move apartment", domain.ProgressTypeProjectProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Book truck", Type: "one_time"})
	require.NoError(s.T(), err)

	stepID := created.Step.ID
	_, _, err = progress.CreateProgressPoint(ctx, nil, progress.CreateProgressPointInput{ActivityID: activityID, Value: 1, ExecutedStepID: &stepID})
	require.Error(s.T(), err)

	points, err := s.Repo().ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), points, "nothing is written when executed_step_id is invalid")
}

func (s *IntegrationTestSuite) TestCreateProgressPoint_RejectsExecutingStepOfAnotherActivity() {
	ctx := s.Context()
	activity1 := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	activity2 := s.createActivity(ctx, "Gym", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activity2, Name: "Stretch", Type: "repeatable"})
	require.NoError(s.T(), err)

	stepID := created.Step.ID
	_, _, err = progress.CreateProgressPoint(ctx, nil, progress.CreateProgressPointInput{ActivityID: activity1, Value: 1, ExecutedStepID: &stepID})
	require.Error(s.T(), err)
}

func (s *IntegrationTestSuite) TestCreateProgressPoint_RejectsExecutingFinishedStep() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)
	finished := "finished"
	_, _, err = progress.EditStep(ctx, nil, progress.EditStepInput{StepID: created.Step.ID, Status: &finished})
	require.NoError(s.T(), err)

	stepID := created.Step.ID
	_, _, err = progress.CreateProgressPoint(ctx, nil, progress.CreateProgressPointInput{ActivityID: activityID, Value: 1, ExecutedStepID: &stepID})
	require.Error(s.T(), err)
}

func (s *IntegrationTestSuite) TestGetStepList_ExecutionStatsCountOnlyLast30Days() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -60))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)
	_, _, err = progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Buy a textbook", Type: "one_time"})
	require.NoError(s.T(), err)

	stepID := created.Step.ID
	old := time.Now().AddDate(0, 0, -40).UTC().Truncate(time.Second)
	recent := time.Now().AddDate(0, 0, -5).UTC().Truncate(time.Second)
	for _, at := range []time.Time{old, recent} {
		_, _, err = progress.CreateProgressPoint(ctx, nil, progress.CreateProgressPointInput{
			ActivityID: activityID, Value: 1, ExecutedStepID: &stepID, ProgressAt: at.Format(time.RFC3339),
		})
		require.NoError(s.T(), err)
	}

	_, list, err := progress.GetStepList(ctx, nil, progress.GetStepListInput{ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), list.Steps, 2)

	byName := make(map[string]progress.StepListItem, len(list.Steps))
	for _, st := range list.Steps {
		byName[st.Name] = st
	}
	assert.Equal(s.T(), 1, byName["Practice"].ExecutionsLast30Days, "the 40-day-old execution is outside the window")
	lastExecutedAt, err := time.Parse(time.RFC3339, byName["Practice"].LastExecutedAt)
	require.NoError(s.T(), err)
	assert.True(s.T(), recent.Equal(lastExecutedAt), "last_executed_at is the latest point's progress_at, got %s", lastExecutedAt)

	assert.Empty(s.T(), byName["Buy a textbook"].LastExecutedAt)
	assert.Equal(s.T(), 0, byName["Buy a textbook"].ExecutionsLast30Days)
}

func (s *IntegrationTestSuite) TestDeleteStep_KeepsProgressPointThatExecutedIt() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)

	stepID := created.Step.ID
	_, point, err := progress.CreateProgressPoint(ctx, nil, progress.CreateProgressPointInput{ActivityID: activityID, Value: 1, ExecutedStepID: &stepID})
	require.NoError(s.T(), err)

	_, _, err = progress.DeleteStep(ctx, nil, progress.DeleteStepInput{StepID: stepID})
	require.NoError(s.T(), err)

	points, err := s.Repo().ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), points, 1)
	assert.Equal(s.T(), point.Progress.ID, points[0].ID)
	assert.Nil(s.T(), points[0].ExecutedStepID, "deleting the step only nulls the link")
}

func (s *IntegrationTestSuite) TestBrowseNewPoint_ShowsRepeatableStepsAsRadioGroup() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, oneTime, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Buy a textbook", Type: "one_time"})
	require.NoError(s.T(), err)
	_, repeatable, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/web/progress/browse/%d/points/new", activityID), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(s.T(), body, fmt.Sprintf(`name="close_step_ids" value="%d"`, oneTime.Step.ID))
	assert.NotContains(s.T(), body, fmt.Sprintf(`name="close_step_ids" value="%d"`, repeatable.Step.ID), "repeatable steps are not closed from the form")
	assert.Contains(s.T(), body, fmt.Sprintf(`type="radio" name="executed_step_id" value="%d"`, repeatable.Step.ID))
	assert.Contains(s.T(), body, `type="radio" name="executed_step_id" value="" checked`)
}

func (s *IntegrationTestSuite) TestBrowseCreatePoint_ExecutesChosenRepeatableStep() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, created, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	form := url.Values{"value": {"1"}, "executed_step_id": {fmt.Sprint(created.Step.ID)}}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/web/progress/browse/%d/points", activityID), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusFound, w.Code)

	points, err := s.Repo().ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	require.Len(s.T(), points, 1)
	require.NotNil(s.T(), points[0].ExecutedStepID)
	assert.Equal(s.T(), created.Step.ID, *points[0].ExecutedStepID)

	step, err := s.Repo().GetStep(ctx, created.Step.ID, userID)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), domain.StepStatusActive, step.Status)
}

func (s *IntegrationTestSuite) TestBrowseCreatePoint_RejectsMoreThanOneRepeatableStep() {
	ctx := s.Context()
	userID := gateways.UserIDFromContext(ctx)
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -5))
	_, step1, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)
	_, step2, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Watch a show", Type: "repeatable"})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	form := url.Values{"value": {"1"}, "executed_step_id": {fmt.Sprint(step1.Step.ID), fmt.Sprint(step2.Step.ID)}}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/web/progress/browse/%d/points", activityID), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code, "re-renders the form with an inline error")
	assert.Contains(s.T(), w.Body.String(), "only one repeatable step")

	points, err := s.Repo().ListProgress(ctx, domain.ProgressFilter{UserID: userID, ActivityID: activityID})
	require.NoError(s.T(), err)
	assert.Empty(s.T(), points)
}

func (s *IntegrationTestSuite) TestBrowseDetail_ShowsRepeatableStepExecutionHistory() {
	ctx := s.Context()
	activityID := s.createActivity(ctx, "Learn Spanish", domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -30))
	_, done, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Practice", Type: "repeatable"})
	require.NoError(s.T(), err)
	_, _, err = progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: "Watch a show", Type: "repeatable"})
	require.NoError(s.T(), err)

	stepID := done.Step.ID
	at := time.Now().AddDate(0, 0, -3)
	_, _, err = progress.CreateProgressPoint(ctx, nil, progress.CreateProgressPointInput{ActivityID: activityID, Value: 1, ExecutedStepID: &stepID, ProgressAt: at.Format(time.RFC3339)})
	require.NoError(s.T(), err)

	r := s.browseRouter(ctx)
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/web/progress/browse/%d", activityID), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(s.T(), http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(s.T(), body, "last "+at.Format("02.01")+", 1× in 30 days")
	assert.Contains(s.T(), body, "never done")
}
