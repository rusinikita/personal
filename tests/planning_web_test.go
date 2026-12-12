package tests

// Covers GET /web/plan/eink, GET /web/plan and its done / raise forms, the
// calendar's done link and block page, and the block types page from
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
	"personal/action/auth"
	"personal/action/planning"
	"personal/domain"
	"personal/gateways"
)

// planRouter serves the tablet plan routes for the user of ctx.
func (s *IntegrationTestSuite) planRouter(ctx context.Context) *gin.Engine {
	userID := gateways.UserIDFromContext(ctx)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		reqCtx := gateways.WithDB(c.Request.Context(), s.Repo())
		reqCtx = gateways.WithUserID(reqCtx, userID)
		c.Request = c.Request.WithContext(reqCtx)
		c.Next()
	})
	r.GET("/web/plan", planning.PlanWebHandler)
	r.POST("/web/plan/blocks/:id/done", planning.PlanBlockDoneWebHandler)
	r.GET("/web/plan/blocks/:id/done", planning.PlanBlockDoneLinkWebHandler)
	r.GET("/web/plan/blocks/:id", planning.PlanBlockPageWebHandler)
	r.POST("/web/plan/blocks/:id/raise", planning.PlanBlockRaiseWebHandler)
	r.GET("/web/plan/types", planning.PlanTypesWebHandler)
	r.POST("/web/plan/types", planning.CreatePlanTypeWebHandler)
	r.POST("/web/plan/types/:id", planning.SavePlanTypeWebHandler)
	r.POST("/web/plan/types/:id/delete", planning.DeletePlanTypeWebHandler)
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

// planSlot is «пн 07.12, 18:00–18:45» for a block of get_plan, as the plan
// pages show its slot.
func (s *IntegrationTestSuite) planSlot(b planning.BlockResult) string {
	require.NotEmpty(s.T(), b.StartsAt)
	starts, err := time.Parse(time.RFC3339, b.StartsAt)
	require.NoError(s.T(), err)
	ends, err := time.Parse(time.RFC3339, b.EndsAt)
	require.NoError(s.T(), err)
	loc, err := time.LoadLocation("Asia/Nicosia")
	require.NoError(s.T(), err)
	return s.planDay(starts) + ", " + starts.In(loc).Format("15:04") + "–" + ends.In(loc).Format("15:04")
}

// shownBlocks are the blocks of the open plan as get_plan returns them now.
func (s *IntegrationTestSuite) shownBlocks(ctx context.Context) map[string]planning.BlockResult {
	_, out, err := planning.GetPlan(ctx, nil, planning.GetPlanInput{})
	require.NoError(s.T(), err)
	blocks := map[string]planning.BlockResult{}
	for _, b := range out.Plan.Blocks {
		blocks[b.Title] = b
	}
	return blocks
}

func (s *IntegrationTestSuite) TestPlanEinkWeb() {
	ctx := s.Context()
	r := s.screenRouter()
	eink := "/web/plan/eink?key=" + s.screenKey(ctx)
	greek := s.planActivity(ctx, "Греческий")
	step := s.planStep(ctx, greek, "Разговорный клуб", "repeatable")
	now := time.Now().UTC()

	s.Run("no plans", func() {
		w := serve(r, http.MethodGet, eink, nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		assert.Contains(s.T(), w.Body.String(), "Плана нет")
	})

	s.Run("an expired plan shows the undone vital and important blocks", func() {
		ended := now.Add(-time.Hour)
		s.seedEndedPlan(ctx, "Прошлый фокус", now.AddDate(0, 0, -7), ended,
			domain.PlanBlock{ActivityID: greek, Title: "Несделанный важный", Priority: domain.PlanBlockPriorityVital},
			domain.PlanBlock{ActivityID: greek, Title: "Несделанный опциональный", Priority: domain.PlanBlockPriorityOptional},
		)

		html := serve(r, http.MethodGet, eink, nil).Body.String()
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

		w := serve(r, http.MethodGet, eink, nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, "Сдать доклад")
		assert.Contains(s.T(), html, "до "+s.planDay(endsAt))
		assert.Contains(s.T(), html, `<div class="current-title">Клуб</div>`)
		assert.Contains(s.T(), html, "Греческий · Разговорный клуб · vital")
		shown := s.shownBlocks(ctx)
		assert.Contains(s.T(), html, `<div class="meta">Тип: день · `+s.planSlot(shown["Клуб"])+`</div>`, "the current block's type and slot")
		assert.Contains(s.T(), html, "<li>"+s.planSlot(shown["Слайды"])+" · Слайды · important</li>")
		assert.Contains(s.T(), html, "<li>"+s.planSlot(shown["Репетиция"])+" · Репетиция · important</li>")
		assert.Contains(s.T(), html, "<li>"+s.planSlot(shown["Зал"])+" · Зал · optional</li>")
		assert.NotContains(s.T(), html, "Пятый в очереди")
		assert.NotContains(s.T(), html, "Карточки")
		assert.Contains(s.T(), html, "vital: осталось 1 из 2")
		assert.Contains(s.T(), html, "important: осталось 2 из 2")
	})

	s.Run("all blocks done", func() {
		for _, b := range plan.Blocks[1:] {
			s.markDone(ctx, b.ID)
		}

		html := serve(r, http.MethodGet, eink, nil).Body.String()
		assert.Contains(s.T(), html, "Все блоки сделаны")
		assert.Contains(s.T(), html, "vital: осталось 0 из 2")
	})
}

func (s *IntegrationTestSuite) TestPlanWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx)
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

	gymType := s.blockType(ctx, "зал", allDaySchedule())
	closed := s.blockType(ctx, "закрыт", closedSchedule())
	plan := s.createPlan(ctx, "Сдать доклад", inDays(7),
		planBlock(greek, "Карточки", "vital"),
		spike,
		planBlock(talk, "Слайды", "important"),
		withType(planBlock(greek, "Присед", "optional"), gymType),
		withType(planBlock(greek, "Закрыт 1", "optional"), closed),
		withType(planBlock(greek, "Закрыт 2", "optional"), closed),
	)
	untyped := &domain.PlanBlock{UserID: gateways.UserIDFromContext(ctx), PlanID: plan.ID, Position: 7, ActivityID: greek, Title: "Старый блок", Priority: domain.PlanBlockPriorityOptional}
	_, err := s.Repo().CreatePlanBlock(ctx, untyped)
	require.NoError(s.T(), err)

	_, _, err = achievements.CreateAchievement(ctx, nil, achievements.CreateAchievementInput{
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
		shown := s.shownBlocks(ctx)
		assert.Contains(s.T(), html, "<p>Тип: день · "+s.planSlot(shown["Спайк"])+"</p>", "the current block's type and slot")
		assert.Contains(s.T(), html, "<td>"+s.planSlot(shown["Слайды"])+"</td><td>Слайды</td><td>Доклад</td><td><mark>день</mark></td><td>important</td>")
		assert.Contains(s.T(), html, "<td>Старый блок</td><td>Греческий</td><td><mark>default</mark></td>", "an untyped block is laid out as default")
		assert.NotContains(s.T(), html, "<h3>Без времени</h3>")
		assert.Contains(s.T(), html, "<h3>Сделано</h3>")
		assert.Contains(s.T(), html, "Карточки")
		assert.Contains(s.T(), html, s.planDay(time.Now()))
		assert.Contains(s.T(), html, `<a href="/web/plan/types">Типы блоков</a>`)
		assert.NotContains(s.T(), html, "Пропустить")
		assert.NotContains(s.T(), html, "/skip")
		assert.NotContains(s.T(), html, "Конец плана", "everything fits before the plan's end")
	})

	s.Run("«↑» on pending blocks of active types except the first of each", func() {
		html := serve(r, http.MethodGet, "/web/plan", nil).Body.String()
		shown := s.shownBlocks(ctx)
		assert.Contains(s.T(), html, "<p>Сейчас: <mark>")
		assert.Contains(s.T(), html, "день 00:00–23:59")
		assert.NotContains(s.T(), html, "закрыт 00:00")
		assert.NotContains(s.T(), html, "<mark>закрыт</mark>")
		assert.NotContains(s.T(), html, "Наверх")
		assert.Contains(s.T(), html, ">↑</button>")
		assert.NotContains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["Закрыт 2"].ID), "an inactive type")
		assert.Contains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["Слайды"].ID))
		assert.NotContains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["Присед"].ID), "the first of its type")
		assert.NotContains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, untyped.ID), "the only default block")
		assert.NotContains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["Спайк"].ID), "the current block")
	})

	s.Run("?done= shows the banner of a done block", func() {
		doneID := plan.Blocks[0].ID
		html := serve(r, http.MethodGet, fmt.Sprintf("/web/plan?done=%d", doneID), nil).Body.String()
		assert.Contains(s.T(), html, "✓ Выполнено: Карточки")
		assert.Contains(s.T(), html, "Значение: &#43;1")
		assert.NotContains(s.T(), html, "уже было выполнено")

		html = serve(r, http.MethodGet, fmt.Sprintf("/web/plan?done=%d&earlier=1", doneID), nil).Body.String()
		assert.Contains(s.T(), html, "уже было выполнено "+s.planDay(time.Now())+", ")

		for _, target := range []string{
			fmt.Sprintf("/web/plan?done=%d", plan.Blocks[2].ID),
			"/web/plan?done=0",
			"/web/plan?done=abc",
		} {
			assert.NotContains(s.T(), serve(r, http.MethodGet, target, nil).Body.String(), "✓ Выполнено", target)
		}
		other := s.planRouter(s.otherUserContext(ctx))
		assert.NotContains(s.T(), serve(other, http.MethodGet, fmt.Sprintf("/web/plan?done=%d", doneID), nil).Body.String(), "✓ Выполнено")
	})

	s.Run("achievement tiles only for the plan's activities", func() {
		html := serve(r, http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "Греческий 30 раз")
		assert.NotContains(s.T(), html, "Зал 50 раз")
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
		html := serve(s.planRouter(otherCtx), http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "Плана нет")
		assert.NotContains(s.T(), html, "Сдать доклад")
	})

	s.Run("an expired plan shows the banner and no block buttons", func() {
		expiredCtx := s.otherUserContext(s.otherUserContext(ctx))
		now := time.Now().UTC()
		s.seedEndedPlan(expiredCtx, "Прошлый фокус", now.AddDate(0, 0, -7), now.Add(-time.Hour),
			domain.PlanBlock{ActivityID: s.planActivity(expiredCtx, "Активность"), Title: "Несделанный", Priority: domain.PlanBlockPriorityVital})

		html := serve(s.planRouter(expiredCtx), http.MethodGet, "/web/plan", nil).Body.String()
		assert.Contains(s.T(), html, "План истёк — подведи итоги и запланируй")
		assert.Contains(s.T(), html, "Несделанный")
		assert.NotContains(s.T(), html, "/web/plan/blocks/")
	})
}

func (s *IntegrationTestSuite) TestPlanBlockDoneWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx)
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "Карточки", "vital"), planBlock(greek, "Клуб", "vital"), planBlock(greek, "Зал", "optional"))
	donePath := func(id int64) string { return fmt.Sprintf("/web/plan/blocks/%d/done", id) }

	s.Run("empty form: point +1 with note = title", func() {
		w := serve(r, http.MethodPost, donePath(plan.Blocks[0].ID), url.Values{})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), fmt.Sprintf("/web/plan?done=%d", plan.Blocks[0].ID), w.Header().Get("Location"))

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

		other := s.planRouter(s.otherUserContext(ctx))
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

func (s *IntegrationTestSuite) TestPlanBlockDoneLinkWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx)
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "Карточки", "vital"), planBlock(greek, "Клуб", "vital"), planBlock(greek, "Зал", "optional"))
	linkPath := func(id int64) string { return fmt.Sprintf("/web/plan/blocks/%d/done", id) }

	s.Run("a pending block that isn't current: point +1 with note = title", func() {
		w := serve(r, http.MethodGet, linkPath(plan.Blocks[1].ID), nil)
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), fmt.Sprintf("/web/plan?done=%d", plan.Blocks[1].ID), w.Header().Get("Location"))

		block := s.planBlocks(ctx, plan.ID)[1]
		require.NotNil(s.T(), block.ProgressPointID)
		point, err := s.Repo().GetProgress(ctx, *block.ProgressPointID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), 1, point.Value)
		assert.Equal(s.T(), "Клуб", point.Note)
	})

	s.Run("a second GET writes nothing and redirects with earlier=1", func() {
		points := len(s.activityPoints(ctx, greek))
		w := serve(r, http.MethodGet, linkPath(plan.Blocks[1].ID), nil)
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), fmt.Sprintf("/web/plan?done=%d&earlier=1", plan.Blocks[1].ID), w.Header().Get("Location"))
		assert.Len(s.T(), s.activityPoints(ctx, greek), points)
	})

	s.Run("unknown or another user's block is 404", func() {
		assert.Equal(s.T(), http.StatusNotFound, serve(r, http.MethodGet, linkPath(0), nil).Code)
		other := s.planRouter(s.otherUserContext(ctx))
		assert.Equal(s.T(), http.StatusNotFound, serve(other, http.MethodGet, linkPath(plan.Blocks[2].ID), nil).Code)
		assert.Nil(s.T(), s.planBlocks(ctx, plan.ID)[2].ProgressPointID)
	})

	s.Run("an ended plan: the plan page with an error, nothing written", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый", "vital"))
		points := len(s.activityPoints(ctx, greek))

		w := serve(r, http.MethodGet, linkPath(plan.Blocks[2].ID), nil)
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "plan that has ended")
		assert.Len(s.T(), s.activityPoints(ctx, greek), points)
	})
}

func (s *IntegrationTestSuite) TestPlanBlockDoneLinkWeb_NoSession() {
	s.setupWebSessionAuth(s.UserID())
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/web/plan/blocks/:id/done", auth.WebMiddleware(), planning.PlanBlockDoneLinkWebHandler)

	w := serve(r, http.MethodGet, "/web/plan/blocks/42/done", nil)
	require.Equal(s.T(), http.StatusFound, w.Code)
	loc, err := url.Parse(w.Header().Get("Location"))
	require.NoError(s.T(), err)
	assert.Equal(s.T(), "/web/login", loc.Path)
	assert.Equal(s.T(), "/web/plan/blocks/42/done", loc.Query().Get("redirect"))
}

func (s *IntegrationTestSuite) TestPlanBlockPageWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx)
	greek := s.planActivity(ctx, "Греческий")
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "Карточки", "vital"), planBlock(greek, "Клуб", "important"), planBlock(greek, "Зал", "optional"))
	pagePath := func(id int64) string { return fmt.Sprintf("/web/plan/blocks/%d", id) }

	s.Run("shows the block and the form posting to done", func() {
		w := serve(r, http.MethodGet, pagePath(plan.Blocks[1].ID), nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, "<header><strong>Клуб</strong></header>")
		assert.Contains(s.T(), html, "Греческий · important")
		assert.Contains(s.T(), html, "Тип: день · "+s.planSlot(s.shownBlocks(ctx)["Клуб"]))
		assert.Contains(s.T(), html, fmt.Sprintf(`<form method="POST" action="/web/plan/blocks/%d/done">`, plan.Blocks[1].ID))
		assert.Contains(s.T(), html, `<input type="hidden" name="from" value="block">`)
		assert.Contains(s.T(), html, `name="comment"`)
	})

	s.Run("posting a comment and value 2 saves the point", func() {
		w := serve(r, http.MethodPost, pagePath(plan.Blocks[1].ID)+"/done", url.Values{"comment": {"Говорил"}, "value": {"2"}, "from": {"block"}})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), fmt.Sprintf("/web/plan?done=%d", plan.Blocks[1].ID), w.Header().Get("Location"))

		block := s.planBlocks(ctx, plan.ID)[1]
		require.NotNil(s.T(), block.ProgressPointID)
		point, err := s.Repo().GetProgress(ctx, *block.ProgressPointID, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		assert.Equal(s.T(), 2, point.Value)
		assert.Equal(s.T(), "Клуб\n\nГоворил", point.Note)
	})

	s.Run("an error re-renders the block page", func() {
		w := serve(r, http.MethodPost, pagePath(plan.Blocks[2].ID)+"/done", url.Values{"value": {"abc"}, "from": {"block"}})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "value must be a number")
		assert.Contains(s.T(), w.Body.String(), "<header><strong>Зал</strong></header>")
	})

	s.Run("a done block shows «уже выполнено» and no form", func() {
		html := serve(r, http.MethodGet, pagePath(plan.Blocks[1].ID), nil).Body.String()
		assert.Contains(s.T(), html, "✓ уже выполнено "+s.planDay(time.Now()))
		assert.NotContains(s.T(), html, `name="comment"`)
	})

	s.Run("unknown or another user's block is 404", func() {
		assert.Equal(s.T(), http.StatusNotFound, serve(r, http.MethodGet, pagePath(0), nil).Code)
		other := s.planRouter(s.otherUserContext(ctx))
		assert.Equal(s.T(), http.StatusNotFound, serve(other, http.MethodGet, pagePath(plan.Blocks[0].ID), nil).Code)
	})

	s.Run("an ended plan shows no form", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый", "vital"))
		html := serve(r, http.MethodGet, pagePath(plan.Blocks[2].ID), nil).Body.String()
		assert.Contains(s.T(), html, "План закончился")
		assert.NotContains(s.T(), html, `name="comment"`)
	})
}

func (s *IntegrationTestSuite) TestPlanBlockRaiseWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx)
	greek := s.planActivity(ctx, "Греческий")
	other := s.blockType(ctx, "другой", allDaySchedule())
	closed := s.blockType(ctx, "закрыт", closedSchedule())
	plan := s.createPlan(ctx, "Фокус", inDays(7),
		planBlock(greek, "A", "vital"), withType(planBlock(greek, "X", "vital"), other), planBlock(greek, "B", "vital"),
		planBlock(greek, "C", "vital"), planBlock(greek, "D", "vital"),
		withType(planBlock(greek, "K1", "vital"), closed), withType(planBlock(greek, "K2", "vital"), closed))
	ids := map[string]int64{}
	for _, b := range plan.Blocks {
		ids[b.Title] = b.ID
	}
	untyped := &domain.PlanBlock{UserID: gateways.UserIDFromContext(ctx), PlanID: plan.ID, Position: 8, ActivityID: greek, Title: "U", Priority: domain.PlanBlockPriorityOptional}
	_, err := s.Repo().CreatePlanBlock(ctx, untyped)
	require.NoError(s.T(), err)
	untyped2 := &domain.PlanBlock{UserID: gateways.UserIDFromContext(ctx), PlanID: plan.ID, Position: 9, ActivityID: greek, Title: "U2", Priority: domain.PlanBlockPriorityOptional}
	_, err = s.Repo().CreatePlanBlock(ctx, untyped2)
	require.NoError(s.T(), err)
	raisePath := func(id int64) string { return fmt.Sprintf("/web/plan/blocks/%d/raise", id) }

	s.Run("swaps positions and slots with the first pending block of its type", func() {
		s.markDone(ctx, ids["A"])
		before := s.shownBlocks(ctx)

		w := serve(r, http.MethodPost, raisePath(ids["D"]), url.Values{})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), "/web/plan", w.Header().Get("Location"))
		assert.Equal(s.T(), []string{"A", "X", "D", "C", "B", "K1", "K2", "U", "U2"}, blockTitles(s.planBlocks(ctx, plan.ID)))

		after := s.shownBlocks(ctx)
		assert.Equal(s.T(), before["B"].StartsAt, after["D"].StartsAt)
		assert.Equal(s.T(), before["D"].StartsAt, after["B"].StartsAt)
		assert.Equal(s.T(), before["X"].StartsAt, after["X"].StartsAt)
		assert.Equal(s.T(), before["A"].StartsAt, after["A"].StartsAt)
	})

	cases := []struct {
		name   string
		id     int64
		errMsg string
	}{
		{"the first pending block of its type", ids["D"], "already the first pending block"},
		{"the only block of another type", ids["X"], "already the first pending block"},
		{"the first pending default block", untyped.ID, "already the first pending block"},
		{"a block of a type whose window isn't open", ids["K2"], "be raised now: only blocks of an open window"},
		{"a done block", ids["A"], "already done"},
	}
	for _, tc := range cases {
		s.Run(tc.name, func() {
			before := s.planBlocks(ctx, plan.ID)
			w := serve(r, http.MethodPost, raisePath(tc.id), url.Values{})
			assert.Equal(s.T(), http.StatusBadRequest, w.Code)
			assert.Contains(s.T(), w.Body.String(), tc.errMsg)
			assert.Equal(s.T(), before, s.planBlocks(ctx, plan.ID))
		})
	}

	s.Run("an untyped block swaps with the first pending default block", func() {
		before := s.shownBlocks(ctx)
		w := serve(r, http.MethodPost, raisePath(untyped2.ID), url.Values{})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), []string{"A", "X", "D", "C", "B", "K1", "K2", "U2", "U"}, blockTitles(s.planBlocks(ctx, plan.ID)))
		after := s.shownBlocks(ctx)
		assert.Equal(s.T(), before["U"].StartsAt, after["U2"].StartsAt)
	})

	s.Run("unknown or another user's block is 404, skip is gone", func() {
		assert.Equal(s.T(), http.StatusNotFound, serve(r, http.MethodPost, raisePath(0), url.Values{}).Code)
		otherRouter := s.planRouter(s.otherUserContext(ctx))
		assert.Equal(s.T(), http.StatusNotFound, serve(otherRouter, http.MethodPost, raisePath(ids["C"]), url.Values{}).Code)
		assert.Equal(s.T(), http.StatusNotFound, serve(r, http.MethodPost, fmt.Sprintf("/web/plan/blocks/%d/skip", ids["C"]), url.Values{}).Code)
	})

	s.Run("an ended plan re-renders with an error and changes nothing", func() {
		s.createPlan(ctx, "Следующий", inDays(7), planBlock(greek, "Новый", "vital"))
		before := s.planBlocks(ctx, plan.ID)

		w := serve(r, http.MethodPost, raisePath(ids["C"]), url.Values{})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "plan that has ended")
		assert.Equal(s.T(), before, s.planBlocks(ctx, plan.ID))
	})
}

func (s *IntegrationTestSuite) TestPlanTypesWeb() {
	ctx := s.Context()
	r := s.planRouter(ctx)
	greek := s.planActivity(ctx, "Греческий")
	limit := 3
	quick := s.blockType(ctx, "quick", domain.PlanBlockSchedule{DurationMinutes: 15, Weekdays: []int{1, 2, 3, 4, 5}, WindowStart: "08:00", WindowEnd: "09:00", MaxPerDay: &limit})
	s.createPlan(ctx, "Фокус", inDays(7), withType(planBlock(greek, "Звонок", "vital"), quick))
	s.blockType(s.otherUserContext(ctx), "чужой тип", allDaySchedule())
	stored := func() []domain.PlanBlockType {
		types, err := s.Repo().ListPlanBlockTypes(ctx, gateways.UserIDFromContext(ctx))
		require.NoError(s.T(), err)
		return types
	}
	typeForm := func(name, duration string, days []string, start, end, limit string) url.Values {
		return url.Values{"name": {name}, "duration_minutes": {duration}, "weekdays": days, "window_start": {start}, "window_end": {end}, "max_per_day": {limit}}
	}

	s.Run("lists the user's types with pending block counts", func() {
		w := serve(r, http.MethodGet, "/web/plan/types", nil)
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()
		assert.Contains(s.T(), html, "<header><strong>quick</strong> · в открытом плане: 1</header>")
		assert.Contains(s.T(), html, fmt.Sprintf(`<form method="POST" action="/web/plan/types/%d">`, quick))
		assert.Contains(s.T(), html, `<input type="checkbox" name="weekdays" value="5" checked> пт`)
		assert.Contains(s.T(), html, `<input type="checkbox" name="weekdays" value="6"> сб`)
		assert.Contains(s.T(), html, `<input type="time" name="window_start" value="08:00" required>`)
		assert.Contains(s.T(), html, `<input type="number" name="max_per_day" value="3"`)
		assert.Contains(s.T(), html, "Новый тип")
		assert.NotContains(s.T(), html, "чужой тип")
	})

	s.Run("create", func() {
		w := serve(r, http.MethodPost, "/web/plan/types", typeForm("personal", "45", []string{"2", "5", "6", "7"}, "18:00", "21:00", "1"))
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), "/web/plan/types", w.Header().Get("Location"))
		types := stored()
		require.Len(s.T(), types, 2)
		assert.Equal(s.T(), "personal", types[0].Name)
		assert.Equal(s.T(), []int{2, 5, 6, 7}, types[0].Schedule.Weekdays)
		require.NotNil(s.T(), types[0].Schedule.MaxPerDay)
	})

	s.Run("save, an empty limit clears it", func() {
		w := serve(r, http.MethodPost, fmt.Sprintf("/web/plan/types/%d", quick), typeForm("быстрые", "20", []string{"1", "3"}, "07:00", "09:00", ""))
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		var saved domain.PlanBlockType
		for _, t := range stored() {
			if t.ID == quick {
				saved = t
			}
		}
		assert.Equal(s.T(), "быстрые", saved.Name)
		assert.Equal(s.T(), domain.PlanBlockSchedule{DurationMinutes: 20, Weekdays: []int{1, 3}, WindowStart: "07:00", WindowEnd: "09:00"}, saved.Schedule)
	})

	s.Run("an invalid form re-renders with an error and writes nothing", func() {
		before := stored()
		w := serve(r, http.MethodPost, "/web/plan/types", typeForm("x", "30", nil, "10:00", "11:00", ""))
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "weekdays are required")
		assert.Contains(s.T(), w.Body.String(), `<input type="text" name="name" value="x" required>`)

		w = serve(r, http.MethodPost, fmt.Sprintf("/web/plan/types/%d", quick), typeForm("быстрые", "20", []string{"1"}, "09:00", "08:00", ""))
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "window_end must be after window_start")
		assert.Equal(s.T(), before, stored())
	})

	s.Run("deleting a type with pending blocks re-renders with an error", func() {
		w := serve(r, http.MethodPost, fmt.Sprintf("/web/plan/types/%d/delete", quick), url.Values{})
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "has 1 pending blocks")
		assert.Len(s.T(), stored(), 2)
	})

	s.Run("delete", func() {
		personal := stored()[0].ID
		w := serve(r, http.MethodPost, fmt.Sprintf("/web/plan/types/%d/delete", personal), url.Values{})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Len(s.T(), stored(), 1)
	})

	s.Run("another user's type is 404", func() {
		other := s.planRouter(s.otherUserContext(ctx))
		assert.Equal(s.T(), http.StatusNotFound, serve(other, http.MethodPost, fmt.Sprintf("/web/plan/types/%d", quick), typeForm("x", "20", []string{"1"}, "07:00", "09:00", "")).Code)
		assert.Equal(s.T(), http.StatusNotFound, serve(other, http.MethodPost, fmt.Sprintf("/web/plan/types/%d/delete", quick), url.Values{}).Code)
		assert.Len(s.T(), stored(), 1)
	})
}

func (s *IntegrationTestSuite) TestPlanWeb_PastEnd() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	closed := s.blockType(ctx, "закрыт", closedSchedule())
	endsAt := time.Now().Add(time.Hour).Truncate(time.Second)
	_, _, err := planning.CreatePlan(ctx, nil, planning.CreatePlanInput{Focus: "Час", EndsAt: endsAt.Format(time.RFC3339),
		Blocks: []planning.BlockInput{withType(planBlock(greek, "После конца", "vital"), closed), planBlock(greek, "Default", "vital")}})
	require.NoError(s.T(), err)
	shown := s.shownBlocks(ctx)
	require.NotEmpty(s.T(), shown["После конца"].StartsAt, "a block past the plan's end still gets a slot")
	endLabel := "Конец плана " + s.planDay(endsAt) + ", " + endsAt.In(s.nicosia()).Format("15:04")

	html := serve(s.planRouter(ctx), http.MethodGet, "/web/plan", nil).Body.String()
	assert.Contains(s.T(), html, "<header><strong>Default</strong></header>", "the default block has a slot within the hour")
	assert.NotContains(s.T(), html, "Без времени")
	assert.Contains(s.T(), html, `<tr><td colspan="6"><strong>`+endLabel+`</strong></td></tr>
<tr><td>`+s.planSlot(shown["После конца"])+`</td><td>После конца</td>`)

	eink := serve(s.screenRouter(), http.MethodGet, "/web/plan/eink?key="+s.screenKey(ctx), nil).Body.String()
	assert.Contains(s.T(), eink, "<li><strong>"+endLabel+"</strong></li>\n                <li>"+s.planSlot(shown["После конца"])+" · После конца · vital</li>")
}

func (s *IntegrationTestSuite) TestPlanWeb_NextWindow() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	closed := s.blockType(ctx, "закрыт", closedSchedule())
	s.createPlan(ctx, "Завтра", inDays(7),
		withType(planBlock(greek, "K1", "vital"), closed),
		withType(planBlock(greek, "K2", "vital"), closed),
		withType(planBlock(greek, "K3", "vital"), closed))
	shown := s.shownBlocks(ctx)
	tomorrow := time.Now().In(s.nicosia()).AddDate(0, 0, 1)

	html := serve(s.planRouter(ctx), http.MethodGet, "/web/plan", nil).Body.String()
	assert.Contains(s.T(), html, "<p>Дальше: <mark>закрыт "+s.planDay(tomorrow)+" 00:00–23:59</mark></p>", "between windows the next one is named")
	assert.Contains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["K3"].ID), "the next window's blocks can be raised")

	w := serve(s.planRouter(ctx), http.MethodPost, fmt.Sprintf("/web/plan/blocks/%d/raise", shown["K3"].ID), url.Values{})
	assert.Equal(s.T(), http.StatusSeeOther, w.Code)
}

// seedMissedBlock writes a pending all-day-type block bounded to an hour that
// ended an hour ago straight to the repository (the tools only accept
// not_after in the future), so it is missed.
func (s *IntegrationTestSuite) seedMissedBlock(ctx context.Context, planID, activityID int64, title string) (from, to time.Time) {
	day := s.dayType(ctx)
	from, to = time.Now().UTC().Add(-2*time.Hour).Truncate(time.Second), time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	_, err := s.Repo().CreatePlanBlock(ctx, &domain.PlanBlock{UserID: gateways.UserIDFromContext(ctx), PlanID: planID, Position: 100,
		ActivityID: activityID, TypeID: &day, Title: title, Priority: domain.PlanBlockPriorityOptional, NotBefore: &from, NotAfter: &to})
	require.NoError(s.T(), err)
	return from, to
}

func (s *IntegrationTestSuite) TestPlanWeb_Bounds() {
	ctx := s.Context()
	greek := s.planActivity(ctx, "Греческий")
	meetingFrom, meetingTo := nicosiaAt(2, 15, 0), nicosiaAt(2, 16, 0)
	deadline := nicosiaAt(5, 12, 0)
	// Not today, so the deadline block doesn't take the current slot.
	closed := s.blockType(ctx, "закрыт", closedSchedule())
	plan := s.createPlan(ctx, "Рамки", inDays(7),
		planBlock(greek, "Первый", "vital"), planBlock(greek, "Второй", "vital"),
		withBounds(planBlock(greek, "Встреча", "optional"), meetingFrom, meetingTo),
		withBounds(planBlock(greek, "Ритуал", "vital"), nicosiaAt(4, 0, 0), time.Time{}),
		withType(withBounds(planBlock(greek, "Дедлайн", "important"), time.Time{}, deadline), closed))
	_, _, err := planning.AddPlanBlocks(ctx, nil, planning.AddPlanBlocksInput{Blocks: []planning.BlockInput{
		withBounds(planBlock(greek, "Точная", "vital"), nicosiaAt(3, 10, 0), nicosiaAt(3, 11, 0))}})
	require.NoError(s.T(), err)
	s.seedMissedBlock(ctx, plan.ID, greek, "Прошедшая")
	shown := s.shownBlocks(ctx)
	require.True(s.T(), shown["Прошедшая"].Missed)

	html := serve(s.planRouter(ctx), http.MethodGet, "/web/plan", nil).Body.String()
	s.Run("a bounded block shows its bounds short and has no raise arrow", func() {
		assert.Contains(s.T(), html, "<tr><td>"+s.planSlot(shown["Встреча"])+" (15:00–16:00)</td><td>Встреча</td>", "bounds on the slot's day are just times")
		assert.Contains(s.T(), html, "<tr><td>"+s.planSlot(shown["Ритуал"])+" ("+"с "+nicosiaAt(4, 0, 0).Format("02.01")+")</td><td>Ритуал</td>", "a bound at 00:00 is just its date")
		assert.Contains(s.T(), html, "<tr><td>"+s.planSlot(shown["Дедлайн"])+" (до "+s.planDay(deadline)+", 12:00)</td><td>Дедлайн</td>", "a bound on another day has its day and time")
		assert.Contains(s.T(), html, "<tr><td>"+s.planSlot(shown["Точная"])+"</td><td>Точная</td>", "bounds equal to the slot aren't shown")
		assert.NotContains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["Встреча"].ID))
		assert.Contains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["Второй"].ID))
	})

	s.Run("a missed block is listed first at its past slot and isn't current", func() {
		missedRow := "<tr><td>" + s.planSlot(shown["Прошедшая"]) + ", прошёл</td><td>Прошедшая</td>"
		require.Contains(s.T(), html, missedRow)
		assert.Less(s.T(), strings.Index(html, missedRow), strings.Index(html, "<td>Второй</td>"))
		assert.Contains(s.T(), html, "<header><strong>Первый</strong></header>")
		assert.NotContains(s.T(), html, fmt.Sprintf(`action="/web/plan/blocks/%d/raise"`, shown["Прошедшая"].ID))

		eink := serve(s.screenRouter(), http.MethodGet, "/web/plan/eink?key="+s.screenKey(ctx), nil).Body.String()
		assert.Contains(s.T(), eink, "Первый")
		assert.NotContains(s.T(), eink, "Прошедшая", "neither current nor next on the e-ink page")
	})

	s.Run("the calendar's done link marks a missed block", func() {
		w := serve(s.planRouter(ctx), http.MethodGet, fmt.Sprintf("/web/plan/blocks/%d/done", shown["Прошедшая"].ID), nil)
		assert.Equal(s.T(), http.StatusSeeOther, w.Code)
		for _, b := range s.planBlocks(ctx, plan.ID) {
			if b.ID == shown["Прошедшая"].ID {
				assert.True(s.T(), b.Done())
			}
		}
	})
}
