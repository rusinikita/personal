package tests

// Covers GET /web/plan/eink, GET /web/plan and its done / skip forms from
// docs/functions/planning-spec.md.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/achievements"
	"personal/action/planning"
	"personal/domain"
	"personal/gateways"
)

// planRouter serves the plan routes for the user of ctx; withUser false
// leaves the request without a user, like the unauthenticated e-ink page.
func (s *IntegrationTestSuite) planRouter(ctx context.Context, withUser bool) *gin.Engine {
	userID := gateways.UserIDFromContext(ctx)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		reqCtx := gateways.WithDB(c.Request.Context(), s.Repo())
		if withUser {
			reqCtx = gateways.WithUserID(reqCtx, userID)
		}
		c.Request = c.Request.WithContext(reqCtx)
		c.Next()
	})
	r.GET("/web/plan", planning.PlanWebHandler)
	r.POST("/web/plan/blocks/:id/done", planning.PlanBlockDoneWebHandler)
	r.POST("/web/plan/blocks/:id/skip", planning.PlanBlockSkipWebHandler)
	r.GET("/web/plan/eink", planning.EinkWebHandler)
	return r
}

func serve(r *gin.Engine, method, target string, form url.Values) *httptest.ResponseRecorder {
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// planDay is «вс 06.12» for t in Asia/Nicosia, as the plan pages show it.
func (s *IntegrationTestSuite) planDay(t time.Time) string {
	loc, err := time.LoadLocation("Asia/Nicosia")
	require.NoError(s.T(), err)
	t = t.In(loc)
	return [...]string{"вс", "пн", "вт", "ср", "чт", "пт", "сб"}[t.Weekday()] + " " + t.Format("02.01")
}

// einkContext is the default user the unauthenticated e-ink page falls back to.
func (s *IntegrationTestSuite) einkContext() context.Context {
	ctx := gateways.WithUserID(s.Context(), 1)
	require.NoError(s.T(), s.dbMaintainer.TruncateUserData(context.Background(), 1))
	s.T().Cleanup(func() {
		require.NoError(s.T(), s.dbMaintainer.TruncateUserData(context.Background(), 1))
	})
	return ctx
}

func (s *IntegrationTestSuite) TestPlanEinkWeb() {
	ctx := s.einkContext()
	r := s.planRouter(ctx, false)
	greek := s.planActivity(ctx, "Греческий")
	step := s.planStep(ctx, greek, "Разговорный клуб", "repeatable")
	now := time.Now().UTC()

	s.Run("no plans", func() {
		w := serve(r, http.MethodGet, "/web/plan/eink", nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		assert.Contains(s.T(), w.Body.String(), "Плана нет")
	})

	s.Run("an expired plan shows the undone vital and important blocks", func() {
		ended := now.Add(-time.Hour)
		s.seedEndedPlan(ctx, "Прошлый фокус", now.AddDate(0, 0, -7), ended,
			domain.PlanBlock{ActivityID: greek, Title: "Несделанный важный", Priority: domain.PlanBlockPriorityVital},
			domain.PlanBlock{ActivityID: greek, Title: "Несделанный опциональный", Priority: domain.PlanBlockPriorityOptional},
		)

		html := serve(r, http.MethodGet, "/web/plan/eink", nil).Body.String()
		assert.Contains(s.T(), html, "План истёк "+s.planDay(ended)+" — подведи итоги и запланируй")
		assert.Contains(s.T(), html, "Прошлый фокус")
		assert.Contains(s.T(), html, "Несделанный важный · vital")
		assert.NotContains(s.T(), html, "Несделанный опциональный")
	})

	withStep := planBlock(greek, "Клуб", "vital")
	withStep.StepID = &step
	endsAt := now.AddDate(0, 0, 7).Truncate(time.Second)
	plan := s.createPlan(ctx, "Сдать доклад", endsAt.Format(time.RFC3339),
		planBlock(greek, "Карточки", "vital"),
		withStep,
		planBlock(greek, "Слайды", "important"),
		planBlock(greek, "Репетиция", "important"),
		planBlock(greek, "Зал", "optional"),
		planBlock(greek, "Пятый в очереди", "optional"),
	)

	s.Run("shows the focus, the current block, the next 3 and the blocks left", func() {
		s.markDone(ctx, plan.Blocks[0].ID)

		w := serve(r, http.MethodGet, "/web/plan/eink", nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, "Сдать доклад")
		assert.Contains(s.T(), html, "до "+s.planDay(endsAt))
		assert.Contains(s.T(), html, `<div class="current-title">Клуб</div>`)
		assert.Contains(s.T(), html, "Греческий · Разговорный клуб · vital")
		assert.Contains(s.T(), html, "<li>Слайды · important</li>")
		assert.Contains(s.T(), html, "<li>Репетиция · important</li>")
		assert.Contains(s.T(), html, "<li>Зал · optional</li>")
		assert.NotContains(s.T(), html, "Пятый в очереди")
		assert.NotContains(s.T(), html, "Карточки")
		assert.Contains(s.T(), html, "vital: осталось 1 из 2")
		assert.Contains(s.T(), html, "important: осталось 2 из 2")
	})

	s.Run("all blocks done", func() {
		for _, b := range plan.Blocks[1:] {
			s.markDone(ctx, b.ID)
		}

		html := serve(r, http.MethodGet, "/web/plan/eink", nil).Body.String()
		assert.Contains(s.T(), html, "Все блоки сделаны")
		assert.Contains(s.T(), html, "vital: осталось 0 из 2")
	})
}

func (s *IntegrationTestSuite) TestPlanWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx, true)
	greek := s.planActivity(ctx, "Греческий")
	talk := s.planActivity(ctx, "Доклад")
	gym := s.planActivity(ctx, "Зал")
	idea := s.spikeIdea(ctx, "Учить турецкий?\nподробности")
	spike := planBlock(talk, "Спайк", "important")
	spike.IdeaID = &idea

	s.Run("no plans", func() {
		w := serve(r, http.MethodGet, "/web/plan", nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		assert.Contains(s.T(), w.Body.String(), "Плана нет")
	})

	plan := s.createPlan(ctx, "Сдать доклад", inDays(7),
		planBlock(greek, "Карточки", "vital"),
		spike,
		planBlock(talk, "Слайды", "important"),
	)

	_, _, err := achievements.CreateAchievement(ctx, nil, achievements.CreateAchievementInput{
		Name: "Греческий 30 раз", AchievementType: "activity_occurrence_count", TargetValue: 30, ActivityID: &greek,
	})
	require.NoError(s.T(), err)
	_, _, err = achievements.CreateAchievement(ctx, nil, achievements.CreateAchievementInput{
		Name: "Зал 50 раз", AchievementType: "activity_occurrence_count", TargetValue: 50, ActivityID: &gym,
	})
	require.NoError(s.T(), err)

	s.Run("shows the focus, the current block with its actions, the queue and done blocks", func() {
		s.markDone(ctx, plan.Blocks[0].ID)

		w := serve(r, http.MethodGet, "/web/plan", nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, "<h2>Сдать доклад</h2>")
		current := plan.Blocks[1].ID
		assert.Contains(s.T(), html, "<header><strong>Спайк</strong></header>")
		assert.Contains(s.T(), html, "Доклад · important")
		assert.Contains(s.T(), html, "Идея: Учить турецкий?")
		assert.Contains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/done"><button type="submit">Выполнено</button>`, current))
		assert.Contains(s.T(), html, "<summary>С комментарием</summary>")
		assert.Contains(s.T(), html, `<option value="1" selected>`)
		assert.Contains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/skip"`, current))
		assert.Contains(s.T(), html, "Пропустить")
		assert.Contains(s.T(), html, "Слайды")
		assert.Contains(s.T(), html, "<h3>Сделано</h3>")
		assert.Contains(s.T(), html, "Карточки")
		assert.Contains(s.T(), html, s.planDay(time.Now()))
	})

	s.Run("achievement tiles only for the plan's activities", func() {
		html := serve(r, http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "Греческий 30 раз")
		assert.NotContains(s.T(), html, "Зал 50 раз")
	})

	s.Run("no skip on the last pending block", func() {
		s.markDone(ctx, plan.Blocks[1].ID)

		html := serve(r, http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "<header><strong>Слайды</strong></header>")
		assert.NotContains(s.T(), html, "Пропустить")
	})

	s.Run("the idea form posts to /web/ideas, no diary form without diary_activity_id", func() {
		html := serve(r, http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, `<form method="POST" action="/web/ideas">`)
		assert.Contains(s.T(), html, `<input type="hidden" name="return_to" value="/web/plan">`)
		assert.NotContains(s.T(), html, "<h3>Дневник</h3>")
	})

	s.Run("the diary form posts to the diary_activity_id activity", func() {
		s.createProfileUser(ctx)
		diary := s.planActivity(ctx, "Дневник и заметки")
		s.setProfileSettings(ctx, map[string]any{"diary_activity_id": diary})

		html := serve(r, http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "<h3>Дневник</h3>")
		assert.Contains(s.T(), html, fmt.Sprintf(`<form method="POST" action="/web/progress/browse/%d/points">`, diary))
		assert.Contains(s.T(), html, `<input type="hidden" name="value" value="1">`)
	})

	s.Run("another user's plan not shown", func() {
		otherCtx := s.otherUserContext(ctx)
		html := serve(s.planRouter(otherCtx, true), http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "Плана нет")
		assert.NotContains(s.T(), html, "Сдать доклад")
	})

	s.Run("an expired plan shows the banner and no block buttons", func() {
		expiredCtx := s.otherUserContext(s.otherUserContext(ctx))
		now := time.Now().UTC()
		s.seedEndedPlan(expiredCtx, "Прошлый фокус", now.AddDate(0, 0, -7), now.Add(-time.Hour),
			domain.PlanBlock{ActivityID: s.planActivity(expiredCtx, "Активность"), Title: "Несделанный", Priority: domain.PlanBlockPriorityVital})

		html := serve(s.planRouter(expiredCtx, true), http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "План истёк — подведи итоги и запланируй")
		assert.Contains(s.T(), html, "Несделанный")
		assert.NotContains(s.T(), html, "/web/plan/blocks/")
		assert.NotContains(s.T(), html, "Пропустить")
	})
}

func (s *IntegrationTestSuite) TestPlanBlockDoneWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx, true)
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "Карточки", "vital"), planBlock(greek, "Клуб", "vital"), planBlock(greek, "Зал", "optional"))
	donePath := func(id int64) string { return fmt.Sprintf("/web/plan/blocks/%d/done", id) }

	s.Run("empty form: point +1 with note = title", func() {
		w := serve(r, http.MethodPost, donePath(plan.Blocks[0].ID), url.Values{})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), "/web/plan", w.Header().Get("Location"))

		block := s.planBlocks(ctx, plan.ID)[0]
		require.NotNil(s.T(), block.ProgressPointID)
		point, err := s.Repo().GetProgress(ctx, *block.ProgressPointID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), 1, point.Value)
		assert.Equal(s.T(), "Карточки", point.Note)
	})

	s.Run("comment and value are saved", func() {
		w := serve(r, http.MethodPost, donePath(plan.Blocks[1].ID), url.Values{"comment": {"Говорил 20 минут"}, "value": {"2"}})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)

		block := s.planBlocks(ctx, plan.ID)[1]
		require.NotNil(s.T(), block.ProgressPointID)
		point, err := s.Repo().GetProgress(ctx, *block.ProgressPointID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), 2, point.Value)
		assert.Equal(s.T(), "Клуб\n\nГоворил 20 минут", point.Note)
	})

	s.Run("a done block re-renders with an error and writes nothing", func() {
		points := len(s.activityPoints(ctx, greek))
		w := serve(r, http.MethodPost, donePath(plan.Blocks[0].ID), url.Values{})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "already done")
		assert.Len(s.T(), s.activityPoints(ctx, greek), points)
	})

	s.Run("unknown or another user's block is 404", func() {
		assert.Equal(s.T(), http.StatusNotFound, serve(r, http.MethodPost, donePath(0), url.Values{}).Code)
		assert.Equal(s.T(), http.StatusNotFound, serve(r, http.MethodPost, "/web/plan/blocks/abc/done", url.Values{}).Code)

		other := s.planRouter(s.otherUserContext(ctx), true)
		assert.Equal(s.T(), http.StatusNotFound, serve(other, http.MethodPost, donePath(plan.Blocks[2].ID), url.Values{}).Code)
		assert.Nil(s.T(), s.planBlocks(ctx, plan.ID)[2].ProgressPointID)
	})

	s.Run("an ended plan re-renders with an error and writes nothing", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый", "vital"))
		points := len(s.activityPoints(ctx, greek))

		w := serve(r, http.MethodPost, donePath(plan.Blocks[2].ID), url.Values{})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "plan that has ended")
		assert.Len(s.T(), s.activityPoints(ctx, greek), points)
		assert.Nil(s.T(), s.planBlocks(ctx, plan.ID)[2].ProgressPointID)
	})
}

func (s *IntegrationTestSuite) TestPlanBlockSkipWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx, true)
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "A", "vital"), planBlock(greek, "B", "vital"), planBlock(greek, "C", "vital"), planBlock(greek, "D", "vital"))
	ids := map[string]int64{}
	for _, b := range plan.Blocks {
		ids[b.Title] = b.ID
	}
	skipPath := func(id int64) string { return fmt.Sprintf("/web/plan/blocks/%d/skip", id) }

	s.Run("swaps with the next pending block, skipping done blocks between them", func() {
		s.markDone(ctx, ids["B"])

		w := serve(r, http.MethodPost, skipPath(ids["A"]), url.Values{})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), "/web/plan", w.Header().Get("Location"))
		assert.Equal(s.T(), []string{"C", "B", "A", "D"}, blockTitles(s.planBlocks(ctx, plan.ID)))
	})

	s.Run("the last pending block re-renders with an error and changes nothing", func() {
		w := serve(r, http.MethodPost, skipPath(ids["D"]), url.Values{})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "last pending block")
		assert.Equal(s.T(), []string{"C", "B", "A", "D"}, blockTitles(s.planBlocks(ctx, plan.ID)))
	})

	s.Run("unknown or another user's block is 404", func() {
		assert.Equal(s.T(), http.StatusNotFound, serve(r, http.MethodPost, skipPath(0), url.Values{}).Code)

		other := s.planRouter(s.otherUserContext(ctx), true)
		assert.Equal(s.T(), http.StatusNotFound, serve(other, http.MethodPost, skipPath(ids["C"]), url.Values{}).Code)
		assert.Equal(s.T(), []string{"C", "B", "A", "D"}, blockTitles(s.planBlocks(ctx, plan.ID)))
	})

	s.Run("an ended plan re-renders with an error and changes nothing", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый", "vital"))

		w := serve(r, http.MethodPost, skipPath(ids["C"]), url.Values{})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "plan that has ended")
		assert.Equal(s.T(), []string{"C", "B", "A", "D"}, blockTitles(s.planBlocks(ctx, plan.ID)))
	})

}
