package tests

// Covers the /web/learning pages from docs/functions/learning-spec.md.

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

	"personal/action/learning"
	"personal/domain"
	"personal/gateways"
	"personal/transport/web"
	"personal/util"
)

func (s *IntegrationTestSuite) learningRouter(ctx context.Context) *gin.Engine {
	userID := gateways.UserIDFromContext(ctx)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		reqCtx := gateways.WithDB(c.Request.Context(), s.Repo())
		reqCtx = gateways.WithUserID(reqCtx, userID)
		c.Request = c.Request.WithContext(reqCtx)
		c.Next()
	})
	r.GET("/web/learning", learning.PlansWebHandler)
	r.GET("/web/learning/:id", learning.PlanWebHandler)
	r.GET("/web/learning/:id/exercises", learning.ExercisesWebHandler)
	r.GET("/web/learning/:id/review", learning.ReviewWebHandler)
	r.POST("/web/learning/:id/review", learning.RecordReviewWebHandler)
	r.GET("/web/learning/:id/vocabulary", learning.VocabularyWebHandler)
	r.POST("/web/learning/:id/vocabulary", learning.AddVocabularyWebHandler)
	r.GET("/web/learning/:id/vocabulary/:word_id", learning.WordWebHandler)
	r.POST("/web/learning/:id/vocabulary/:word_id", learning.EditWordWebHandler)
	r.POST("/web/learning/:id/vocabulary/:word_id/delete", learning.DeleteWordWebHandler)
	return r
}

func learningGet(r *gin.Engine, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func learningPost(r *gin.Engine, target string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func (s *IntegrationTestSuite) TestLearningWeb_PlanList() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	s.Run("empty state", func() {
		w := learningGet(r, "/web/learning")
		require.Equal(s.T(), http.StatusOK, w.Code)
		assert.Contains(s.T(), w.Body.String(), "No learning plans.")
	})

	greek := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	kube := s.seedLearningPlan(ctx, "Kubernetes", domain.LearningPlanPaused)
	s.seedLearningPlan(ctx, "Spanish", domain.LearningPlanCompleted)

	skill := s.seedSkill(ctx, greek, "present tense")
	s.seedExercise(ctx, skill, "a", learningDay(0))
	s.seedExercise(ctx, skill, "b", learningDay(-1))
	s.seedExercise(ctx, skill, "c", learningDay(1))
	for _, term := range []string{"νερό", "ψωμί", "γάλα"} {
		s.seedPendingReview(ctx, s.seedWord(ctx, greek, term, "x"), learningDay(0))
	}

	otherCtx := s.otherUserContext(ctx)
	s.seedLearningPlan(otherCtx, "Foreign plan", domain.LearningPlanActive)

	s.Run("default hides completed, rows link to plan pages with due counts", func() {
		html := learningGet(r, "/web/learning").Body.String()
		assert.Contains(s.T(), html, fmt.Sprintf(`<a href="/web/learning/%d">Greek A1</a>`, greek))
		assert.Contains(s.T(), html, fmt.Sprintf(`<a href="/web/learning/%d">Kubernetes</a>`, kube))
		assert.NotContains(s.T(), html, "Spanish")
		assert.NotContains(s.T(), html, "Foreign plan")
		assert.Contains(s.T(), html, `>2</td>`, "exercises due")
		assert.Contains(s.T(), html, `>3</td>`, "words due")
	})

	s.Run("status filter", func() {
		html := learningGet(r, "/web/learning?status=completed").Body.String()
		assert.Contains(s.T(), html, "Spanish")
		assert.NotContains(s.T(), html, "Greek A1")
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_PlanPage() {
	ctx := s.Context()
	now := time.Now()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	skill := s.seedSkill(ctx, planID, "present tense")
	for i := range 4 {
		s.seedReviewedExercise(ctx, skill, 5, now.AddDate(0, 0, -51).Add(time.Duration(i-3)*time.Minute))
	}
	s.seedExercise(ctx, skill, "due", learningDay(0))
	awaiting := s.seedExercise(ctx, skill, "awaiting", learningDay(-60))
	s.seedAnswer(ctx, awaiting, "y", now.AddDate(0, 0, -51))

	mastered := s.seedWord(ctx, planID, "νερό", "water")
	for i := range 4 {
		s.seedScoredReview(ctx, mastered, 5, now.Add(time.Duration(i-4)*time.Minute))
	}
	s.seedPendingReview(ctx, s.seedWord(ctx, planID, "ψωμί", "bread"), learningDay(0))

	emptyPlan := s.seedLearningPlan(ctx, "Kubernetes", domain.LearningPlanActive)

	otherCtx := s.otherUserContext(ctx)
	foreign := s.seedLearningPlan(otherCtx, "Other", domain.LearningPlanActive)

	s.Run("skills, exercise tiles and word tiles", func() {
		w := learningGet(r, fmt.Sprintf("/web/learning/%d", planID))
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()

		assert.Contains(s.T(), html, fmt.Sprintf(`<a href="/web/learning/%d/exercises?skill_id=%d">present tense</a>`, planID, skill))
		assert.Contains(s.T(), html, "80% (−20%)")
		assert.Contains(s.T(), html, ">50%</td>")
		assert.Contains(s.T(), html, fmt.Sprintf(`href="/web/learning/%d/vocabulary"`, planID))
		assert.Contains(s.T(), html, fmt.Sprintf(`href="/web/learning/%d/exercises"`, planID))
		assert.Contains(s.T(), html, "Awaiting review")

		assert.Contains(s.T(), html, "Mastered")
		assert.Contains(s.T(), html, "Average mastery")
		assert.Contains(s.T(), html, `<div class="webui-stat-value">40%</div>`)
		assert.Contains(s.T(), html, fmt.Sprintf(`href="/web/learning/%d/review">Learn words (1)</a>`, planID))
		assert.Equal(s.T(), 1, strings.Count(html, "/review"), "one button")
	})

	s.Run("no button when nothing is due", func() {
		plan := s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive)
		s.seedPendingReview(ctx, s.seedWord(ctx, plan, "γάλα", "milk"), learningDay(1))
		html := learningGet(r, fmt.Sprintf("/web/learning/%d", plan)).Body.String()
		assert.Contains(s.T(), html, "Average mastery")
		assert.NotContains(s.T(), html, "/review")
		assert.NotContains(s.T(), html, "Learn words")
	})

	s.Run("plan without words shows no word tiles but the links", func() {
		html := learningGet(r, fmt.Sprintf("/web/learning/%d", emptyPlan)).Body.String()
		assert.NotContains(s.T(), html, "Average mastery")
		assert.NotContains(s.T(), html, "/review")
		assert.Contains(s.T(), html, fmt.Sprintf(`href="/web/learning/%d/vocabulary"`, emptyPlan))
		assert.Contains(s.T(), html, "No skills yet.")
	})

	for _, target := range []string{fmt.Sprintf("/web/learning/%d", foreign), "/web/learning/999999999", "/web/learning/abc"} {
		s.Run("404 for "+target, func() {
			assert.Equal(s.T(), http.StatusNotFound, learningGet(r, target).Code)
		})
	}
}

func (s *IntegrationTestSuite) TestLearningWeb_ExerciseHistory() {
	ctx := s.Context()
	now := time.Now()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	tense := s.seedSkill(ctx, planID, "present tense")
	articles := s.seedSkill(ctx, planID, "articles")

	reviewed, err := s.Repo().CreateLearningExercises(ctx, []domain.LearningExercise{{
		UserID: gateways.UserIDFromContext(ctx), SkillID: tense, Kind: util.Ptr("put into the correct form"),
		Content: "1. Εγώ ___\n2. Εσύ ___", PlannedFor: learningDay(-1),
	}})
	require.NoError(s.T(), err)
	s.seedAnswer(ctx, reviewed[0], "ειμαι\nεχεις", now)
	require.NoError(s.T(), s.Repo().ReviewLearningExercises(ctx, gateways.UserIDFromContext(ctx), []domain.LearningExerciseReview{
		{ExerciseID: reviewed[0], Score: 4, Note: util.Ptr("accents missing"), ReviewedAt: now},
	}))
	unreviewed := s.seedExercise(ctx, articles, "articles exercise", learningDay(-2))
	s.seedAnswer(ctx, unreviewed, "το νερό", now)
	_, err = s.Repo().CreateLearningExercises(ctx, []domain.LearningExercise{{
		UserID: gateways.UserIDFromContext(ctx), SkillID: tense, Kind: util.Ptr("choose the ending"),
		Content: "today line one\ntoday line two", PlannedFor: learningDay(0),
	}})
	require.NoError(s.T(), err)
	s.seedExercise(ctx, articles, "missed exercise", learningDay(-3))
	s.seedExercise(ctx, tense, "later exercise", learningDay(2))

	otherPlan := s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive)
	otherPlanSkill := s.seedSkill(ctx, otherPlan, "x")
	otherExercise := s.seedExercise(ctx, otherPlanSkill, "other plan exercise", learningDay(-1))
	s.seedAnswer(ctx, otherExercise, "z", now)
	s.seedExercise(ctx, otherPlanSkill, "other plan planned", learningDay(1))

	emptyPlan := s.seedLearningPlan(ctx, "Kubernetes", domain.LearningPlanActive)

	otherCtx := s.otherUserContext(ctx)
	foreign := s.seedLearningPlan(otherCtx, "Other", domain.LearningPlanActive)

	s.Run("plan history newest first with full text", func() {
		w := learningGet(r, fmt.Sprintf("/web/learning/%d/exercises", planID))
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()

		assert.Contains(s.T(), html, "<p>1. Εγώ ___<br>2. Εσύ ___</p>")
		assert.Contains(s.T(), html, "<p>ειμαι<br>εχεις</p>")
		assert.Contains(s.T(), html, "accents missing")
		assert.Contains(s.T(), html, "put into the correct form")
		assert.Contains(s.T(), html, "Score 4/5")
		assert.Contains(s.T(), html, "Not reviewed")
		assert.Less(s.T(), strings.Index(html, "Εγώ"), strings.Index(html, "articles exercise"))
		assert.NotContains(s.T(), html, "other plan exercise")
		assert.NotContains(s.T(), html, "other plan planned")
	})

	s.Run("planned section earliest first, above the history", func() {
		html := learningGet(r, fmt.Sprintf("/web/learning/%d/exercises", planID)).Body.String()

		plannedIdx := strings.Index(html, "<h3>Planned</h3>")
		missedIdx := strings.Index(html, "missed exercise")
		todayIdx := strings.Index(html, "<p>today line one<br>today line two</p>")
		laterIdx := strings.Index(html, "later exercise")
		historyIdx := strings.Index(html, "<h3>History</h3>")
		require.Greater(s.T(), plannedIdx, -1)
		require.Greater(s.T(), missedIdx, plannedIdx)
		require.Greater(s.T(), todayIdx, missedIdx)
		require.Greater(s.T(), laterIdx, todayIdx)
		require.Greater(s.T(), historyIdx, laterIdx, "planned exercises are not in the history")

		assert.Contains(s.T(), html, "Planned "+learningDate(-3)+" · <mark>Missed</mark>")
		assert.Contains(s.T(), html, "Planned "+learningDate(0)+" · <mark>Today</mark>")
		assert.Contains(s.T(), html, "Planned "+learningDate(2)+"</small>")
		assert.Contains(s.T(), html, "choose the ending")
	})

	s.Run("one skill", func() {
		html := learningGet(r, fmt.Sprintf("/web/learning/%d/exercises?skill_id=%d", planID, articles)).Body.String()
		assert.Contains(s.T(), html, "articles exercise")
		assert.Contains(s.T(), html, "missed exercise")
		assert.NotContains(s.T(), html, "Εγώ")
		assert.NotContains(s.T(), html, "later exercise")
		assert.NotContains(s.T(), html, "today line one")
	})

	s.Run("21 entries split into two pages", func() {
		for i := range 21 {
			id := s.seedExercise(ctx, otherPlanSkill, fmt.Sprintf("paged exercise %02d", i), learningDay(-10-i))
			s.seedAnswer(ctx, id, "a", now)
		}
		first := learningGet(r, fmt.Sprintf("/web/learning/%d/exercises", otherPlan)).Body.String()
		assert.Contains(s.T(), first, "Page 1 of 2")
		assert.Contains(s.T(), first, "paged exercise 00")
		assert.NotContains(s.T(), first, "paged exercise 20")

		second := learningGet(r, fmt.Sprintf("/web/learning/%d/exercises?page=2", otherPlan)).Body.String()
		assert.Contains(s.T(), second, "paged exercise 20")
		assert.NotContains(s.T(), second, "paged exercise 00")
		assert.Contains(s.T(), second, "other plan planned", "planned section stays on every page")
	})

	s.Run("empty state", func() {
		html := learningGet(r, fmt.Sprintf("/web/learning/%d/exercises", emptyPlan)).Body.String()
		assert.Contains(s.T(), html, "No planned exercises.")
		assert.Contains(s.T(), html, "No answered exercises yet.")
	})

	for name, target := range map[string]string{
		"skill outside the plan": fmt.Sprintf("/web/learning/%d/exercises?skill_id=%d", planID, otherPlanSkill),
		"foreign plan":           fmt.Sprintf("/web/learning/%d/exercises", foreign),
	} {
		s.Run(name+" 404s", func() {
			assert.Equal(s.T(), http.StatusNotFound, learningGet(r, target).Code)
		})
	}
}

// reviewForm is the form a review page posts for one review.
func reviewForm(mode domain.VocabularyReviewMode, reviewID int64, action string) url.Values {
	return url.Values{"mode": {string(mode)}, "review_id": {fmt.Sprint(reviewID)}, "action": {action}}
}

// reviewByID finds one review of the word.
func (s *IntegrationTestSuite) reviewByID(ctx context.Context, wordID, reviewID int64) domain.VocabularyReview {
	for _, r := range s.wordReviews(ctx, wordID) {
		if r.ID == reviewID {
			return r
		}
	}
	require.FailNow(s.T(), "review not found")
	return domain.VocabularyReview{}
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewQueue() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	reviewURL := fmt.Sprintf("/web/learning/%d/review", planID)

	s.Run("empty state", func() {
		w := learningGet(r, reviewURL)
		require.Equal(s.T(), http.StatusOK, w.Code)
		assert.Contains(s.T(), w.Body.String(), "Nothing to review right now.")
		assert.Contains(s.T(), w.Body.String(), fmt.Sprintf(`<a href="/web/learning/%d">Back to the plan</a>`, planID))
	})

	paper := s.seedWord(ctx, planID, "ο χάρτης", "map")
	s.seedPlannedReview(ctx, paper, learningDay(-5), domain.ReviewModeSpelling)
	water := s.seedWord(ctx, planID, "νερό", "water")
	s.seedCard(ctx, water, "", "", "νε", "ρο", "ρα")
	s.seedPlannedReview(ctx, water, learningDay(0), domain.ReviewModeSyllables)
	s.seedPlannedReview(ctx, water, learningDay(-3), domain.ReviewModeWriteTranslation)
	fresh := s.seedWord(ctx, planID, "ψωμί", "bread")
	s.seedPendingReview(ctx, fresh, learningDay(-2))
	known := s.seedWord(ctx, planID, "γάλα", "milk")
	s.seedScoredReview(ctx, known, 5, learningDay(-9))
	s.seedPendingReview(ctx, known, learningDay(-1))
	s.seedPlannedReview(ctx, s.seedWord(ctx, planID, "μέλλον", "future"), learningDay(1), domain.ReviewModeFlashcard)
	s.seedScoredReview(ctx, s.seedWord(ctx, planID, "τέλος", "end"), 5, time.Now())

	// Each page is checked, then its review is scored, which opens the next one.
	for i, page := range []struct {
		name   string
		wordID int64
		prompt string
		mode   domain.VocabularyReviewMode
	}{
		{name: "earliest first, in its planned mode", wordID: water, prompt: "νερό", mode: domain.ReviewModeWriteTranslation},
		{name: "without a mode, never scored: flashcard", wordID: fresh, prompt: "ψωμί", mode: domain.ReviewModeFlashcard},
		{name: "without a mode, scored before: write_translation", wordID: known, prompt: "γάλα", mode: domain.ReviewModeWriteTranslation},
		{name: "the word with two due reviews again", wordID: water, prompt: "water", mode: domain.ReviewModeSyllables},
		{name: "spelling after all the others", wordID: paper, prompt: "map", mode: domain.ReviewModeSpelling},
	} {
		s.Run(page.name, func() {
			html := learningGet(r, reviewURL).Body.String()
			assert.Contains(s.T(), html, fmt.Sprintf(`name="mode" value="%s"`, page.mode))
			if page.mode == domain.ReviewModeSpelling {
				assert.Contains(s.T(), html, "<strong>"+page.prompt+"</strong>")
			} else {
				assert.Contains(s.T(), html, "<h2>"+page.prompt+"</h2>")
			}
			assert.Contains(s.T(), html, fmt.Sprintf("%d left", 5-i))
			assert.NotContains(s.T(), html, "μέλλον")
			assert.NotContains(s.T(), html, "τέλος")

			var due int64
			for _, rv := range s.wordReviews(ctx, page.wordID) {
				if rv.Score == nil && strings.Contains(html, fmt.Sprintf(`name="review_id" value="%d"`, rv.ID)) {
					due = rv.ID
				}
			}
			require.NotZero(s.T(), due)
			require.NoError(s.T(), s.Repo().RecordVocabularyReviews(ctx, gateways.UserIDFromContext(ctx), []domain.VocabularyReviewResult{
				{ReviewID: due, Score: 5, Mode: page.mode, ReviewedAt: time.Now()},
			}))
		})
	}

	s.Run("nothing left", func() {
		assert.Contains(s.T(), learningGet(r, reviewURL).Body.String(), "Nothing to review right now.")
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewFlashcard() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	reviewURL := fmt.Sprintf("/web/learning/%d/review", planID)

	for _, tt := range []struct {
		name   string
		action string
		want   int
	}{
		{name: "Remembered", action: "remember", want: 5},
		{name: "Didn't remember", action: "forgot", want: 2},
	} {
		s.Run(tt.name, func() {
			word := s.seedWord(ctx, planID, "term "+tt.action, "translation "+tt.action)
			s.seedCard(ctx, word, "hint "+tt.action, "notes "+tt.action+"\nroot")
			review := s.seedPlannedReview(ctx, word, learningDay(-1), domain.ReviewModeFlashcard)
			next := s.seedPlannedReview(ctx, s.seedWord(ctx, planID, "next "+tt.action, "x"), learningDay(0), domain.ReviewModeFlashcard)

			// The hint and the card of another review are ignored.
			html := learningGet(r, reviewURL+fmt.Sprintf("?hint=%d&show=%d", review, next)).Body.String()
			assert.Contains(s.T(), html, "<h2>term "+tt.action+"</h2>")
			assert.Contains(s.T(), html, fmt.Sprintf(`name="show" value="%d">Show</button>`, review))
			for _, hidden := range []string{"translation ", "hint " + tt.action, "notes ", ">Hint<", "emembered"} {
				assert.NotContains(s.T(), html, hidden, "not shown before «Show»")
			}

			html = learningGet(r, reviewURL+fmt.Sprintf("?show=%d", review)).Body.String()
			assert.Contains(s.T(), html, "<h2>term "+tt.action+"</h2>")
			assert.Contains(s.T(), html, "translation "+tt.action)
			assert.Contains(s.T(), html, "Hint: hint "+tt.action)
			assert.Contains(s.T(), html, "notes "+tt.action+"<br>root")
			assert.Contains(s.T(), html, `value="remember">Remembered</button>`)
			assert.Contains(s.T(), html, `value="forgot" class="secondary">Didn&#39;t remember</button>`)
			assert.NotContains(s.T(), html, ">Show</button>")
			assert.Equal(s.T(), 1, s.pendingReviewCount(ctx, word), "showing records nothing")

			w := learningPost(r, reviewURL, reviewForm(domain.ReviewModeFlashcard, review, tt.action))
			require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())
			assert.Equal(s.T(), reviewURL, w.Header().Get("Location"))

			stored := s.reviewByID(ctx, word, review)
			assert.Equal(s.T(), tt.want, *stored.Score)
			assert.Equal(s.T(), domain.ReviewModeFlashcard, *stored.Mode)
			assert.WithinDuration(s.T(), time.Now(), *stored.ReviewedAt, time.Minute)

			for _, target := range []string{reviewURL, fmt.Sprintf("%s?last=%d", reviewURL, review)} {
				html = learningGet(r, target).Body.String()
				assert.Contains(s.T(), html, "<h2>next "+tt.action+"</h2>")
				assert.NotContains(s.T(), html, "term "+tt.action, "no card or result line")
			}

			learningPost(r, reviewURL, reviewForm(domain.ReviewModeFlashcard, next, "remember"))
		})
	}
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewWrite() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	s.Run("shows the term and an input", func() {
		plan := s.seedLearningPlan(ctx, "Greek B1", domain.LearningPlanActive)
		s.seedPlannedReview(ctx, s.seedWord(ctx, plan, "νερό", "вода"), learningDay(0), domain.ReviewModeWriteTranslation)

		html := learningGet(r, fmt.Sprintf("/web/learning/%d/review", plan)).Body.String()
		assert.Contains(s.T(), html, "<h2>νερό</h2>")
		assert.NotContains(s.T(), html, "вода")
		assert.Contains(s.T(), html, `name="answer_`)
		assert.Contains(s.T(), html, `value="check">Check</button>`)
		assert.Contains(s.T(), html, `value="skip" class="secondary">Don&#39;t know</button>`)
	})

	for _, tt := range []struct {
		name        string
		translation string
		answer      string
		skip        bool
		want        int
	}{
		{name: "exact", translation: "вода", answer: " вода ", want: 5},
		{name: "other case", translation: "дом", answer: "Дом", want: 4},
		{name: "ё as е", translation: "счёт", answer: "счет", want: 4},
		{name: "one typo", translation: "молоко", answer: "малоко", want: 3},
		{name: "one typo in a 3-letter word", translation: "дом", answer: "дим", want: 1},
		{name: "two typos", translation: "молоко", answer: "малако", want: 1},
		{name: "don't know", translation: "сыр", answer: "сыр", skip: true, want: 2},
		{name: "empty", translation: "сыр", answer: " ", want: 2},
		{name: "wrong", translation: "вино", answer: "вода", want: 1},
		{name: "first variant", translation: "пожалуйста, не за что", answer: "пожалуйста", want: 5},
		{name: "second variant", translation: "пожалуйста; не за что", answer: "не  за что", want: 5},
		{name: "every variant, as expected", translation: "пожалуйста, не за что", answer: "пожалуйста,не за что", want: 5},
		{name: "without the parentheses", translation: "счёт (в ресторане)", answer: "счёт", want: 5},
		{name: "with the parentheses' text", translation: "счёт (в ресторане)", answer: "счёт в ресторане", want: 5},
	} {
		s.Run(tt.name, func() {
			plan := s.seedLearningPlan(ctx, tt.name, domain.LearningPlanActive)
			word := s.seedWord(ctx, plan, "όρος", tt.translation)
			review := s.seedPlannedReview(ctx, word, learningDay(0), domain.ReviewModeWriteTranslation)
			reviewURL := fmt.Sprintf("/web/learning/%d/review", plan)

			form := reviewForm(domain.ReviewModeWriteTranslation, review, "check")
			if tt.skip {
				form.Set("action", "skip")
			}
			form.Set(fmt.Sprintf("answer_%d", review), tt.answer)
			w := learningPost(r, reviewURL, form)
			require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())
			assert.True(s.T(), strings.HasPrefix(w.Header().Get("Location"), fmt.Sprintf("%s?last=%d", reviewURL, review)))

			stored := s.reviewByID(ctx, word, review)
			assert.Equal(s.T(), tt.want, *stored.Score)
			assert.Equal(s.T(), domain.ReviewModeWriteTranslation, *stored.Mode)
		})
	}
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewSpelling() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	words := []struct {
		name   string
		term   string
		answer string
		want   int
	}{
		{name: "exact with article", term: "το νερό", answer: "το  νερό", want: 5},
		{name: "other case", term: "η Αθήνα", answer: "Η αθήνα", want: 4},
		{name: "accent missing", term: "ο καφές", answer: "ο καφες", want: 3},
		{name: "accent on the wrong syllable", term: "η θάλασσα", answer: "η θαλάσσα", want: 3},
		{name: "article wrong", term: "η γάτα", answer: "ο γάτα", want: 3},
		{name: "article missing", term: "το κρασί", answer: "κρασί", want: 3},
		{name: "extra article", term: "ναι", answer: "το ναι", want: 3},
		{name: "accent and article wrong", term: "το τυρί", answer: "ο τυρι", want: 3},
		{name: "one typo", term: "ο σκύλος", answer: "ο σκίλος", want: 3},
		{name: "typo and wrong article", term: "ο δρόμος", answer: "η δράμος", want: 1},
		{name: "eleventh word", term: "το ψωμί", answer: "το ψωμί", want: 5},
	}

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	reviewURL := fmt.Sprintf("/web/learning/%d/review", planID)
	wordIDs := make([]int64, len(words))
	reviews := make([]int64, len(words))
	for i, word := range words {
		wordIDs[i] = s.seedWord(ctx, planID, word.term, fmt.Sprintf("translation %d.", i))
		s.seedCard(ctx, wordIDs[i], "", fmt.Sprintf("notes %d.", i))
		reviews[i] = s.seedPlannedReview(ctx, wordIDs[i], learningDay(-len(words)+i), domain.ReviewModeSpelling)
	}

	form := url.Values{"mode": {"spelling"}, "action": {"check"}}
	for i := range 10 {
		form.Add("review_id", fmt.Sprint(reviews[i]))
	}

	s.Run("lists of 10 and 1, translations shown, terms not", func() {
		html := learningGet(r, reviewURL).Body.String()
		assert.Contains(s.T(), html, "11 left")
		assert.Contains(s.T(), html, "on paper")
		for i, word := range words {
			assert.NotContains(s.T(), html, word.term)
			if i < 10 {
				assert.Contains(s.T(), html, fmt.Sprintf("translation %d.", i))
			} else {
				assert.NotContains(s.T(), html, fmt.Sprintf("translation %d.", i))
			}
		}
	})

	s.Run("every input empty records nothing", func() {
		w := learningPost(r, reviewURL, form)
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "Type at least one word.")
		assert.Equal(s.T(), 1, s.pendingReviewCount(ctx, wordIDs[0]))
	})

	s.Run("one submit records the whole list", func() {
		for i := range 10 {
			form.Set(fmt.Sprintf("answer_%d", reviews[i]), words[i].answer)
		}
		w := learningPost(r, reviewURL, form)
		require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())
		for i := range 10 {
			stored := s.reviewByID(ctx, wordIDs[i], reviews[i])
			assert.Equal(s.T(), words[i].want, *stored.Score, words[i].name)
			assert.Equal(s.T(), domain.ReviewModeSpelling, *stored.Mode)
		}

		html := learningGet(r, w.Header().Get("Location")).Body.String()
		for i := range 10 {
			assert.Contains(s.T(), html, fmt.Sprintf("<strong>translation %d.</strong> → %s", i, words[i].term))
			if words[i].want <= 2 {
				assert.Contains(s.T(), html, fmt.Sprintf("notes %d.", i), "word card of a missed word")
			} else {
				assert.NotContains(s.T(), html, fmt.Sprintf("notes %d.", i))
			}
		}
		assert.Contains(s.T(), html, ">Next</a>")
		assert.NotContains(s.T(), html, "translation 10.", "no next review on the results page")

		html = learningGet(r, reviewURL).Body.String()
		assert.Contains(s.T(), html, "1 left")
		assert.Contains(s.T(), html, "translation 10.")
	})

	s.Run("a word scored from a photo is gone from the list", func() {
		_, _, err := learning.LogVocabularyReviews(ctx, nil, learning.LogVocabularyReviewsInput{Entries: []learning.LogVocabularyReviewEntry{{ReviewID: reviews[10], Score: 5}}})
		require.NoError(s.T(), err)
		assert.Contains(s.T(), learningGet(r, reviewURL).Body.String(), "Nothing to review right now.")
	})

	s.Run("a word due twice is listed once per page", func() {
		plan := s.seedLearningPlan(ctx, "Greek B1", domain.LearningPlanActive)
		word := s.seedWord(ctx, plan, "το νερό", "water")
		s.seedPlannedReview(ctx, word, learningDay(-1), domain.ReviewModeSpelling)
		s.seedPlannedReview(ctx, word, learningDay(0), domain.ReviewModeSpelling)
		html := learningGet(r, fmt.Sprintf("/web/learning/%d/review", plan)).Body.String()
		assert.Contains(s.T(), html, "2 left")
		assert.Equal(s.T(), 1, strings.Count(html, `name="review_id"`))
	})

	plan := s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive)
	other := s.seedWord(ctx, plan, "το γάλα", "milk")
	for _, tt := range []struct {
		name   string
		term   string
		answer string
		want   int
	}{
		{name: "first form", term: "η μητέρα, η μαμά", answer: "η μητέρα", want: 5},
		{name: "second form", term: "η μητέρα, η μαμά", answer: "η μαμά", want: 5},
		{name: "every form, as expected", term: "η μητέρα, η μαμά", answer: "η μητέρα,η μαμά", want: 5},
		{name: "adjective", term: "χοντρός, -ή, -ό", answer: "χοντρός", want: 5},
		{name: "a bare ending", term: "χοντρός, -ή, -ό", answer: "-ή", want: 1},
		{name: "masculine article", term: "ο / η ηθοποιός", answer: "ο ηθοποιός", want: 5},
		{name: "feminine article", term: "ο / η ηθοποιός", answer: "η ηθοποιός", want: 5},
		{name: "both articles, as expected", term: "ο / η ηθοποιός", answer: "ο/η ηθοποιός", want: 5},
		{name: "wrong article of two", term: "ο / η ηθοποιός", answer: "το ηθοποιός", want: 3},
		{name: "missing article of two", term: "ο / η ηθοποιός", answer: "ηθοποιός", want: 3},
		{name: "plural article missing", term: "τα γυαλιά", answer: "γυαλιά", want: 3},
		{name: "capital letters end in Σ", term: "ο δρόμος", answer: "Ο ΔΡΌΜΟΣ", want: 4},
		{name: "right by ear", term: "βλέπω", answer: "βλέπο", want: 3},
		{name: "right by ear, several letters", term: "η εθνικότητα", answer: "η αιθνηκώτιτα", want: 3},
		{name: "right by ear, wrong article", term: "ο τοίχος", answer: "το τηχως", want: 3},
		{name: "ου is a sound of its own", term: "ο τοίχος", answer: "ο τούχως", want: 1},
		{name: "αυ is a sound of its own", term: "η αυλή", answer: "η αιλι", want: 1},
		{name: "one typo in a 3-letter word", term: "το φως", answer: "το φας", want: 1},
		{name: "empty", term: "το νερό", answer: "", want: 2},
	} {
		s.Run(tt.name, func() {
			word := s.seedWord(ctx, plan, tt.term, "x")
			review := s.seedPlannedReview(ctx, word, learningDay(0), domain.ReviewModeSpelling)
			filled := s.seedPlannedReview(ctx, other, learningDay(0), domain.ReviewModeSpelling)
			form := reviewForm(domain.ReviewModeSpelling, review, "check")
			form.Add("review_id", fmt.Sprint(filled))
			form.Set(fmt.Sprintf("answer_%d", review), tt.answer)
			form.Set(fmt.Sprintf("answer_%d", filled), "το γάλα")

			w := learningPost(r, fmt.Sprintf("/web/learning/%d/review", plan), form)
			require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())
			assert.Equal(s.T(), tt.want, *s.reviewByID(ctx, word, review).Score)
		})
	}
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewSyllables() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	mother := []string{"δα", "μη", "μι", "ρα", "ρο", "τε", "τι"}

	for _, tt := range []struct {
		name      string
		term      string
		syllables []string
		article   string
		picked    string
		stress    string
		skip      bool
		want      int
	}{
		{name: "all right", term: "η μητέρα, η μαμά", syllables: mother, article: "η", picked: "1,5,3", stress: "1", want: 5},
		{name: "wrong article", term: "η μητέρα", syllables: mother, article: "ο", picked: "1,5,3", stress: "1", want: 3},
		{name: "wrong stress", term: "η μητέρα", syllables: mother, article: "η", picked: "1,5,3", stress: "2", want: 3},
		{name: "wrong article and stress", term: "η μητέρα", syllables: mother, article: "το", picked: "1,5,3", stress: "0", want: 3},
		{name: "don't know", term: "η μητέρα", syllables: mother, article: "η", picked: "1,5,3", stress: "1", skip: true, want: 2},
		{name: "wrong word", term: "η μητέρα", syllables: mother, article: "η", picked: "1,6,3", stress: "1", want: 1},
		{name: "right by ear", term: "η μητέρα", syllables: mother, article: "η", picked: "2,5,3", stress: "1", want: 3},
		{name: "right by ear, wrong stress", term: "η μητέρα", syllables: mother, article: "η", picked: "2,5,3", stress: "0", want: 3},
		{name: "incomplete word", term: "η μητέρα", syllables: mother, article: "η", picked: "1,5", stress: "1", want: 1},
		{name: "one syllable used twice", term: "η μαμά", syllables: []string{"μα", "μα", "μη"}, article: "η", picked: "0,0", stress: "1", want: 1},
		{name: "repeated syllables in order", term: "η μαμά", syllables: []string{"μα", "μα", "μη"}, article: "η", picked: "0,1", stress: "1", want: 5},
		{name: "repeated syllables interchangeable", term: "η μαμά", syllables: []string{"μα", "μα", "μη"}, article: "η", picked: "1,0", stress: "1", want: 5},
		{name: "first of two articles", term: "ο / η ηθοποιός", syllables: []string{"η", "θο", "ος", "ποι"}, article: "ο", picked: "0,1,3,2", stress: "3", want: 5},
		{name: "second of two articles", term: "ο / η ηθοποιός", syllables: []string{"η", "θο", "ος", "ποι"}, article: "η", picked: "0,1,3,2", stress: "3", want: 5},
		{name: "neither of two articles", term: "ο / η ηθοποιός", syllables: []string{"η", "θο", "ος", "ποι"}, article: "το", picked: "0,1,3,2", stress: "3", want: 3},
		{name: "no article in the term", term: "χοντρός, -ή, -ό", syllables: []string{"τρος", "χον"}, picked: "1,0", stress: "1", want: 5},
		{name: "no accent in the term", term: "το φως", syllables: []string{"σ", "φω"}, article: "το", picked: "1,0", want: 5},
		{name: "phrase", term: "καλό ταξίδι", syllables: []string{"καλη", "καλο", "ταξιδι"}, picked: "1,2", want: 5},
		{name: "whole variant", term: "ο αδελφός", syllables: []string{"αδελφη", "αδελφος", "αδερφος"}, article: "ο", picked: "1", want: 5},
	} {
		s.Run(tt.name, func() {
			plan := s.seedLearningPlan(ctx, tt.name, domain.LearningPlanActive)
			word := s.seedWord(ctx, plan, tt.term, "translation")
			s.seedCard(ctx, word, "", "", tt.syllables...)
			review := s.seedPlannedReview(ctx, word, learningDay(0), domain.ReviewModeSyllables)

			form := reviewForm(domain.ReviewModeSyllables, review, "check")
			if tt.skip {
				form.Set("action", "skip")
			}
			form.Set("article", tt.article)
			form.Set("picked", tt.picked)
			form.Set("stress", tt.stress)
			w := learningPost(r, fmt.Sprintf("/web/learning/%d/review", plan), form)
			require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())
			stored := s.reviewByID(ctx, word, review)
			assert.Equal(s.T(), tt.want, *stored.Score)
			assert.Equal(s.T(), domain.ReviewModeSyllables, *stored.Mode)
		})
	}

	// The set is stored with an accent, which the page must not show.
	seed := func(name, term string, syllables ...string) (int64, int64, string) {
		plan := s.seedLearningPlan(ctx, name, domain.LearningPlanActive)
		word := s.seedWord(ctx, plan, term, "translation")
		s.seedCard(ctx, word, "", "", syllables...)
		return word, s.seedPlannedReview(ctx, word, learningDay(0), domain.ReviewModeSyllables), fmt.Sprintf("/web/learning/%d/review", plan)
	}

	s.Run("syllables in stored order without accents", func() {
		_, _, target := seed("order", "η μητέρα", "τέ", "ρα", "μη", "δα")
		html := learningGet(r, target).Body.String()
		assert.Contains(s.T(), html, "<h2>translation</h2>")
		assert.NotContains(s.T(), html, "τέ")
		assert.NotContains(s.T(), html, "μητέρα")
		last := -1
		for _, syllable := range []string{"τε", "ρα", "μη", "δα"} {
			at := strings.Index(html, ">"+syllable+"</button>")
			assert.Greater(s.T(), at, last, syllable)
			last = at
		}
		for _, article := range []string{"ο", "η", "το"} {
			assert.Contains(s.T(), html, fmt.Sprintf(`type="radio" name="article" value="%s"`, article))
		}
		assert.Contains(s.T(), html, "data-stress")
		assert.Contains(s.T(), html, "<script>\n(() => {")
	})

	for _, tt := range []struct {
		name        string
		term        string
		syllables   []string
		wantArticle bool
		wantStress  bool
	}{
		{name: "no article", term: "χοντρός, -ή, -ό", syllables: []string{"τρος", "χον"}, wantStress: true},
		{name: "no accent", term: "το φως", syllables: []string{"σ", "φω"}, wantArticle: true},
		{name: "phrase", term: "καλό ταξίδι", syllables: []string{"καλη", "καλο", "ταξιδι"}},
		{name: "whole variant", term: "ο αδελφός", syllables: []string{"αδελφη", "αδελφος"}, wantArticle: true},
	} {
		s.Run("asked for: "+tt.name, func() {
			_, _, target := seed("asked "+tt.name, tt.term, tt.syllables...)
			html := learningGet(r, target).Body.String()
			assert.Equal(s.T(), tt.wantArticle, strings.Contains(html, `name="article"`))
			assert.Equal(s.T(), tt.wantStress, strings.Contains(html, "data-word data-stress"))
		})
	}

	for _, tt := range []struct {
		name    string
		article string
		picked  string
		stress  string
		wantErr string
	}{
		{name: "missing article", picked: "1,5,3", stress: "1", wantErr: "Pick the article."},
		{name: "missing stress", article: "η", picked: "1,5,3", wantErr: "Mark the stressed syllable."},
		{name: "nothing assembled", article: "η", wantErr: "Build the word first"},
	} {
		s.Run(tt.name+" re-renders with an error", func() {
			word, review, target := seed("error "+tt.name, "η μητέρα", mother...)
			form := reviewForm(domain.ReviewModeSyllables, review, "check")
			form.Set("article", tt.article)
			form.Set("picked", tt.picked)
			form.Set("stress", tt.stress)
			w := learningPost(r, target, form)
			assert.Equal(s.T(), http.StatusBadRequest, w.Code)
			assert.Contains(s.T(), w.Body.String(), tt.wantErr)
			assert.Contains(s.T(), w.Body.String(), fmt.Sprintf(`name="picked" value="%s"`, tt.picked), "the assembled word is kept")
			assert.Equal(s.T(), 1, s.pendingReviewCount(ctx, word))
		})
	}

	s.Run("a cleared set falls back to write_translation", func() {
		word, review, target := seed("cleared", "η μητέρα", mother...)
		_, _, err := learning.EditVocabulary(ctx, nil, learning.EditVocabularyInput{WordID: word, Syllables: []string{}})
		require.NoError(s.T(), err)

		html := learningGet(r, target).Body.String()
		assert.Contains(s.T(), html, `name="mode" value="write_translation"`)
		assert.Contains(s.T(), html, "<h2>η μητέρα</h2>")

		form := reviewForm(domain.ReviewModeWriteTranslation, review, "check")
		form.Set(fmt.Sprintf("answer_%d", review), "translation")
		require.Equal(s.T(), http.StatusSeeOther, learningPost(r, target, form).Code)
		stored := s.reviewByID(ctx, word, review)
		assert.Equal(s.T(), 5, *stored.Score)
		assert.Equal(s.T(), domain.ReviewModeWriteTranslation, *stored.Mode)
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewHint() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	seed := func(name, hint string, mode domain.VocabularyReviewMode) (int64, int64, string) {
		plan := s.seedLearningPlan(ctx, name, domain.LearningPlanActive)
		word := s.seedWord(ctx, plan, "το νερό", "water")
		s.seedCard(ctx, word, hint, "", "νε", "ρο")
		return word, s.seedPlannedReview(ctx, word, learningDay(0), mode), fmt.Sprintf("/web/learning/%d/review", plan)
	}

	for _, mode := range []domain.VocabularyReviewMode{domain.ReviewModeWriteTranslation, domain.ReviewModeSyllables, domain.ReviewModeSpelling} {
		s.Run(string(mode)+": button only for a word with a hint, ?hint= shows it", func() {
			_, _, target := seed("without "+string(mode), "", mode)
			assert.NotContains(s.T(), learningGet(r, target).Body.String(), ">Hint</button>")

			_, review, target := seed("with "+string(mode), "you drink it", mode)
			html := learningGet(r, target).Body.String()
			assert.Contains(s.T(), html, fmt.Sprintf(`name="hint" value="%d" class="outline secondary">Hint</button>`, review))
			assert.NotContains(s.T(), html, "you drink it")

			html = learningGet(r, fmt.Sprintf("%s?hint=%d", target, review)).Body.String()
			assert.Contains(s.T(), html, "Hint: you drink it")
			assert.Contains(s.T(), html, fmt.Sprintf(`type="hidden" name="hint" value="%d"`, review))
			assert.NotContains(s.T(), html, ">Hint</button>")
		})
	}

	for _, tt := range []struct {
		name   string
		mode   domain.VocabularyReviewMode
		answer url.Values
		want   int
	}{
		{name: "right translation", mode: domain.ReviewModeWriteTranslation, answer: url.Values{"answer": {"water"}}, want: 3},
		{name: "wrong translation", mode: domain.ReviewModeWriteTranslation, answer: url.Values{"answer": {"bread"}}, want: 1},
		{name: "right syllables", mode: domain.ReviewModeSyllables, answer: url.Values{"article": {"το"}, "picked": {"0,1"}, "stress": {"1"}}, want: 3},
		{name: "wrong syllables", mode: domain.ReviewModeSyllables, answer: url.Values{"article": {"το"}, "picked": {"1,0"}, "stress": {"1"}}, want: 1},
	} {
		s.Run(tt.name+" with the hint", func() {
			word, review, target := seed(tt.name, "you drink it", tt.mode)
			form := reviewForm(tt.mode, review, "check")
			for key, values := range tt.answer {
				if key == "answer" {
					key = fmt.Sprintf("answer_%d", review)
				}
				form[key] = values
			}
			form.Set("hint", fmt.Sprint(review))
			require.Equal(s.T(), http.StatusSeeOther, learningPost(r, target, form).Code)
			assert.Equal(s.T(), tt.want, *s.reviewByID(ctx, word, review).Score)
		})
	}

	s.Run("spelling: only the hinted word is capped, typed answers are kept", func() {
		word, review, target := seed("spelling list", "you drink it", domain.ReviewModeSpelling)
		plan := s.learningWord(ctx, word).LearningPlanID
		milk := s.seedWord(ctx, plan, "το γάλα", "milk")
		s.seedCard(ctx, milk, "white one", "")
		milkReview := s.seedPlannedReview(ctx, milk, learningDay(0), domain.ReviewModeSpelling)

		form := reviewForm(domain.ReviewModeSpelling, review, "check")
		form.Add("review_id", fmt.Sprint(milkReview))
		form.Set(fmt.Sprintf("answer_%d", review), "το νερό")
		form.Set(fmt.Sprintf("answer_%d", milkReview), "το γάλα")
		form.Set("hint", fmt.Sprint(review))

		html := learningGet(r, target+"?"+form.Encode()).Body.String()
		assert.Contains(s.T(), html, `value="το νερό"`)
		assert.Contains(s.T(), html, `value="το γάλα"`)
		assert.Contains(s.T(), html, "you drink it")
		assert.NotContains(s.T(), html, "white one")

		require.Equal(s.T(), http.StatusSeeOther, learningPost(r, target, form).Code)
		assert.Equal(s.T(), 3, *s.reviewByID(ctx, word, review).Score)
		assert.Equal(s.T(), 5, *s.reviewByID(ctx, milk, milkReview).Score)
	})

	s.Run("syllables: the assembled word is kept", func() {
		_, review, target := seed("kept syllables", "you drink it", domain.ReviewModeSyllables)
		html := learningGet(r, fmt.Sprintf("%s?review_id=%d&hint=%d&article=%s&picked=0,1&stress=1", target, review, review, url.QueryEscape("το"))).Body.String()
		assert.Contains(s.T(), html, `name="picked" value="0,1"`)
		assert.Contains(s.T(), html, `name="stress" value="1"`)
		assert.Contains(s.T(), html, `value="το" checked`)
	})

	s.Run("hint of another review ignored", func() {
		_, other, _ := seed("another", "another hint", domain.ReviewModeWriteTranslation)
		_, _, target := seed("ignored", "you drink it", domain.ReviewModeWriteTranslation)
		html := learningGet(r, fmt.Sprintf("%s?hint=%d", target, other)).Body.String()
		assert.NotContains(s.T(), html, "another hint")
		assert.NotContains(s.T(), html, "you drink it")
		assert.Contains(s.T(), html, ">Hint</button>")
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewWordCard() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	for _, tt := range []struct {
		name     string
		answer   string
		wantCard bool
		verdict  string
	}{
		{name: "score 1", answer: "bread", wantCard: true, verdict: "Wrong (1)"},
		{name: "score 2", answer: "", wantCard: true, verdict: "Didn&#39;t know (2)"},
		{name: "score 3", answer: "wator", verdict: "(3)"},
		{name: "score 4", answer: "Water", verdict: "(4)"},
		{name: "score 5", answer: "water", verdict: "Right (5)"},
	} {
		s.Run(tt.name, func() {
			plan := s.seedLearningPlan(ctx, tt.name, domain.LearningPlanActive)
			target := fmt.Sprintf("/web/learning/%d/review", plan)
			word := s.seedWord(ctx, plan, "νερό", "water")
			s.seedCard(ctx, word, "you drink it", "set: food")
			review := s.seedPlannedReview(ctx, word, learningDay(-1), domain.ReviewModeWriteTranslation)
			s.seedPlannedReview(ctx, s.seedWord(ctx, plan, "επόμενο", "next one"), learningDay(0), domain.ReviewModeWriteTranslation)

			form := reviewForm(domain.ReviewModeWriteTranslation, review, "check")
			form.Set(fmt.Sprintf("answer_%d", review), tt.answer)
			w := learningPost(r, target, form)
			require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())

			html := learningGet(r, w.Header().Get("Location")).Body.String()
			assert.Contains(s.T(), html, tt.verdict)
			if tt.wantCard {
				assert.Contains(s.T(), html, "<h2>νερό</h2>")
				assert.Contains(s.T(), html, "<strong>water</strong>")
				assert.Contains(s.T(), html, "you drink it")
				assert.Contains(s.T(), html, "set: food")
				assert.Contains(s.T(), html, ">Next</a>")
				assert.NotContains(s.T(), html, "επόμενο")
			} else {
				assert.Contains(s.T(), html, "<strong>νερό</strong> → water")
				assert.NotContains(s.T(), html, "set: food")
				assert.NotContains(s.T(), html, ">Next</a>")
				assert.Contains(s.T(), html, "<h2>επόμενο</h2>")
			}
		})
	}

	s.Run("empty hint and notes left out", func() {
		plan := s.seedLearningPlan(ctx, "bare", domain.LearningPlanActive)
		review := s.seedPlannedReview(ctx, s.seedWord(ctx, plan, "νερό", "water"), learningDay(0), domain.ReviewModeWriteTranslation)
		target := fmt.Sprintf("/web/learning/%d/review", plan)
		w := learningPost(r, target, reviewForm(domain.ReviewModeWriteTranslation, review, "skip"))
		html := learningGet(r, w.Header().Get("Location")).Body.String()
		assert.Contains(s.T(), html, "<p><strong>water</strong></p>\n</article>")
	})

	s.Run("reviews of another plan and user ignored", func() {
		plan := s.seedLearningPlan(ctx, "mine", domain.LearningPlanActive)
		otherPlan := s.seedLearningPlan(ctx, "other plan", domain.LearningPlanActive)
		otherCtx := s.otherUserContext(ctx)
		foreignPlan := s.seedLearningPlan(otherCtx, "foreign", domain.LearningPlanActive)

		done := func(ctx context.Context, plan int64) int64 {
			review := s.seedPlannedReview(ctx, s.seedWord(ctx, plan, "ξένο", "foreign word"), learningDay(0), domain.ReviewModeWriteTranslation)
			require.NoError(s.T(), s.Repo().RecordVocabularyReviews(ctx, gateways.UserIDFromContext(ctx), []domain.VocabularyReviewResult{
				{ReviewID: review, Score: 2, Mode: domain.ReviewModeWriteTranslation, ReviewedAt: time.Now()},
			}))
			return review
		}
		for _, review := range []int64{done(ctx, otherPlan), done(otherCtx, foreignPlan)} {
			w := learningGet(r, fmt.Sprintf("/web/learning/%d/review?last=%d", plan, review))
			require.Equal(s.T(), http.StatusOK, w.Code)
			assert.NotContains(s.T(), w.Body.String(), "ξένο")
			assert.Contains(s.T(), w.Body.String(), "Nothing to review right now.")
		}
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewYourAnswer() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	for _, tt := range []struct {
		name   string
		mode   domain.VocabularyReviewMode
		action string
		answer url.Values
		want   string // empty = not shown
	}{
		{name: "translation, score 1", mode: domain.ReviewModeWriteTranslation, answer: url.Values{"answer": {"bread & <b>salt</b>"}}, want: "bread &amp; &lt;b&gt;salt&lt;/b&gt;"},
		{name: "translation, score 3", mode: domain.ReviewModeWriteTranslation, answer: url.Values{"answer": {"mothar"}}, want: "mothar"},
		{name: "translation, score 4", mode: domain.ReviewModeWriteTranslation, answer: url.Values{"answer": {"Mother"}}, want: "Mother"},
		{name: "translation, score 5", mode: domain.ReviewModeWriteTranslation, answer: url.Values{"answer": {"mother"}}},
		{name: "translation, don't know", mode: domain.ReviewModeWriteTranslation, action: "skip", answer: url.Values{"answer": {"bread"}}},
		{name: "syllables, score 1", mode: domain.ReviewModeSyllables, answer: url.Values{"article": {"η"}, "picked": {"0,4,3"}, "stress": {"1"}}, want: "η μη·´τι·ρα"},
		{name: "syllables, score 3", mode: domain.ReviewModeSyllables, answer: url.Values{"article": {"ο"}, "picked": {"1,2,3"}, "stress": {"0"}}, want: "ο ´μι·τε·ρα"},
		{name: "syllables, score 5", mode: domain.ReviewModeSyllables, answer: url.Values{"article": {"η"}, "picked": {"0,2,3"}, "stress": {"1"}}},
		{name: "spelling, score 1", mode: domain.ReviewModeSpelling, answer: url.Values{"answer": {"το νερό"}}, want: "το νερό"},
		{name: "spelling, score 3", mode: domain.ReviewModeSpelling, answer: url.Values{"answer": {"η μιτέρα"}}, want: "η μιτέρα"},
		{name: "spelling, score 5", mode: domain.ReviewModeSpelling, answer: url.Values{"answer": {"η μητέρα"}}},
	} {
		s.Run(tt.name, func() {
			plan := s.seedLearningPlan(ctx, tt.name, domain.LearningPlanActive)
			word := s.seedWord(ctx, plan, "η μητέρα", "mother")
			s.seedCard(ctx, word, "", "", "μη", "μι", "τε", "ρα", "τι")
			review := s.seedPlannedReview(ctx, word, learningDay(0), tt.mode)

			action := "check"
			if tt.action != "" {
				action = tt.action
			}
			form := reviewForm(tt.mode, review, action)
			for key, values := range tt.answer {
				if key == "answer" {
					key = fmt.Sprintf("answer_%d", review)
				}
				form[key] = values
			}
			w := learningPost(r, fmt.Sprintf("/web/learning/%d/review", plan), form)
			require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())

			html := learningGet(r, w.Header().Get("Location")).Body.String()
			if tt.want == "" {
				assert.NotContains(s.T(), html, "Your answer")
			} else {
				assert.Equal(s.T(), 1, strings.Count(html, "Your answer: "+tt.want+"<"), html)
			}
		})
	}

	s.Run("empty input of a spelling list, and an answer outside ?last=", func() {
		plan := s.seedLearningPlan(ctx, "list", domain.LearningPlanActive)
		target := fmt.Sprintf("/web/learning/%d/review", plan)
		wrong := s.seedPlannedReview(ctx, s.seedWord(ctx, plan, "το νερό", "water"), learningDay(0), domain.ReviewModeSpelling)
		empty := s.seedPlannedReview(ctx, s.seedWord(ctx, plan, "το γάλα", "milk"), learningDay(0), domain.ReviewModeSpelling)
		form := reviewForm(domain.ReviewModeSpelling, wrong, "check")
		form.Add("review_id", fmt.Sprint(empty))
		form.Set(fmt.Sprintf("answer_%d", wrong), "το ψωμί")

		w := learningPost(r, target, form)
		require.Equal(s.T(), http.StatusSeeOther, w.Code, w.Body.String())
		html := learningGet(r, w.Header().Get("Location")).Body.String()
		assert.Equal(s.T(), 1, strings.Count(html, "Your answer"))
		assert.Contains(s.T(), html, "Your answer: το ψωμί")

		html = learningGet(r, fmt.Sprintf("%s?last=%d&answer_%d=other", target, empty, wrong)).Body.String()
		assert.NotContains(s.T(), html, "Your answer")
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_ReviewErrors() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	reviewURL := fmt.Sprintf("/web/learning/%d/review", planID)
	word := s.seedWord(ctx, planID, "νερό", "вода")
	due := s.seedPlannedReview(ctx, word, learningDay(0), domain.ReviewModeFlashcard)
	notDue := s.seedPlannedReview(ctx, word, learningDay(1), domain.ReviewModeFlashcard)
	scored := s.seedScoredReview(ctx, word, 4, time.Now())

	otherPlan := s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive)
	outsideWord := s.seedWord(ctx, otherPlan, "γάλα", "молоко")
	outside := s.seedPlannedReview(ctx, outsideWord, learningDay(0), domain.ReviewModeFlashcard)

	otherCtx := s.otherUserContext(ctx)
	foreignPlan := s.seedLearningPlan(otherCtx, "Other", domain.LearningPlanActive)
	foreignWord := s.seedWord(otherCtx, foreignPlan, "x", "y")
	foreignReview := s.seedPlannedReview(otherCtx, foreignWord, learningDay(0), domain.ReviewModeFlashcard)

	for _, tt := range []struct {
		name    string
		form    url.Values
		wantErr string
	}{
		{name: "review with a score", form: reviewForm(domain.ReviewModeFlashcard, scored, "forgot"), wantErr: "already reviewed"},
		{name: "review not due yet", form: reviewForm(domain.ReviewModeFlashcard, notDue, "remember"), wantErr: "not due yet"},
		{name: "unknown button", form: reviewForm(domain.ReviewModeFlashcard, due, "check"), wantErr: "Unknown answer button."},
		{name: "another mode", form: reviewForm(domain.ReviewModeSpelling, due, "check"), wantErr: "planned in another mode"},
	} {
		s.Run(tt.name+" re-renders with an error", func() {
			w := learningPost(r, reviewURL, tt.form)
			assert.Equal(s.T(), http.StatusBadRequest, w.Code)
			assert.Contains(s.T(), w.Body.String(), `role="alert"`)
			assert.Contains(s.T(), w.Body.String(), tt.wantErr)
			assert.Contains(s.T(), w.Body.String(), "<h2>νερό</h2>", "the due review is shown")
			assert.Equal(s.T(), 2, s.pendingReviewCount(ctx, word), "nothing changes")
			assert.Equal(s.T(), 4, *s.reviewByID(ctx, word, scored).Score)
		})
	}

	for _, tt := range []struct {
		name   string
		plan   int64
		review int64
	}{
		{name: "review of a word outside the plan", plan: planID, review: outside},
		{name: "foreign review", plan: planID, review: foreignReview},
		{name: "foreign plan", plan: foreignPlan, review: foreignReview},
	} {
		s.Run(tt.name+" 404s", func() {
			w := learningPost(r, fmt.Sprintf("/web/learning/%d/review", tt.plan), reviewForm(domain.ReviewModeFlashcard, tt.review, "remember"))
			assert.Equal(s.T(), http.StatusNotFound, w.Code)
		})
	}
	assert.Equal(s.T(), 1, s.pendingReviewCount(ctx, outsideWord), "nothing recorded")
	assert.Equal(s.T(), 1, s.pendingReviewCount(otherCtx, foreignWord), "nothing recorded")

	s.Run("foreign plan page 404s", func() {
		assert.Equal(s.T(), http.StatusNotFound, learningGet(r, fmt.Sprintf("/web/learning/%d/review", foreignPlan)).Code)
	})

	// The real routes, so that a leftover /review/:mode would be caught.
	router := gin.New()
	web.Register(router, s.Repo(), nil, false)
	for _, mode := range []string{"flashcard", "pairs", "write_translation", "write_term"} {
		s.Run("old URL of "+mode+" 404s", func() {
			assert.Equal(s.T(), http.StatusNotFound, learningGet(router, reviewURL+"/"+mode).Code)
			assert.Equal(s.T(), http.StatusNotFound, learningPost(router, reviewURL+"/"+mode, nil).Code)
		})
	}
}

func (s *IntegrationTestSuite) pendingReviewCount(ctx context.Context, wordID int64) int {
	pending := 0
	for _, r := range s.wordReviews(ctx, wordID) {
		if r.Score == nil {
			pending++
		}
	}
	return pending
}

func (s *IntegrationTestSuite) TestLearningWeb_VocabularyList() {
	ctx := s.Context()
	now := time.Now()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	vocabURL := fmt.Sprintf("/web/learning/%d/vocabulary", planID)

	s.Run("empty state", func() {
		html := learningGet(r, vocabURL).Body.String()
		assert.Contains(s.T(), html, "No words yet.")
	})

	older := s.seedWordAt(ctx, planID, "νερό", "water", now.Add(-2*time.Hour))
	for i := range 4 {
		s.seedScoredReview(ctx, older, 5, now.AddDate(0, 0, -51).Add(time.Duration(i-3)*time.Minute))
	}
	s.seedPendingReview(ctx, older, learningDay(2))
	newer := s.seedWordAt(ctx, planID, "ψωμί", "bread", now.Add(-time.Hour))

	otherPlan := s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive)
	s.seedWord(ctx, otherPlan, "γάλα", "milk")

	otherCtx := s.otherUserContext(ctx)
	foreign := s.seedLearningPlan(otherCtx, "Other", domain.LearningPlanActive)

	s.Run("newest first with mastery, uncertainty, last score and next review", func() {
		w := learningGet(r, vocabURL)
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()

		newerIdx := strings.Index(html, fmt.Sprintf(`<a href="%s/%d">ψωμί</a>`, vocabURL, newer))
		olderIdx := strings.Index(html, fmt.Sprintf(`<a href="%s/%d">νερό</a>`, vocabURL, older))
		require.Greater(s.T(), newerIdx, -1)
		require.Greater(s.T(), olderIdx, newerIdx)

		assert.Contains(s.T(), html, "80% (−20%)")
		assert.Contains(s.T(), html, ">50%</td>")
		assert.Contains(s.T(), html, ">5</td>")
		assert.Contains(s.T(), html, learningDate(2))
		assert.NotContains(s.T(), html, "γάλα")
	})

	s.Run("51 words split into two pages", func() {
		for i := range 49 {
			s.seedWordAt(ctx, planID, fmt.Sprintf("word %02d", i), "x", now.Add(time.Duration(i)*time.Minute))
		}
		first := learningGet(r, vocabURL).Body.String()
		assert.Contains(s.T(), first, "word 48")
		assert.NotContains(s.T(), first, "νερό")

		second := learningGet(r, vocabURL+"?page=2").Body.String()
		assert.Contains(s.T(), second, "νερό")
		assert.NotContains(s.T(), second, "word 48")
	})

	s.Run("foreign plan 404s", func() {
		assert.Equal(s.T(), http.StatusNotFound, learningGet(r, fmt.Sprintf("/web/learning/%d/vocabulary", foreign)).Code)
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_VocabularySearch() {
	ctx := s.Context()
	now := time.Now()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	vocabURL := fmt.Sprintf("/web/learning/%d/vocabulary", planID)
	water := s.seedWordAt(ctx, planID, "νερό", "Water", now.Add(-3*time.Hour))
	_, _, err := learning.EditVocabulary(ctx, nil, learning.EditVocabularyInput{WordID: water, Notes: util.Ptr("a drink")})
	require.NoError(s.T(), err)
	milk := s.seedWordAt(ctx, planID, "γάλα", "milk", now.Add(-time.Hour))
	_, _, err = learning.EditVocabulary(ctx, nil, learning.EditVocabularyInput{WordID: milk, Notes: util.Ptr("white DRINK")})
	require.NoError(s.T(), err)
	s.seedWord(ctx, planID, "ψωμί", "bread")

	otherPlan := s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive)
	s.seedWord(ctx, otherPlan, "καταρράκτης", "waterfall")

	s.Run("two phrases ranked by match count", func() {
		w := learningGet(r, vocabURL+"?q="+url.QueryEscape("water, drink"))
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()

		waterIdx := strings.Index(html, ">νερό</a>")
		milkIdx := strings.Index(html, ">γάλα</a>")
		require.Greater(s.T(), waterIdx, -1)
		require.Greater(s.T(), milkIdx, waterIdx)
		assert.NotContains(s.T(), html, "ψωμί")
		assert.NotContains(s.T(), html, "waterfall")
	})

	s.Run("more than 5 phrases shows an error", func() {
		w := learningGet(r, vocabURL+"?q="+url.QueryEscape("a,b,c,d,e,f"))
		assert.Equal(s.T(), http.StatusBadRequest, w.Code)
		assert.Contains(s.T(), w.Body.String(), "maximum 5 comma-separated phrases")
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_VocabularyAdd() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	vocabURL := fmt.Sprintf("/web/learning/%d/vocabulary", planID)
	skill := s.seedSkill(ctx, planID, "food")
	otherPlanSkill := s.seedSkill(ctx, s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive), "food")

	otherCtx := s.otherUserContext(ctx)
	foreign := s.seedLearningPlan(otherCtx, "Other", domain.LearningPlanActive)

	s.Run("word saved with 0% mastery and no reviews", func() {
		w := learningPost(r, vocabURL, url.Values{"term": {"νερό"}, "translation": {"water"}, "notes": {"neuter"}, "skill_id": {""}})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), vocabURL, w.Header().Get("Location"))

		words, err := s.Repo().SearchVocabulary(ctx, domain.VocabularySearchFilter{UserID: gateways.UserIDFromContext(ctx), Query: "νερό", LearningPlanID: &planID})
		require.NoError(s.T(), err)
		require.Len(s.T(), words, 1)
		w0 := s.learningWord(ctx, words[0].ID)
		assert.Equal(s.T(), "neuter", *w0.Notes)
		assert.Nil(s.T(), w0.SkillID)
		assert.Equal(s.T(), 0, w0.Mastery)
		assert.Empty(s.T(), s.wordReviews(ctx, w0.ID))
	})

	s.Run("with a skill", func() {
		w := learningPost(r, vocabURL, url.Values{"term": {"ψωμί"}, "translation": {"bread"}, "skill_id": {fmt.Sprint(skill)}})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)

		words, err := s.Repo().SearchVocabulary(ctx, domain.VocabularySearchFilter{UserID: gateways.UserIDFromContext(ctx), Query: "ψωμί"})
		require.NoError(s.T(), err)
		require.Len(s.T(), words, 1)
		assert.Equal(s.T(), skill, *words[0].SkillID)
	})

	for _, tt := range []struct {
		name    string
		form    url.Values
		wantErr string
	}{
		{name: "empty term", form: url.Values{"term": {" "}, "translation": {"typed translation"}}, wantErr: "term is required"},
		{name: "empty translation", form: url.Values{"term": {"typed term"}, "translation": {""}}, wantErr: "translation is required"},
		{name: "duplicate term", form: url.Values{"term": {"ΝΕΡΌ"}, "translation": {"typed translation"}}, wantErr: "already in the plan"},
		{name: "skill of another plan", form: url.Values{"term": {"typed term"}, "translation": {"typed translation"}, "skill_id": {fmt.Sprint(otherPlanSkill)}}, wantErr: "not found in this plan"},
	} {
		s.Run(tt.name+" re-renders with an error", func() {
			before := s.countPlanWords(ctx, planID)
			w := learningPost(r, vocabURL, tt.form)
			assert.Equal(s.T(), http.StatusBadRequest, w.Code)
			html := w.Body.String()
			assert.Contains(s.T(), html, tt.wantErr)
			assert.Contains(s.T(), html, "typed ", "typed values kept")
			assert.Equal(s.T(), before, s.countPlanWords(ctx, planID))
		})
	}

	s.Run("foreign plan 404s", func() {
		w := learningPost(r, fmt.Sprintf("/web/learning/%d/vocabulary", foreign), url.Values{"term": {"x"}, "translation": {"y"}})
		assert.Equal(s.T(), http.StatusNotFound, w.Code)
	})
}

func (s *IntegrationTestSuite) TestLearningWeb_VocabularyEdit() {
	ctx := s.Context()
	now := time.Now()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	vocabURL := fmt.Sprintf("/web/learning/%d/vocabulary", planID)
	skill := s.seedSkill(ctx, planID, "food")
	word := s.seedWord(ctx, planID, "νερο", "water")
	_, _, err := learning.EditVocabulary(ctx, nil, learning.EditVocabularyInput{WordID: word, Notes: util.Ptr("neuter"), SkillID: &skill})
	require.NoError(s.T(), err)
	s.seedCard(ctx, word, "you drink it", "", "νε", "ρο", "ρα")
	s.seedScoredReview(ctx, word, 5, now.AddDate(0, 0, -3))
	pairs := s.seedPendingReview(ctx, word, learningDay(-2))
	require.NoError(s.T(), s.Repo().RecordVocabularyReviews(ctx, gateways.UserIDFromContext(ctx), []domain.VocabularyReviewResult{
		{ReviewID: pairs, Score: 2, Mode: domain.ReviewModePairs, ReviewedAt: now.AddDate(0, 0, -1)},
	}))
	s.seedWord(ctx, planID, "ψωμί", "bread")
	wordURL := fmt.Sprintf("%s/%d", vocabURL, word)

	outside := s.seedWord(ctx, s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive), "γάλα", "milk")

	otherCtx := s.otherUserContext(ctx)
	foreignPlan := s.seedLearningPlan(otherCtx, "Other", domain.LearningPlanActive)
	foreignWord := s.seedWord(otherCtx, foreignPlan, "x", "y")

	s.Run("page shows values, mastery and history newest first", func() {
		w := learningGet(r, wordURL)
		require.Equal(s.T(), http.StatusOK, w.Code)
		html := w.Body.String()

		assert.Contains(s.T(), html, `value="νερο"`)
		assert.Contains(s.T(), html, `value="water"`)
		assert.Contains(s.T(), html, "neuter</textarea>")
		assert.Contains(s.T(), html, fmt.Sprintf(`<option value="%d" selected>food</option>`, skill))
		assert.Contains(s.T(), html, `value="you drink it"`)
		assert.Contains(s.T(), html, `value="νε, ρο, ρα"`)
		assert.Contains(s.T(), html, ">Pairs</td>", "the retired mode keeps its label")
		assert.Contains(s.T(), html, "Mastery 10%")
		assert.Contains(s.T(), html, fmt.Sprintf(`action="%s/delete"`, wordURL))
		assert.Less(s.T(), strings.Index(html, now.AddDate(0, 0, -1).In(nicosia).Format("2006-01-02")), strings.Index(html, now.AddDate(0, 0, -3).In(nicosia).Format("2006-01-02")))
	})

	s.Run("saving changes fields and keeps reviews", func() {
		w := learningPost(r, wordURL, url.Values{"term": {"νερό"}, "translation": {"water (n.)"}, "notes": {"το νερό"}, "skill_id": {fmt.Sprint(skill)}, "hint": {"wet"}, "syllables": {"ρο,νε , δα"}})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), vocabURL, w.Header().Get("Location"))

		stored := s.learningWord(ctx, word)
		assert.Equal(s.T(), "νερό", stored.Term)
		assert.Equal(s.T(), "water (n.)", stored.Translation)
		assert.Equal(s.T(), "το νερό", *stored.Notes)
		assert.Equal(s.T(), "wet", *stored.Hint)
		assert.Equal(s.T(), []string{"ρο", "νε", "δα"}, stored.Syllables)
		assert.Len(s.T(), s.wordReviews(ctx, word), 2)
	})

	for _, tt := range []struct {
		name    string
		form    url.Values
		wantErr string
	}{
		{name: "empty term", form: url.Values{"term": {""}, "translation": {"water"}}, wantErr: "term cannot be empty"},
		{name: "syllables that don't assemble", form: url.Values{"term": {"νερό"}, "translation": {"changed"}, "syllables": {"νε, ρα"}}, wantErr: "cannot be assembled"},
		{name: "duplicate term", form: url.Values{"term": {"ψωμί"}, "translation": {"water"}}, wantErr: "already in the plan"},
	} {
		s.Run(tt.name+" re-renders with an error", func() {
			w := learningPost(r, wordURL, tt.form)
			assert.Equal(s.T(), http.StatusBadRequest, w.Code)
			assert.Contains(s.T(), w.Body.String(), tt.wantErr)
			stored := s.learningWord(ctx, word)
			assert.Equal(s.T(), "νερό", stored.Term)
			assert.NotEqual(s.T(), "changed", stored.Translation)
			assert.NotEmpty(s.T(), stored.Syllables)
		})
	}

	s.Run("empty notes, hint, syllables and No skill clear those fields", func() {
		w := learningPost(r, wordURL, url.Values{"term": {"νερό"}, "translation": {"water"}, "notes": {""}, "skill_id": {""}, "hint": {""}, "syllables": {" "}})
		require.Equal(s.T(), http.StatusSeeOther, w.Code)

		stored := s.learningWord(ctx, word)
		assert.Nil(s.T(), stored.Notes)
		assert.Nil(s.T(), stored.SkillID)
		assert.Nil(s.T(), stored.Hint)
		assert.Nil(s.T(), stored.Syllables)
	})

	for name, target := range map[string]string{
		"word outside the plan": fmt.Sprintf("%s/%d", vocabURL, outside),
		"foreign word":          fmt.Sprintf("%s/%d", vocabURL, foreignWord),
		"foreign plan":          fmt.Sprintf("/web/learning/%d/vocabulary/%d", foreignPlan, foreignWord),
	} {
		s.Run(name+" 404s", func() {
			assert.Equal(s.T(), http.StatusNotFound, learningGet(r, target).Code)
			assert.Equal(s.T(), http.StatusNotFound, learningPost(r, target, url.Values{"term": {"z"}, "translation": {"z"}}).Code)
		})
	}
}

func (s *IntegrationTestSuite) TestLearningWeb_VocabularyDelete() {
	ctx := s.Context()
	r := s.learningRouter(ctx)

	planID := s.seedLearningPlan(ctx, "Greek A1", domain.LearningPlanActive)
	vocabURL := fmt.Sprintf("/web/learning/%d/vocabulary", planID)
	word := s.seedWord(ctx, planID, "νερό", "water")
	s.seedScoredReview(ctx, word, 5, time.Now())
	s.seedPendingReview(ctx, word, learningDay(1))

	otherPlan := s.seedLearningPlan(ctx, "Greek A2", domain.LearningPlanActive)
	outside := s.seedWord(ctx, otherPlan, "γάλα", "milk")

	otherCtx := s.otherUserContext(ctx)
	foreignWord := s.seedWord(otherCtx, s.seedLearningPlan(otherCtx, "Other", domain.LearningPlanActive), "x", "y")

	s.Run("word and its reviews deleted", func() {
		w := learningPost(r, fmt.Sprintf("%s/%d/delete", vocabURL, word), nil)
		require.Equal(s.T(), http.StatusSeeOther, w.Code)
		assert.Equal(s.T(), vocabURL, w.Header().Get("Location"))
		assert.Equal(s.T(), 0, s.countPlanWords(ctx, planID))
		assert.Empty(s.T(), s.wordReviews(ctx, word))
	})

	s.Run("word outside the plan 404s, deleting nothing", func() {
		w := learningPost(r, fmt.Sprintf("%s/%d/delete", vocabURL, outside), nil)
		assert.Equal(s.T(), http.StatusNotFound, w.Code)
		assert.Equal(s.T(), 1, s.countPlanWords(ctx, otherPlan))
	})

	s.Run("foreign word 404s, deleting nothing", func() {
		w := learningPost(r, fmt.Sprintf("%s/%d/delete", vocabURL, foreignWord), nil)
		assert.Equal(s.T(), http.StatusNotFound, w.Code)
		words, err := s.Repo().ListVocabulary(otherCtx, domain.VocabularyFilter{UserID: gateways.UserIDFromContext(otherCtx), IDs: []int64{foreignWord}})
		require.NoError(s.T(), err)
		assert.Len(s.T(), words, 1)
	})
}
