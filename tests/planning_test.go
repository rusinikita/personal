package tests

// Covers the planning MCP tools from docs/functions/planning-spec.md.

import (
	"context"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/planning"
	"personal/action/progress"
	"personal/domain"
	"personal/gateways"
	"personal/util"
)

func planBlock(activityID int64, title, priority string) planning.BlockInput {
	return planning.BlockInput{ActivityID: activityID, Title: title, Priority: priority}
}

func inDays(days int) string {
	return time.Now().UTC().AddDate(0, 0, days).Format(time.RFC3339)
}

func (s *IntegrationTestSuite) planActivity(ctx context.Context, name string) int64 {
	return s.createActivity(ctx, name, domain.ProgressTypeHabitProgress, time.Now().AddDate(0, 0, -30))
}

func (s *IntegrationTestSuite) spikeIdea(ctx context.Context, body string) int64 {
	id := s.createIdea(ctx, body, time.Now())
	s.setIdeaStatus(ctx, id, domain.IdeaStatusSpike)
	return id
}

func (s *IntegrationTestSuite) planStep(ctx context.Context, activityID int64, name, stepType string) int64 {
	_, out, err := progress.CreateStep(ctx, nil, progress.CreateStepInput{ActivityID: activityID, Name: name, Type: stepType})
	require.NoError(s.T(), err)
	return out.Step.ID
}

// allDaySchedule is a window over the whole day on every weekday, so slots
// of its blocks don't depend on the clock.
func allDaySchedule() domain.PlanBlockSchedule {
	return domain.PlanBlockSchedule{DurationMinutes: 5, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, WindowStart: "00:00", WindowEnd: "23:59"}
}

// closedSchedule is a whole-day window on every weekday but today, so the
// type is never active in a test.
func closedSchedule() domain.PlanBlockSchedule {
	loc, err := time.LoadLocation("Asia/Nicosia")
	if err != nil {
		panic(err)
	}
	today := int(time.Now().In(loc).Weekday())
	if today == 0 {
		today = 7
	}
	schedule := allDaySchedule()
	schedule.Weekdays = nil
	for d := 1; d <= 7; d++ {
		if d != today {
			schedule.Weekdays = append(schedule.Weekdays, d)
		}
	}
	return schedule
}

// blockType creates a block type through create_plan_block_type.
func (s *IntegrationTestSuite) blockType(ctx context.Context, name string, schedule domain.PlanBlockSchedule) int64 {
	_, out, err := planning.CreatePlanBlockType(ctx, nil, planning.CreatePlanBlockTypeInput{Name: name, Schedule: schedule})
	require.NoError(s.T(), err)
	return out.Type.ID
}

// dayType is the user's all-day block type «день», created on first use.
func (s *IntegrationTestSuite) dayType(ctx context.Context) int64 {
	types, err := s.Repo().ListPlanBlockTypes(ctx, gateways.UserIDFromContext(ctx))
	require.NoError(s.T(), err)
	for _, t := range types {
		if t.Name == "день" {
			return t.ID
		}
	}
	return s.blockType(ctx, "день", allDaySchedule())
}

// typed gives every block without a type the user's all-day type.
func (s *IntegrationTestSuite) typed(ctx context.Context, blocks ...planning.BlockInput) []planning.BlockInput {
	out := make([]planning.BlockInput, len(blocks))
	for i, b := range blocks {
		if b.TypeID == nil {
			id := s.dayType(ctx)
			b.TypeID = &id
		}
		out[i] = b
	}
	return out
}

// nicosiaAt is a Nicosia wall-clock time days from today.
func nicosiaAt(days, hour, minute int) time.Time {
	loc, err := time.LoadLocation("Asia/Nicosia")
	if err != nil {
		panic(err)
	}
	t := time.Now().In(loc)
	return time.Date(t.Year(), t.Month(), t.Day()+days, hour, minute, 0, 0, loc)
}

func withBounds(b planning.BlockInput, notBefore, notAfter time.Time) planning.BlockInput {
	if !notBefore.IsZero() {
		b.NotBefore = notBefore.Format(time.RFC3339)
	}
	if !notAfter.IsZero() {
		b.NotAfter = notAfter.Format(time.RFC3339)
	}
	return b
}

func withType(b planning.BlockInput, typeID int64) planning.BlockInput {
	b.TypeID = &typeID
	return b
}

// createPlan creates a plan through create_plan; blocks without a type get
// the all-day type.
func (s *IntegrationTestSuite) createPlan(ctx context.Context, focus string, endsAt string, blocks ...planning.BlockInput) planning.PlanResult {
	_, out, err := planning.CreatePlan(ctx, nil, planning.CreatePlanInput{Focus: focus, EndsAt: endsAt, Blocks: s.typed(ctx, blocks...)})
	require.NoError(s.T(), err)
	return out.Plan
}

// seedEndedPlan writes a plan that started at startedAt and ended at endedAt
// straight to the repository, so tests can have plans in the past.
func (s *IntegrationTestSuite) seedEndedPlan(ctx context.Context, focus string, startedAt, endedAt time.Time, blocks ...domain.PlanBlock) *domain.Plan {
	plan := &domain.Plan{UserID: gateways.UserIDFromContext(ctx), Focus: focus, EndsAt: endedAt.UTC(), Blocks: blocks}
	_, err := s.Repo().CreatePlan(ctx, plan, startedAt.UTC())
	require.NoError(s.T(), err)
	return plan
}

func (s *IntegrationTestSuite) listPlans(ctx context.Context) []domain.Plan {
	plans, err := s.Repo().ListPlans(ctx, domain.PlanFilter{UserID: gateways.UserIDFromContext(ctx)})
	require.NoError(s.T(), err)
	return plans
}

func (s *IntegrationTestSuite) planBlocks(ctx context.Context, planID int64) []domain.PlanBlock {
	blocks, err := s.Repo().ListPlanBlocks(ctx, []int64{planID}, gateways.UserIDFromContext(ctx))
	require.NoError(s.T(), err)
	return blocks
}

func (s *IntegrationTestSuite) openPlans(ctx context.Context) []domain.Plan {
	now := time.Now().UTC()
	plans, err := s.Repo().ListPlans(ctx, domain.PlanFilter{UserID: gateways.UserIDFromContext(ctx), OpenAt: &now})
	require.NoError(s.T(), err)
	return plans
}

func blockTitles(blocks []domain.PlanBlock) []string {
	titles := make([]string, len(blocks))
	for i, b := range blocks {
		titles[i] = b.Title
	}
	return titles
}

func resultTitles(blocks []planning.BlockResult) []string {
	titles := make([]string, len(blocks))
	for i, b := range blocks {
		titles[i] = b.Title
	}
	return titles
}

func (s *IntegrationTestSuite) markDone(ctx context.Context, blockID int64) planning.MarkPlanBlockDoneOutput {
	_, out, err := planning.MarkPlanBlockDone(ctx, nil, planning.MarkPlanBlockDoneInput{BlockID: blockID})
	require.NoError(s.T(), err)
	return out
}

func (s *IntegrationTestSuite) activityPoints(ctx context.Context, activityID int64) []domain.ActivityPoint {
	points, err := s.Repo().ListProgress(ctx, domain.ProgressFilter{UserID: gateways.UserIDFromContext(ctx), ActivityID: activityID})
	require.NoError(s.T(), err)
	return points
}

func (s *IntegrationTestSuite) TestCreatePlan() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	talk := s.planActivity(ctx, "Доклад")
	planningActivity := s.planActivity(ctx, "Еженедельное планирование")
	step := s.planStep(ctx, greek, "Разговорный клуб", "repeatable")

	s.Run("creates the plan with blocks in the given order", func() {
		withStep := planBlock(greek, "Клуб", "vital")
		withStep.StepID = &step

		plan := s.createPlan(ctx, "Сдать доклад", inDays(7),
			withStep,
			planBlock(talk, "Слайды", "important"),
			planBlock(greek, "Карточки", "optional"),
			planBlock(planningActivity, "Планирование", "vital"),
		)

		assert.Equal(s.T(), "Сдать доклад", plan.Focus)
		assert.False(s.T(), plan.Expired)
		assert.Equal(s.T(), []string{"Клуб", "Слайды", "Карточки", "Планирование"}, resultTitles(plan.Blocks))
		assert.Equal(s.T(), "Греческий", plan.Blocks[0].ActivityName)
		assert.Equal(s.T(), "Разговорный клуб", plan.Blocks[0].StepName)
		assert.Equal(s.T(), "Доклад", plan.Blocks[1].ActivityName)
		require.NotNil(s.T(), plan.CurrentBlockID)
		assert.Equal(s.T(), plan.Blocks[0].ID, *plan.CurrentBlockID)
		for _, b := range plan.Blocks {
			require.NotNil(s.T(), b.TypeID)
			assert.Equal(s.T(), s.dayType(ctx), *b.TypeID)
			assert.Equal(s.T(), "день", b.TypeName)
			assert.NotEmpty(s.T(), b.StartsAt)
			assert.NotEmpty(s.T(), b.EndsAt)
		}
		assert.Less(s.T(), plan.Blocks[0].StartsAt, plan.Blocks[1].StartsAt)

		stored := s.planBlocks(ctx, plan.ID)
		assert.Equal(s.T(), []string{"Клуб", "Слайды", "Карточки", "Планирование"}, blockTitles(stored))
	})

	s.Run("an open plan is ended now and the new one is the only open plan", func() {
		before := s.openPlans(ctx)
		require.Len(s.T(), before, 1)

		next := s.createPlan(ctx, "Следующая неделя", inDays(14), planBlock(greek, "Карточки", "vital"))

		open := s.openPlans(ctx)
		require.Len(s.T(), open, 1)
		assert.Equal(s.T(), next.ID, open[0].ID)

		ended, err := s.Repo().GetPlan(ctx, before[0].ID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.WithinDuration(s.T(), time.Now(), ended.EndsAt, time.Minute)
	})

	s.Run("a spike block on the planning activity with an idea in spike", func() {
		idea := s.spikeIdea(ctx, "Учить турецкий?")
		spike := planBlock(planningActivity, "Go / no-go турецкий", "important")
		spike.IdeaID = &idea

		plan := s.createPlan(ctx, "Спайк", inDays(7), spike)

		require.Len(s.T(), plan.Blocks, 1)
		require.NotNil(s.T(), plan.Blocks[0].IdeaID)
		assert.Equal(s.T(), idea, *plan.Blocks[0].IdeaID)
	})

	s.Run("a block on a paused activity", func() {
		paused := s.seedActivity(ctx, "Пауза", domain.ProgressTypeHabitProgress, domain.ActivityStatusPaused, time.Now().AddDate(0, 0, -1))

		plan := s.createPlan(ctx, "Влёт", inDays(7), planBlock(paused, "Письмо в банк", "important"))

		require.Len(s.T(), plan.Blocks, 1)
		assert.Equal(s.T(), paused, plan.Blocks[0].ActivityID)
	})

	s.Run("a bounded block returns its bounds and a slot inside them", func() {
		from, to := nicosiaAt(2, 15, 0), nicosiaAt(2, 16, 0)
		plan := s.createPlan(ctx, "Встреча", inDays(7), planBlock(greek, "Первый", "vital"), withBounds(planBlock(talk, "Встреча", "optional"), from, to))

		meeting := plan.Blocks[1]
		assert.Equal(s.T(), from.UTC().Format(time.RFC3339), meeting.NotBefore)
		assert.Equal(s.T(), to.UTC().Format(time.RFC3339), meeting.NotAfter)
		starts, err := time.Parse(time.RFC3339, meeting.StartsAt)
		require.NoError(s.T(), err)
		assert.True(s.T(), starts.Equal(from), "the first slot inside the bounds")
		assert.False(s.T(), meeting.Missed)

		stored := s.planBlocks(ctx, plan.ID)[1]
		require.NotNil(s.T(), stored.NotBefore)
		require.NotNil(s.T(), stored.NotAfter)
		assert.True(s.T(), stored.NotBefore.Equal(from))
		assert.True(s.T(), stored.NotAfter.Equal(to))
	})

	s.Run("fails and writes nothing on invalid input", func() {
		finished := s.seedActivity(ctx, "Завершена", domain.ProgressTypeHabitProgress, domain.ActivityStatusFinished, time.Now().AddDate(0, 0, -1))
		dropped := s.seedActivity(ctx, "Брошена", domain.ProgressTypeHabitProgress, domain.ActivityStatusDropped, time.Now().AddDate(0, 0, -1))
		otherCtx := s.otherUserContext(ctx)
		foreign := s.planActivity(otherCtx, "Чужая")
		talkStep := s.planStep(ctx, talk, "Шаг доклада", "one_time")
		finishedStep := s.planStep(ctx, greek, "Закрытый шаг", "one_time")
		_, _, err := progress.EditStep(ctx, nil, progress.EditStepInput{StepID: finishedStep, Status: util.Ptr("finished")})
		require.NoError(s.T(), err)
		inboxIdea := s.createIdea(ctx, "Входящая", time.Now())
		foreignIdea := s.spikeIdea(otherCtx, "Чужая идея")

		withStep := func(stepID int64) planning.BlockInput {
			b := planBlock(greek, "Блок", "vital")
			b.StepID = &stepID
			return b
		}
		withIdea := func(ideaID int64) planning.BlockInput {
			b := planBlock(greek, "Блок", "vital")
			b.IdeaID = &ideaID
			return b
		}
		good := planBlock(greek, "Хороший", "vital")
		foreignType := s.blockType(otherCtx, "чужой", allDaySchedule())
		evening := s.blockType(ctx, "вечер", domain.PlanBlockSchedule{DurationMinutes: 60, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, WindowStart: "17:00", WindowEnd: "21:00"})

		cases := []struct {
			name   string
			input  planning.CreatePlanInput
			errMsg string
		}{
			{"not_after in the past", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withBounds(good, time.Time{}, time.Now().Add(-time.Hour))}}, "not_after must be in the future"},
			{"not_after not after not_before", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withBounds(good, nicosiaAt(2, 16, 0), nicosiaAt(2, 15, 0))}}, "not_after must be after not_before"},
			{"bounds no slot of the type fits in", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withType(withBounds(good, nicosiaAt(2, 15, 0), nicosiaAt(2, 16, 0)), evening)}}, "fits inside the block's bounds"},
			{"invalid not_before", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{{ActivityID: greek, Title: "B", Priority: "vital", NotBefore: "завтра"}}}, "invalid not_before"},
			{"another user's type", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withType(good, foreignType)}}, "block type"},
			{"empty focus", planning.CreatePlanInput{Focus: " ", EndsAt: inDays(7), Blocks: []planning.BlockInput{good}}, "focus is required"},
			{"ends_at in the past", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(-1), Blocks: []planning.BlockInput{good}}, "ends_at must be in the future"},
			{"no blocks", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7)}, "blocks are required"},
			{"empty title", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{good, planBlock(greek, " ", "vital")}}, "block 2: block title is required"},
			{"unknown priority", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{planBlock(greek, "B", "urgent")}}, "invalid priority"},
			{"another user's activity", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{planBlock(foreign, "B", "vital")}}, "not found"},
			{"finished activity", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{planBlock(finished, "B", "vital")}}, "only an active or paused activity"},
			{"dropped activity", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{planBlock(dropped, "B", "vital")}}, "only an active or paused activity"},
			{"step of another activity", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withStep(talkStep)}}, "step"},
			{"step not active", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withStep(finishedStep)}}, "is not active"},
			{"idea not in spike", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withIdea(inboxIdea)}}, "status spike"},
			{"another user's idea", planning.CreatePlanInput{Focus: "F", EndsAt: inDays(7), Blocks: []planning.BlockInput{withIdea(foreignIdea)}}, "not found"},
		}

		openBefore := s.openPlans(ctx)
		require.Len(s.T(), openBefore, 1)
		countBefore := len(s.listPlans(ctx))

		for _, tc := range cases {
			s.Run(tc.name, func() {
				input := tc.input
				input.Blocks = s.typed(ctx, input.Blocks...)
				_, _, err := planning.CreatePlan(ctx, nil, input)
				require.Error(s.T(), err)
				assert.Contains(s.T(), err.Error(), tc.errMsg)

				assert.Len(s.T(), s.listPlans(ctx), countBefore)
				open := s.openPlans(ctx)
				require.Len(s.T(), open, 1)
				assert.Equal(s.T(), openBefore[0].ID, open[0].ID)
				assert.True(s.T(), openBefore[0].EndsAt.Equal(open[0].EndsAt))
			})
		}
	})
}

func (s *IntegrationTestSuite) TestGetPlan() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	now := time.Now().UTC()

	s.Run("no plans at all fails", func() {
		_, _, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "no plans")
	})

	old := s.seedEndedPlan(ctx, "Прошлая неделя", now.AddDate(0, 0, -14), now.AddDate(0, 0, -7),
		domain.PlanBlock{ActivityID: greek, Title: "Старый блок", Priority: domain.PlanBlockPriorityVital})

	s.Run("no open plan returns the newest one as expired", func() {
		_, out, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), old.ID, out.Plan.ID)
		assert.True(s.T(), out.Plan.Expired)
		assert.Nil(s.T(), out.Plan.CurrentBlockID)
	})

	plan := s.createPlan(ctx, "Неделя", inDays(7),
		planBlock(greek, "Первый", "vital"), planBlock(greek, "Второй", "important"))

	s.Run("no plan_id returns the open plan with the current block", func() {
		s.markDone(ctx, plan.Blocks[0].ID)

		_, out, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), plan.ID, out.Plan.ID)
		assert.False(s.T(), out.Plan.Expired)
		require.NotNil(s.T(), out.Plan.CurrentBlockID)
		assert.Equal(s.T(), plan.Blocks[1].ID, *out.Plan.CurrentBlockID)
	})

	s.Run("by plan_id returns that plan, done blocks have done_at", func() {
		_, out, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{PlanID: &plan.ID})
		require.NoError(s.T(), err)
		require.Len(s.T(), out.Plan.Blocks, 2)
		assert.NotEmpty(s.T(), out.Plan.Blocks[0].DoneAt)
		assert.NotNil(s.T(), out.Plan.Blocks[0].ProgressPointID)
		assert.Empty(s.T(), out.Plan.Blocks[1].DoneAt)

		_, out, err = planning.GetPlan(ctx, nil, planning.GetPlanInput{PlanID: &old.ID})
		require.NoError(s.T(), err)
		assert.True(s.T(), out.Plan.Expired)
		assert.Equal(s.T(), []string{"Старый блок"}, resultTitles(out.Plan.Blocks))
	})

	s.Run("blocks carry their type and slot, the current block has the earliest slot", func() {
		_, out, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		second := out.Plan.Blocks[1]
		assert.Equal(s.T(), "день", second.TypeName)
		require.NotEmpty(s.T(), second.StartsAt)
		starts, err := time.Parse(time.RFC3339, second.StartsAt)
		require.NoError(s.T(), err)
		ends, err := time.Parse(time.RFC3339, second.EndsAt)
		require.NoError(s.T(), err)
		assert.Equal(s.T(), 5*time.Minute, ends.Sub(starts))
		assert.True(s.T(), ends.After(time.Now()))
		assert.Equal(s.T(), second.ID, *out.Plan.CurrentBlockID)
	})

	s.Run("blocks carry created_at: the plan's own at its creation, added ones later", func() {
		_, _, err := planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: s.typed(ctx, planBlock(greek, "Добавленный", "optional"))})
		require.NoError(s.T(), err)

		_, out, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{PlanID: &plan.ID})
		require.NoError(s.T(), err)
		require.Len(s.T(), out.Plan.Blocks, 3)
		assert.Equal(s.T(), out.Plan.CreatedAt, out.Plan.Blocks[0].CreatedAt)
		added, err := time.Parse(time.RFC3339, out.Plan.Blocks[2].CreatedAt)
		require.NoError(s.T(), err)
		assert.WithinDuration(s.T(), time.Now(), added, time.Minute)
	})

	s.Run("unplanned: blocks added more than 6 hours after the plan", func() {
		unplannedCtx := s.otherUserContext(s.otherUserContext(s.otherUserContext(ctx)))
		activity := s.planActivity(unplannedCtx, "Активность")
		userID := gateways.UserIDFromContext(unplannedCtx)
		started := time.Now().UTC().Add(-7 * time.Hour)
		seeded := &domain.Plan{UserID: userID, Focus: "Влёт", EndsAt: time.Now().UTC().AddDate(0, 0, 7),
			Blocks: []domain.PlanBlock{{ActivityID: activity, Title: "Свой", Priority: domain.PlanBlockPriorityVital}}}
		_, err := s.Repo().CreatePlan(unplannedCtx, seeded, started)
		require.NoError(s.T(), err)
		early := &domain.PlanBlock{UserID: userID, PlanID: seeded.ID, Position: 2, ActivityID: activity, Title: "Через 5 часов",
			Priority: domain.PlanBlockPriorityVital, CreatedAt: started.Add(5 * time.Hour)}
		_, err = s.Repo().CreatePlanBlock(unplannedCtx, early)
		require.NoError(s.T(), err)
		_, _, err = planning.AddPlanBlocks(unplannedCtx, nil, planning.AddPlanBlocksInput{Blocks: []planning.BlockInput{planBlock(activity, "Через 7 часов", "vital")}})
		require.NoError(s.T(), err)

		_, out, err := planning.GetPlan(unplannedCtx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		require.Equal(s.T(), []string{"Свой", "Через 5 часов", "Через 7 часов"}, resultTitles(out.Plan.Blocks))
		assert.False(s.T(), out.Plan.Blocks[0].Unplanned)
		assert.False(s.T(), out.Plan.Blocks[1].Unplanned)
		assert.True(s.T(), out.Plan.Blocks[2].Unplanned)
	})

	s.Run("blocks without a type are of the default type: 60 min slots", func() {
		defaultCtx := s.otherUserContext(s.otherUserContext(ctx))
		activity := s.planActivity(defaultCtx, "Активность")
		_, created, err := planning.CreatePlan(defaultCtx, nil, planning.CreatePlanInput{Focus: "По умолчанию", EndsAt: inDays(7),
			Blocks: []planning.BlockInput{planBlock(activity, "A", "optional"), planBlock(activity, "B", "vital")}})
		require.NoError(s.T(), err)

		_, out, err := planning.GetPlan(defaultCtx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		for _, b := range out.Plan.Blocks {
			assert.Nil(s.T(), b.TypeID)
			assert.Equal(s.T(), "default", b.TypeName)
			require.NotEmpty(s.T(), b.StartsAt)
			starts, err := time.Parse(time.RFC3339, b.StartsAt)
			require.NoError(s.T(), err)
			ends, err := time.Parse(time.RFC3339, b.EndsAt)
			require.NoError(s.T(), err)
			assert.Equal(s.T(), time.Hour, ends.Sub(starts))
		}
		require.NotNil(s.T(), out.Plan.CurrentBlockID)
		assert.Contains(s.T(), []int64{created.Plan.Blocks[0].ID, created.Plan.Blocks[1].ID}, *out.Plan.CurrentBlockID)
	})

	s.Run("another user's plan fails", func() {
		otherCtx := s.otherUserContext(ctx)
		_, _, err := planning.GetPlan(otherCtx, nil, planning.GetPlanInput{PlanID: &plan.ID})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "plan not found")

		_, _, err = planning.GetPlan(otherCtx, nil, planning.GetPlanInput{})
		require.Error(s.T(), err)
	})
}

func (s *IntegrationTestSuite) TestListPlans() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	now := time.Now().UTC()

	older := s.seedEndedPlan(ctx, "Две недели назад", now.AddDate(0, 0, -21), now.AddDate(0, 0, -14),
		domain.PlanBlock{ActivityID: greek, Title: "A", Priority: domain.PlanBlockPriorityVital})
	newer := s.seedEndedPlan(ctx, "Неделю назад", now.AddDate(0, 0, -14), now.AddDate(0, 0, -7),
		domain.PlanBlock{ActivityID: greek, Title: "B", Priority: domain.PlanBlockPriorityOptional})
	current := s.createPlan(ctx, "Сейчас", inDays(7),
		planBlock(greek, "V1", "vital"), planBlock(greek, "V2", "vital"), planBlock(greek, "I1", "important"))
	s.markDone(ctx, current.Blocks[0].ID)

	otherCtx := s.otherUserContext(ctx)
	s.createPlan(otherCtx, "Чужой", inDays(7), planBlock(s.planActivity(otherCtx, "Чужая"), "X", "vital"))

	s.Run("newest ends_at first with done / total counts per priority", func() {
		_, out, err := planning.ListPlans(ctx, nil, planning.ListPlansInput{})
		require.NoError(s.T(), err)
		require.Len(s.T(), out.Plans, 3)
		assert.Equal(s.T(), []int64{current.ID, newer.ID, older.ID}, []int64{out.Plans[0].ID, out.Plans[1].ID, out.Plans[2].ID})
		assert.False(s.T(), out.Plans[0].Expired)
		assert.True(s.T(), out.Plans[1].Expired)
		assert.Equal(s.T(), []planning.PriorityCount{
			{Priority: "vital", Done: 1, Total: 2},
			{Priority: "important", Done: 0, Total: 1},
			{Priority: "optional", Done: 0, Total: 0},
		}, out.Plans[0].Blocks)
	})

	s.Run("ends_from / ends_to window", func() {
		_, out, err := planning.ListPlans(ctx, nil, planning.ListPlansInput{
			EndsFrom: now.AddDate(0, 0, -15).Format(time.RFC3339),
			EndsTo:   now.AddDate(0, 0, -1).Format(time.RFC3339),
		})
		require.NoError(s.T(), err)
		require.Len(s.T(), out.Plans, 2)
		assert.Equal(s.T(), newer.ID, out.Plans[0].ID)
		assert.Equal(s.T(), older.ID, out.Plans[1].ID)
	})
}

func (s *IntegrationTestSuite) TestEditPlan() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "A", "vital"), planBlock(greek, "B", "vital"), planBlock(greek, "C", "vital"), planBlock(greek, "D", "vital"))
	ids := map[string]int64{}
	for _, b := range plan.Blocks {
		ids[b.Title] = b.ID
	}

	s.Run("changes only the given fields", func() {
		_, out, err := planning.EditPlan(ctx, nil, planning.EditPlanInput{Focus: util.Ptr("Новый фокус")})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "Новый фокус", out.Plan.Focus)
		assert.Equal(s.T(), plan.EndsAt, out.Plan.EndsAt)

		endsAt := time.Now().UTC().AddDate(0, 0, 10).Truncate(time.Second)
		_, out, err = planning.EditPlan(ctx, nil, planning.EditPlanInput{EndsAt: util.Ptr(endsAt.Format(time.RFC3339))})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "Новый фокус", out.Plan.Focus)
		stored, err := s.Repo().GetPlan(ctx, plan.ID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.True(s.T(), endsAt.Equal(stored.EndsAt))
	})

	s.Run("block_order reorders pending blocks, done blocks keep their places", func() {
		s.markDone(ctx, ids["B"])

		_, out, err := planning.EditPlan(ctx, nil, planning.EditPlanInput{BlockOrder: []int64{ids["D"], ids["A"], ids["C"]}})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), []string{"D", "B", "A", "C"}, resultTitles(out.Plan.Blocks))
		assert.Equal(s.T(), []string{"D", "B", "A", "C"}, blockTitles(s.planBlocks(ctx, plan.ID)))
	})

	otherCtx := s.otherUserContext(ctx)
	foreign := s.createPlan(otherCtx, "Чужой", inDays(7), planBlock(s.planActivity(otherCtx, "Чужая"), "X", "vital"))

	cases := []struct {
		name   string
		input  planning.EditPlanInput
		errMsg string
	}{
		{"no fields", planning.EditPlanInput{}, "at least one"},
		{"ends_at in the past", planning.EditPlanInput{EndsAt: util.Ptr(inDays(-1))}, "ends_at must be in the future"},
		{"block_order missing a pending block", planning.EditPlanInput{BlockOrder: []int64{ids["A"], ids["C"]}}, "all 3 pending blocks"},
		{"block_order with a done block", planning.EditPlanInput{BlockOrder: []int64{ids["A"], ids["B"], ids["C"]}}, "not a pending block"},
		{"block_order with a foreign id", planning.EditPlanInput{BlockOrder: []int64{ids["A"], ids["C"], foreign.Blocks[0].ID}}, "not a pending block"},
	}
	for _, tc := range cases {
		s.Run(tc.name, func() {
			before := s.planBlocks(ctx, plan.ID)
			_, _, err := planning.EditPlan(ctx, nil, tc.input)
			require.Error(s.T(), err)
			assert.Contains(s.T(), err.Error(), tc.errMsg)
			assert.Equal(s.T(), before, s.planBlocks(ctx, plan.ID))
		})
	}

	s.Run("an ended plan fails", func() {
		endedCtx := s.otherUserContext(otherCtx)
		now := time.Now().UTC()
		s.seedEndedPlan(endedCtx, "Прошлый", now.AddDate(0, 0, -7), now.Add(-time.Hour),
			domain.PlanBlock{ActivityID: s.planActivity(endedCtx, "Активность"), Title: "A", Priority: domain.PlanBlockPriorityVital})

		_, _, err := planning.EditPlan(endedCtx, nil, planning.EditPlanInput{Focus: util.Ptr("X")})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "no open plan")
	})
}

func (s *IntegrationTestSuite) TestAddPlanBlocks() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7), planBlock(greek, "A", "vital"))

	s.Run("appended at the end in the given order", func() {
		_, out, err := planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: s.typed(ctx,
			planBlock(greek, "B", "important"), planBlock(greek, "C", "optional"),
		)})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), []string{"A", "B", "C"}, resultTitles(out.Plan.Blocks))
		assert.Equal(s.T(), []string{"A", "B", "C"}, blockTitles(s.planBlocks(ctx, plan.ID)))
	})

	s.Run("an invalid block adds nothing", func() {
		_, _, err := planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: s.typed(ctx,
			planBlock(greek, "D", "vital"), planBlock(greek, "E", "never"),
		)})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "invalid priority")
		assert.Len(s.T(), s.planBlocks(ctx, plan.ID), 3)
	})

	s.Run("another user's type adds nothing", func() {
		foreignType := s.blockType(s.otherUserContext(ctx), "чужой", allDaySchedule())
		_, _, err := planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: []planning.BlockInput{withType(planBlock(greek, "D", "vital"), foreignType)}})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "block type")
		assert.Len(s.T(), s.planBlocks(ctx, plan.ID), 3)
	})

	s.Run("no type_id → the default type", func() {
		_, out, err := planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: []planning.BlockInput{planBlock(greek, "D", "vital")}})
		require.NoError(s.T(), err)
		added := out.Plan.Blocks[len(out.Plan.Blocks)-1]
		assert.Equal(s.T(), "D", added.Title)
		assert.Nil(s.T(), added.TypeID)
		assert.Equal(s.T(), "default", added.TypeName)
		assert.NotEmpty(s.T(), added.StartsAt)
	})

	s.Run("a paused activity is added, a finished one fails", func() {
		paused := s.seedActivity(ctx, "Пауза", domain.ProgressTypeHabitProgress, domain.ActivityStatusPaused, time.Now().AddDate(0, 0, -1))
		finished := s.seedActivity(ctx, "Завершена", domain.ProgressTypeHabitProgress, domain.ActivityStatusFinished, time.Now().AddDate(0, 0, -1))

		_, out, err := planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: s.typed(ctx, planBlock(paused, "Письмо в банк", "important"))})
		require.NoError(s.T(), err)
		added := out.Plan.Blocks[len(out.Plan.Blocks)-1]
		assert.Equal(s.T(), paused, added.ActivityID)

		count := len(s.planBlocks(ctx, plan.ID))
		_, _, err = planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: s.typed(ctx, planBlock(finished, "B", "vital"))})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "only an active or paused activity")
		assert.Len(s.T(), s.planBlocks(ctx, plan.ID), count)
	})

	s.Run("an ended plan fails", func() {
		endedCtx := s.otherUserContext(ctx)
		now := time.Now().UTC()
		activity := s.planActivity(endedCtx, "Активность")
		s.seedEndedPlan(endedCtx, "Прошлый", now.AddDate(0, 0, -7), now.Add(-time.Hour),
			domain.PlanBlock{ActivityID: activity, Title: "A", Priority: domain.PlanBlockPriorityVital})

		_, _, err := planning.AddPlanBlocks(endedCtx, nil, planning.AddPlanBlocksInput{Blocks: s.typed(endedCtx, planBlock(activity, "B", "vital"))})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "no open plan")
	})
}

func (s *IntegrationTestSuite) TestEditPlanBlock() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	talk := s.planActivity(ctx, "Доклад")
	step := s.planStep(ctx, greek, "Клуб", "repeatable")
	talkStep := s.planStep(ctx, talk, "Слайды", "one_time")
	idea := s.spikeIdea(ctx, "Идея")
	inboxIdea := s.createIdea(ctx, "Входящая", time.Now())

	withBoth := planBlock(greek, "Блок", "vital")
	withBoth.StepID = &step
	withBoth.IdeaID = &idea
	plan := s.createPlan(ctx, "Фокус", inDays(7), withBoth, planBlock(greek, "Готовый", "vital"))
	blockID := plan.Blocks[0].ID
	doneID := plan.Blocks[1].ID
	s.markDone(ctx, doneID)

	s.Run("changes only the given fields", func() {
		before := s.planBlocks(ctx, plan.ID)[0]
		time.Sleep(10 * time.Millisecond)

		_, out, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: blockID, Title: util.Ptr("Новый"), Priority: util.Ptr("optional")})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "Новый", out.Block.Title)
		assert.Equal(s.T(), "optional", out.Block.Priority)

		after := s.planBlocks(ctx, plan.ID)[0]
		assert.Equal(s.T(), &step, after.StepID)
		assert.Equal(s.T(), &idea, after.IdeaID)
		assert.True(s.T(), after.UpdatedAt.After(before.UpdatedAt))
	})

	s.Run("clears step_id and idea_id", func() {
		_, out, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: blockID, StepID: util.Ptr(int64(0)), IdeaID: util.Ptr(int64(0))})
		require.NoError(s.T(), err)
		assert.Nil(s.T(), out.Block.StepID)
		assert.Nil(s.T(), out.Block.IdeaID)
		after := s.planBlocks(ctx, plan.ID)[0]
		assert.Nil(s.T(), after.StepID)
		assert.Nil(s.T(), after.IdeaID)
	})

	s.Run("changes the type", func() {
		evening := s.blockType(ctx, "вечер", domain.PlanBlockSchedule{DurationMinutes: 45, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, WindowStart: "18:00", WindowEnd: "21:00"})
		_, out, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: blockID, TypeID: &evening})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "вечер", out.Block.TypeName)
		assert.Equal(s.T(), &evening, s.planBlocks(ctx, plan.ID)[0].TypeID)
	})

	s.Run("sets a type on an untyped block", func() {
		untyped := &domain.PlanBlock{UserID: gateways.UserIDFromContext(ctx), PlanID: plan.ID, Position: 3, ActivityID: greek, Title: "Без типа", Priority: domain.PlanBlockPriorityOptional}
		_, err := s.Repo().CreatePlanBlock(ctx, untyped)
		require.NoError(s.T(), err)

		day := s.dayType(ctx)
		_, out, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: untyped.ID, TypeID: &day})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "день", out.Block.TypeName)
		assert.NotEmpty(s.T(), out.Block.StartsAt)
	})

	s.Run("sets and clears the bounds", func() {
		day := s.dayType(ctx)
		from, to := nicosiaAt(2, 15, 0), nicosiaAt(2, 16, 0)
		_, out, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: blockID, TypeID: &day,
			NotBefore: util.Ptr(from.Format(time.RFC3339)), NotAfter: util.Ptr(to.Format(time.RFC3339))})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), from.UTC().Format(time.RFC3339), out.Block.StartsAt)
		stored := s.planBlocks(ctx, plan.ID)[0]
		require.NotNil(s.T(), stored.NotAfter)
		assert.True(s.T(), stored.NotAfter.Equal(to))

		_, out, err = planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: blockID, NotBefore: util.Ptr(""), NotAfter: util.Ptr("")})
		require.NoError(s.T(), err)
		assert.Empty(s.T(), out.Block.NotBefore)
		assert.Empty(s.T(), out.Block.NotAfter)
		stored = s.planBlocks(ctx, plan.ID)[0]
		assert.Nil(s.T(), stored.NotBefore)
		assert.Nil(s.T(), stored.NotAfter)
	})

	s.Run("moves a missed block to new bounds", func() {
		// A meeting an hour ago, written straight to the repository: the
		// tools only accept not_after in the future.
		missedFrom, missedTo := time.Now().UTC().Add(-2*time.Hour), time.Now().UTC().Add(-time.Hour)
		day := s.dayType(ctx)
		missed := &domain.PlanBlock{UserID: gateways.UserIDFromContext(ctx), PlanID: plan.ID, Position: 10, ActivityID: greek, TypeID: &day,
			Title: "Прошедшая встреча", Priority: domain.PlanBlockPriorityOptional, NotBefore: &missedFrom, NotAfter: &missedTo}
		_, err := s.Repo().CreatePlanBlock(ctx, missed)
		require.NoError(s.T(), err)

		_, got, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		var before planning.BlockResult
		for _, b := range got.Plan.Blocks {
			if b.ID == missed.ID {
				before = b
			}
		}
		assert.True(s.T(), before.Missed)
		assert.NotEqual(s.T(), missed.ID, *got.Plan.CurrentBlockID)

		from, to := nicosiaAt(3, 10, 0), nicosiaAt(3, 11, 0)
		_, out, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: missed.ID,
			NotBefore: util.Ptr(from.Format(time.RFC3339)), NotAfter: util.Ptr(to.Format(time.RFC3339))})
		require.NoError(s.T(), err)
		assert.False(s.T(), out.Block.Missed)
		assert.Equal(s.T(), from.UTC().Format(time.RFC3339), out.Block.StartsAt)
	})

	foreignType := s.blockType(s.otherUserContext(ctx), "чужой", allDaySchedule())
	narrow := s.blockType(ctx, "утро", domain.PlanBlockSchedule{DurationMinutes: 30, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, WindowStart: "07:00", WindowEnd: "08:00"})
	boundedDay := s.dayType(ctx)
	_, _, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: blockID, TypeID: &boundedDay,
		NotBefore: util.Ptr(nicosiaAt(2, 15, 0).Format(time.RFC3339)), NotAfter: util.Ptr(nicosiaAt(2, 16, 0).Format(time.RFC3339))})
	require.NoError(s.T(), err)
	cases := []struct {
		name   string
		input  planning.EditPlanBlockInput
		errMsg string
	}{
		{"a type that doesn't fit the bounds", planning.EditPlanBlockInput{BlockID: blockID, TypeID: &narrow}, "fits inside the block's bounds"},
		{"not_after in the past", planning.EditPlanBlockInput{BlockID: blockID, NotBefore: util.Ptr(""), NotAfter: util.Ptr(time.Now().Add(-time.Hour).Format(time.RFC3339))}, "not_after must be in the future"},
		{"no fields", planning.EditPlanBlockInput{BlockID: blockID}, "at least one"},
		{"another user's type", planning.EditPlanBlockInput{BlockID: blockID, TypeID: &foreignType}, "block type"},
		{"done block", planning.EditPlanBlockInput{BlockID: doneID, Title: util.Ptr("X")}, "already done"},
		{"step of another activity", planning.EditPlanBlockInput{BlockID: blockID, StepID: &talkStep}, "step"},
		{"idea not in spike", planning.EditPlanBlockInput{BlockID: blockID, IdeaID: &inboxIdea}, "status spike"},
	}
	for _, tc := range cases {
		s.Run(tc.name, func() {
			before := s.planBlocks(ctx, plan.ID)
			_, _, err := planning.EditPlanBlock(ctx, nil, tc.input)
			require.Error(s.T(), err)
			assert.Contains(s.T(), err.Error(), tc.errMsg)
			assert.Equal(s.T(), before, s.planBlocks(ctx, plan.ID))
		})
	}

	s.Run("a block of an ended plan fails", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый план", "vital"))

		_, _, err := planning.EditPlanBlock(ctx, nil, planning.EditPlanBlockInput{BlockID: blockID, Title: util.Ptr("X")})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "plan that has ended")
	})
}

func (s *IntegrationTestSuite) TestDeletePlanBlock() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "A", "vital"), planBlock(greek, "B", "vital"), planBlock(greek, "C", "vital"))

	s.Run("removes a pending block", func() {
		_, out, err := planning.DeletePlanBlock(ctx, nil, planning.DeletePlanBlockInput{BlockID: plan.Blocks[1].ID})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), plan.Blocks[1].ID, out.DeletedBlockID)
		assert.Equal(s.T(), []string{"A", "C"}, blockTitles(s.planBlocks(ctx, plan.ID)))
	})

	s.Run("a done block fails", func() {
		s.markDone(ctx, plan.Blocks[0].ID)
		_, _, err := planning.DeletePlanBlock(ctx, nil, planning.DeletePlanBlockInput{BlockID: plan.Blocks[0].ID})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "already done")
		assert.Len(s.T(), s.planBlocks(ctx, plan.ID), 2)
	})

	s.Run("another user's block fails", func() {
		_, _, err := planning.DeletePlanBlock(s.otherUserContext(ctx), nil, planning.DeletePlanBlockInput{BlockID: plan.Blocks[2].ID})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "not found")
		assert.Len(s.T(), s.planBlocks(ctx, plan.ID), 2)
	})

	s.Run("a block of an ended plan fails", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый план", "vital"))
		_, _, err := planning.DeletePlanBlock(ctx, nil, planning.DeletePlanBlockInput{BlockID: plan.Blocks[2].ID})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "plan that has ended")
		assert.Len(s.T(), s.planBlocks(ctx, plan.ID), 2)
	})
}

func (s *IntegrationTestSuite) TestMarkPlanBlockDone() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	talk := s.planActivity(ctx, "Доклад")
	planningActivity := s.planActivity(ctx, "Еженедельное планирование")
	repeatable := s.planStep(ctx, greek, "Клуб", "repeatable")
	oneTime := s.planStep(ctx, talk, "Купить проектор", "one_time")
	idea := s.spikeIdea(ctx, "Учить турецкий?")
	paused := s.seedActivity(ctx, "Свой дом", domain.ProgressTypeProjectProgress, domain.ActivityStatusPaused, time.Now().AddDate(0, 0, -1))

	withRepeatable := planBlock(greek, "Клуб", "vital")
	withRepeatable.StepID = &repeatable
	withOneTime := planBlock(talk, "Проектор", "important")
	withOneTime.StepID = &oneTime
	spike := planBlock(planningActivity, "Спайк турецкий", "important")
	spike.IdeaID = &idea

	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "Карточки", "vital"),
		planBlock(talk, "Слайды", "important"),
		withRepeatable,
		withOneTime,
		spike,
		planBlock(talk, "Репетиция", "optional"),
		planBlock(greek, "Последний", "optional"),
		withOneTime,
		planBlock(paused, "Письмо в банк", "optional"),
	)
	blocks := plan.Blocks

	s.Run("without fields: value +1 and note = title", func() {
		out := s.markDone(ctx, blocks[0].ID)

		assert.Equal(s.T(), 1, out.Progress.Value)
		assert.Equal(s.T(), "Карточки", out.Progress.Note)
		assert.NotEmpty(s.T(), out.Block.DoneAt)
		stored := s.planBlocks(ctx, plan.ID)[0]
		require.NotNil(s.T(), stored.ProgressPointID)
		assert.Equal(s.T(), out.Progress.ID, *stored.ProgressPointID)

		point, err := s.Repo().GetProgress(ctx, out.Progress.ID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), greek, point.ActivityID)
		assert.Equal(s.T(), 1, point.Value)
		assert.Equal(s.T(), "Карточки", point.Note)
	})

	s.Run("with comment and value 2", func() {
		_, out, err := planning.MarkPlanBlockDone(ctx, nil, planning.MarkPlanBlockDoneInput{BlockID: blocks[1].ID, Value: util.Ptr(2), Comment: "Сделал половину"})
		require.NoError(s.T(), err)

		point, err := s.Repo().GetProgress(ctx, out.Progress.ID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), 2, point.Value)
		assert.Equal(s.T(), "Слайды\n\nСделал половину", point.Note)
	})

	s.Run("a repeatable step is executed and stays active", func() {
		out := s.markDone(ctx, blocks[2].ID)
		require.NotNil(s.T(), out.Progress.ExecutedStepID)
		assert.Equal(s.T(), repeatable, *out.Progress.ExecutedStepID)

		step, err := s.Repo().GetStep(ctx, repeatable, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), domain.StepStatusActive, step.Status)
	})

	s.Run("a one_time step is closed by its last pending block", func() {
		out := s.markDone(ctx, blocks[3].ID)
		assert.Nil(s.T(), out.Progress.ExecutedStepID)
		step, err := s.Repo().GetStep(ctx, oneTime, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), domain.StepStatusActive, step.Status)

		out = s.markDone(ctx, blocks[7].ID)
		step, err = s.Repo().GetStep(ctx, oneTime, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), domain.StepStatusFinished, step.Status)
		assert.NotNil(s.T(), step.ClosedAt)
		require.NotNil(s.T(), step.CompletedByProgressPointID)
		assert.Equal(s.T(), out.Progress.ID, *step.CompletedByProgressPointID)
	})

	s.Run("a block on a paused activity: a point, the activity stays paused", func() {
		out := s.markDone(ctx, blocks[8].ID)
		assert.Equal(s.T(), paused, out.Progress.ActivityID)
		assert.Len(s.T(), s.activityPoints(ctx, paused), 1)

		activity, err := s.Repo().GetActivity(ctx, paused, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), domain.ActivityStatusPaused, activity.Status)
	})

	s.Run("a spike appends the same text to the idea", func() {
		_, out, err := planning.MarkPlanBlockDone(ctx, nil, planning.MarkPlanBlockDoneInput{BlockID: blocks[4].ID, Comment: "Нет: не сейчас"})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), planningActivity, out.Progress.ActivityID)

		assert.Equal(s.T(), "Учить турецкий?\n\nСпайк турецкий\n\nНет: не сейчас", s.getIdea(ctx, idea).Body)
	})

	s.Run("any pending block can be marked, not only the current one", func() {
		out := s.markDone(ctx, blocks[6].ID)
		assert.Equal(s.T(), "Последний", out.Block.Title)

		_, got, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		require.NotNil(s.T(), got.Plan.CurrentBlockID)
		assert.Equal(s.T(), blocks[5].ID, *got.Plan.CurrentBlockID)
	})

	s.Run("fails and writes nothing", func() {
		cases := []struct {
			name   string
			input  planning.MarkPlanBlockDoneInput
			errMsg string
		}{
			{"done block", planning.MarkPlanBlockDoneInput{BlockID: blocks[0].ID}, "already done"},
			{"value out of range", planning.MarkPlanBlockDoneInput{BlockID: blocks[5].ID, Value: util.Ptr(3)}, "between -2 and +2"},
		}
		for _, tc := range cases {
			s.Run(tc.name, func() {
				pointsBefore := len(s.activityPoints(ctx, talk)) + len(s.activityPoints(ctx, greek))
				before := s.planBlocks(ctx, plan.ID)

				_, _, err := planning.MarkPlanBlockDone(ctx, nil, tc.input)
				require.Error(s.T(), err)
				assert.Contains(s.T(), err.Error(), tc.errMsg)

				assert.Equal(s.T(), before, s.planBlocks(ctx, plan.ID))
				assert.Equal(s.T(), pointsBefore, len(s.activityPoints(ctx, talk))+len(s.activityPoints(ctx, greek)))
			})
		}
	})

	s.Run("deleting the point makes the block pending again", func() {
		pointID := *s.planBlocks(ctx, plan.ID)[0].ProgressPointID
		_, _, err := progress.DeleteProgressPoint(ctx, nil, progress.DeleteProgressPointInput{ProgressID: pointID})
		require.NoError(s.T(), err)

		stored := s.planBlocks(ctx, plan.ID)[0]
		assert.Nil(s.T(), stored.ProgressPointID)
		assert.Nil(s.T(), stored.DoneAt)

		_, got, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), blocks[0].ID, *got.Plan.CurrentBlockID)
	})

	s.Run("a block of an ended plan fails", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый план", "vital"))
		pointsBefore := len(s.activityPoints(ctx, talk))

		_, _, err := planning.MarkPlanBlockDone(ctx, nil, planning.MarkPlanBlockDoneInput{BlockID: blocks[5].ID})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "plan that has ended")
		assert.Len(s.T(), s.activityPoints(ctx, talk), pointsBefore)
	})
}

func (s *IntegrationTestSuite) TestDeletePlan() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	previous := s.createPlan(ctx, "Прошлый", inDays(3), planBlock(greek, "A", "vital"))
	plan := s.createPlan(ctx, "Текущий", inDays(7), planBlock(greek, "B", "vital"), planBlock(greek, "C", "vital"))
	done := s.markDone(ctx, plan.Blocks[0].ID)

	s.Run("another user's plan fails", func() {
		_, _, err := planning.DeletePlan(s.otherUserContext(ctx), nil, planning.DeletePlanInput{PlanID: plan.ID})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "plan not found")
		assert.Len(s.T(), s.planBlocks(ctx, plan.ID), 2)
	})

	s.Run("deletes the plan and its blocks, their points stay", func() {
		_, out, err := planning.DeletePlan(ctx, nil, planning.DeletePlanInput{PlanID: plan.ID})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), plan.ID, out.DeletedPlanID)

		stored, err := s.Repo().GetPlan(ctx, plan.ID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Nil(s.T(), stored)
		assert.Empty(s.T(), s.planBlocks(ctx, plan.ID))

		point, err := s.Repo().GetProgress(ctx, done.Progress.ID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.NotNil(s.T(), point)
	})

	s.Run("deleting the open plan doesn't reopen the previous one", func() {
		assert.Empty(s.T(), s.openPlans(ctx))

		_, got, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), previous.ID, got.Plan.ID)
		assert.True(s.T(), got.Plan.Expired)
	})
}

func (s *IntegrationTestSuite) TestPlanBlockTypes_CreateAndList() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	limit := 3
	quick := s.blockType(ctx, "quick", domain.PlanBlockSchedule{DurationMinutes: 15, Weekdays: []int{5, 1, 3, 1}, WindowStart: "8:00", WindowEnd: "09:00", MaxPerDay: &limit})
	work := s.blockType(ctx, "work", domain.PlanBlockSchedule{DurationMinutes: 60, Weekdays: []int{1, 2, 3, 4, 5}, WindowStart: "14:00", WindowEnd: "18:00"})
	early := s.blockType(ctx, "zz early", domain.PlanBlockSchedule{DurationMinutes: 30, Weekdays: []int{6}, WindowStart: "06:00", WindowEnd: "07:00"})
	s.blockType(s.otherUserContext(ctx), "чужой", allDaySchedule())

	s.createPlan(ctx, "Фокус", inDays(7),
		withType(planBlock(greek, "A", "vital"), work), withType(planBlock(greek, "B", "vital"), work), withType(planBlock(greek, "C", "vital"), quick))

	_, out, err := planning.ListPlanBlockTypes(ctx, nil, planning.ListPlanBlockTypesInput{})
	require.NoError(s.T(), err)
	require.Len(s.T(), out.Types, 3)
	assert.Equal(s.T(), []int64{early, quick, work}, []int64{out.Types[0].ID, out.Types[1].ID, out.Types[2].ID})
	assert.Equal(s.T(), 0, out.Types[0].PendingBlocks)
	assert.Equal(s.T(), 1, out.Types[1].PendingBlocks)
	assert.Equal(s.T(), 2, out.Types[2].PendingBlocks)

	stored := out.Types[1].Schedule
	assert.Equal(s.T(), []int{1, 3, 5}, stored.Weekdays)
	assert.Equal(s.T(), "08:00", stored.WindowStart)
	require.NotNil(s.T(), stored.MaxPerDay)
	assert.Equal(s.T(), 3, *stored.MaxPerDay)
	assert.Nil(s.T(), out.Types[2].Schedule.MaxPerDay)
}

func (s *IntegrationTestSuite) TestPlanBlockTypes_Validation() {
	ctx := s.Context()
	s.blockType(ctx, "work", allDaySchedule())
	zero := 0
	sched := func(change func(*domain.PlanBlockSchedule)) domain.PlanBlockSchedule {
		sc := allDaySchedule()
		change(&sc)
		return sc
	}

	cases := []struct {
		name     string
		typeName string
		schedule domain.PlanBlockSchedule
		errMsg   string
	}{
		{"empty name", " ", allDaySchedule(), "name is required"},
		{"duplicate name", "work", allDaySchedule(), "already exists"},
		{"the built-in default name", "Default", allDaySchedule(), "built-in type"},
		{"duration below 5", "x", sched(func(sc *domain.PlanBlockSchedule) { sc.DurationMinutes = 4 }), "duration_minutes"},
		{"duration above 480", "x", sched(func(sc *domain.PlanBlockSchedule) { sc.DurationMinutes = 481 }), "duration_minutes"},
		{"no weekdays", "x", sched(func(sc *domain.PlanBlockSchedule) { sc.Weekdays = nil }), "weekdays are required"},
		{"weekday outside 1-7", "x", sched(func(sc *domain.PlanBlockSchedule) { sc.Weekdays = []int{0} }), "invalid weekday"},
		{"bad time", "x", sched(func(sc *domain.PlanBlockSchedule) { sc.WindowStart = "25:00" }), "window_start"},
		{"start not before end", "x", sched(func(sc *domain.PlanBlockSchedule) { sc.WindowStart, sc.WindowEnd = "18:00", "18:00" }), "after window_start"},
		{"window shorter than one block", "x", sched(func(sc *domain.PlanBlockSchedule) {
			sc.DurationMinutes, sc.WindowStart, sc.WindowEnd = 60, "18:00", "18:30"
		}), "shorter than one block"},
		{"limit 0", "x", sched(func(sc *domain.PlanBlockSchedule) { sc.MaxPerDay = &zero }), "max_per_day"},
	}
	for _, tc := range cases {
		s.Run(tc.name, func() {
			_, _, err := planning.CreatePlanBlockType(ctx, nil, planning.CreatePlanBlockTypeInput{Name: tc.typeName, Schedule: tc.schedule})
			require.Error(s.T(), err)
			assert.Contains(s.T(), err.Error(), tc.errMsg)
			types, err := s.Repo().ListPlanBlockTypes(ctx, gateways.UserIDFromContext(ctx))
			require.NoError(s.T(), err)
			assert.Len(s.T(), types, 1)
		})
	}
}

func (s *IntegrationTestSuite) TestPlanBlockTypes_Edit() {
	ctx := s.Context()
	limit := 2
	sc := allDaySchedule()
	sc.MaxPerDay = &limit
	typeID := s.blockType(ctx, "quick", sc)
	s.blockType(ctx, "work", allDaySchedule())
	stored := func() domain.PlanBlockType {
		types, err := s.Repo().ListPlanBlockTypes(ctx, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		for _, t := range types {
			if t.ID == typeID {
				return t
			}
		}
		s.T().Fatal("type not found")
		return domain.PlanBlockType{}
	}

	s.Run("name only keeps the schedule", func() {
		_, out, err := planning.EditPlanBlockType(ctx, nil, planning.EditPlanBlockTypeInput{TypeID: typeID, Name: util.Ptr("быстрые")})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "быстрые", out.Type.Name)
		assert.Equal(s.T(), sc, stored().Schedule)
	})

	s.Run("a schedule without max_per_day replaces it and clears the limit", func() {
		next := domain.PlanBlockSchedule{DurationMinutes: 15, Weekdays: []int{2, 5, 6, 7}, WindowStart: "18:00", WindowEnd: "21:00"}
		_, _, err := planning.EditPlanBlockType(ctx, nil, planning.EditPlanBlockTypeInput{TypeID: typeID, Schedule: &next})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), "быстрые", stored().Name)
		assert.Equal(s.T(), next, stored().Schedule)
	})

	cases := []struct {
		name   string
		ctx    context.Context
		input  planning.EditPlanBlockTypeInput
		errMsg string
	}{
		{"no fields", ctx, planning.EditPlanBlockTypeInput{TypeID: typeID}, "at least one"},
		{"duplicate name", ctx, planning.EditPlanBlockTypeInput{TypeID: typeID, Name: util.Ptr("work")}, "already exists"},
		{"the built-in default name", ctx, planning.EditPlanBlockTypeInput{TypeID: typeID, Name: util.Ptr("default")}, "built-in type"},
		{"invalid schedule", ctx, planning.EditPlanBlockTypeInput{TypeID: typeID, Schedule: &domain.PlanBlockSchedule{DurationMinutes: 15}}, "weekdays are required"},
		{"another user's type", s.otherUserContext(ctx), planning.EditPlanBlockTypeInput{TypeID: typeID, Name: util.Ptr("X")}, "not found"},
	}
	for _, tc := range cases {
		s.Run(tc.name, func() {
			before := stored()
			_, _, err := planning.EditPlanBlockType(tc.ctx, nil, tc.input)
			require.Error(s.T(), err)
			assert.Contains(s.T(), err.Error(), tc.errMsg)
			assert.Equal(s.T(), before, stored())
		})
	}
}

func (s *IntegrationTestSuite) TestPlanBlockTypes_Delete() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	used := s.blockType(ctx, "used", allDaySchedule())
	old := s.blockType(ctx, "old", allDaySchedule())
	now := time.Now().UTC()

	ended := s.seedEndedPlan(ctx, "Прошлый", now.AddDate(0, 0, -14), now.AddDate(0, 0, -7),
		domain.PlanBlock{ActivityID: greek, Title: "Старый", Priority: domain.PlanBlockPriorityVital, TypeID: &old})
	open := s.createPlan(ctx, "Текущий", inDays(7), withType(planBlock(greek, "A", "vital"), used))

	s.Run("a type with pending blocks of the open plan fails", func() {
		_, _, err := planning.DeletePlanBlockType(ctx, nil, planning.DeletePlanBlockTypeInput{TypeID: used})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "has 1 pending blocks")
		assert.Equal(s.T(), &used, s.planBlocks(ctx, open.ID)[0].TypeID)
	})

	s.Run("another user's type fails", func() {
		_, _, err := planning.DeletePlanBlockType(s.otherUserContext(ctx), nil, planning.DeletePlanBlockTypeInput{TypeID: old})
		require.Error(s.T(), err)
		assert.Contains(s.T(), err.Error(), "not found")
	})

	s.Run("blocks of ended plans become untyped", func() {
		_, out, err := planning.DeletePlanBlockType(ctx, nil, planning.DeletePlanBlockTypeInput{TypeID: old})
		require.NoError(s.T(), err)
		assert.Equal(s.T(), old, out.DeletedTypeID)
		assert.Nil(s.T(), s.planBlocks(ctx, ended.ID)[0].TypeID)

		_, list, err := planning.ListPlanBlockTypes(ctx, nil, planning.ListPlanBlockTypesInput{})
		require.NoError(s.T(), err)
		require.Len(s.T(), list.Types, 1)
		assert.Equal(s.T(), used, list.Types[0].ID)
	})
}
