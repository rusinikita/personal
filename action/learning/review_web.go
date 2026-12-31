package learning

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"personal/domain"
	"personal/gateways"
	"personal/util"
)

// spellingListSize is the most words on one spelling page.
const spellingListSize = 10

var reviewModeLabels = map[domain.VocabularyReviewMode]string{
	domain.ReviewModeFlashcard:        "Flashcard",
	domain.ReviewModeWriteTranslation: "Write translation",
	domain.ReviewModeSyllables:        "Syllables",
	domain.ReviewModeSpelling:         "Spelling",
	domain.ReviewModeExercise:         "Exercise",
	domain.ReviewModePairs:            "Pairs",
}

// almostVerdicts tell what a score of 3 may mean in each mode.
var almostVerdicts = map[domain.VocabularyReviewMode]string{
	domain.ReviewModeWriteTranslation: "One typo, or the hint was open",
	domain.ReviewModeSyllables:        "Article, stress or spelling, or the hint was open",
	domain.ReviewModeSpelling:         "Accent, article or spelling, or the hint was open",
}

type reviewPageData struct {
	BackURL   string
	ActionURL string
	ModeLabel string
	Error     string
	Left      int
	Lines     []resultLine
	Cards     []wordCard
	Stop      bool // the results are the page, with «Next» instead of a review
	Mode      string
	Items     []reviewItem // one review, or up to spellingListSize in spelling
	Syllables *syllablesView
}

// reviewItem is one review on the page; Prompt is the term or, in syllables and spelling, the translation.
type reviewItem struct {
	ReviewID int64
	Prompt   string
	Hint     string
	HintOpen bool
	Answer   string
	Card     *wordCard // the opened card of a flashcard
}

type syllablesView struct {
	Articles  []articleOption
	Syllables []string
	AskStress bool
	Picked    string // comma-separated indexes in Syllables
	Stress    string // position in Picked
}

type articleOption struct {
	Article string
	Checked bool
}

// resultLine is the result of a just-checked review.
type resultLine struct {
	Prompt   string
	Expected string
	Answer   string
	Verdict  string
	Score    int
}

type wordCard struct {
	Term        string
	Translation string
	Answer      string
	Hint        string
	Notes       []string
	Verdict     string
	Score       int
}

// The spelling form starts with a disabled submit button: it is the form's
// default one, so Enter in an input neither checks a half-filled list nor opens a hint.
const reviewPageSrc = `{{define "hint"}}{{if .HintOpen}}<input type="hidden" name="hint" value="{{.ReviewID}}">
<p><small>Hint: {{.Hint}}</small></p>
{{end}}{{end}}

{{define "hintButton"}}{{if and .Hint (not .HintOpen)}}<button type="submit" formmethod="get" formnovalidate name="hint" value="{{.ReviewID}}" class="outline secondary">Hint</button>
{{end}}{{end}}

{{define "cardBody"}}<h2>{{.Term}}</h2>
<p><strong>{{.Translation}}</strong></p>
{{if .Answer}}<p>Your answer: {{.Answer}}</p>
{{end}}{{if .Hint}}<p><small>Hint: {{.Hint}}</small></p>
{{end}}{{if .Notes}}<p>{{template "lines" .Notes}}</p>
{{end}}{{end}}

{{define "review"}}<p><a href="{{.BackURL}}">← Plan</a>{{if .ModeLabel}} · {{.ModeLabel}}{{end}}{{if .Left}} · {{.Left}} left{{end}}</p>
{{if .Error}}<p role="alert"><mark>{{.Error}}</mark></p>
{{end}}{{if .Lines}}<article>
<header><small>{{if .Stop}}Results{{else}}Last answer{{end}}</small></header>
{{range .Lines}}<p><strong>{{.Prompt}}</strong> → {{.Expected}}<br>{{if .Answer}}Your answer: {{.Answer}}<br>{{end}}<small>{{.Verdict}} ({{.Score}})</small></p>
{{end}}</article>
{{end}}{{range .Cards}}<article>
<header><small>{{.Verdict}} ({{.Score}})</small></header>
{{template "cardBody" .}}</article>
{{end}}{{if .Stop}}<p><a role="button" href="{{.ActionURL}}" style="display:block">Next</a></p>
{{else if .Items}}<article>
<form method="POST" action="{{.ActionURL}}" autocomplete="off">
<input type="hidden" name="mode" value="{{.Mode}}">
{{if eq .Mode "spelling"}}{{template "spelling" .}}{{else}}{{range .Items}}<input type="hidden" name="review_id" value="{{.ReviewID}}">
{{if .Card}}{{template "cardBody" .Card}}<div class="grid">
<button type="submit" name="action" value="remember">Remembered</button>
<button type="submit" name="action" value="forgot" class="secondary">Didn&#39;t remember</button>
</div>
{{else if eq $.Mode "flashcard"}}<h2>{{.Prompt}}</h2>
<button type="submit" formmethod="get" name="show" value="{{.ReviewID}}">Show</button>
{{else}}<h2>{{.Prompt}}</h2>
{{template "hint" .}}{{if $.Syllables}}{{template "syllables" $.Syllables}}{{else}}<input type="text" name="answer_{{.ReviewID}}" value="{{.Answer}}" autocapitalize="off" autocorrect="off" spellcheck="false" autofocus aria-label="Translation">
{{end}}<button type="submit" name="action" value="check">Check</button>
<div class="grid">
<button type="submit" name="action" value="skip" class="secondary">Don&#39;t know</button>
{{template "hintButton" .}}</div>
{{end}}{{end}}{{end}}</form>
{{if .Syllables}}{{template "syllablesScript"}}{{end}}</article>
{{else}}<p>Nothing to review right now.</p>
<p><a href="{{.BackURL}}">Back to the plan</a></p>
{{end}}{{end}}

{{define "spelling"}}<button type="submit" disabled hidden></button>
<p><small>You can write these words on paper instead: leave the page without checking and send a photo to the chat.</small></p>
{{range .Items}}<input type="hidden" name="review_id" value="{{.ReviewID}}">
<label for="answer_{{.ReviewID}}"><strong>{{.Prompt}}</strong></label>
{{template "hint" .}}<fieldset role="group">
<input type="text" id="answer_{{.ReviewID}}" name="answer_{{.ReviewID}}" value="{{.Answer}}" autocapitalize="off" autocorrect="off" spellcheck="false">
{{template "hintButton" .}}</fieldset>
{{end}}<button type="submit" name="action" value="check">Check</button>
{{end}}

{{define "syllables"}}{{if .Articles}}<fieldset>
<legend>Article</legend>
<div style="display:flex;gap:0.5rem">
{{range .Articles}}<label style="flex:1;margin:0;padding:0.75rem 1rem;border:1px solid var(--pico-form-element-border-color);border-radius:var(--pico-border-radius)"><input type="radio" name="article" value="{{.Article}}"{{if .Checked}} checked{{end}}>{{.Article}}</label>
{{end}}</div>
</fieldset>
{{end}}<input type="hidden" name="picked" value="{{.Picked}}">
<input type="hidden" name="stress" value="{{.Stress}}">
<p><small>Tap syllables to build the word, tap one in the word to put it back.{{if .AskStress}} Then tap ´ under the stressed one.{{end}}</small></p>
<div data-word{{if .AskStress}} data-stress{{end}} style="display:flex;flex-wrap:wrap;gap:0.25rem;min-height:{{if .AskStress}}7rem{{else}}4rem{{end}};margin-bottom:1rem;padding:0.5rem;border:1px dashed var(--pico-form-element-border-color);border-radius:var(--pico-border-radius)"></div>
<div data-set style="display:flex;flex-wrap:wrap;gap:0.5rem;margin-bottom:1.5rem">
{{range .Syllables}}<button type="button" class="outline" style="width:auto;min-width:3.5rem;margin:0">{{.}}</button>
{{end}}</div>
{{end}}

{{define "syllablesScript"}}<script>
(() => {
  const form = document.currentScript.previousElementSibling;
  const word = form.querySelector("[data-word]");
  const chips = [...form.querySelectorAll("[data-set] button")];
  const { picked, stress } = form.elements;
  const check = form.querySelector("[value=check]");
  let order = [];
  let stressed = -1; // index of the stressed chip
  const button = (text, className, onclick) => {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = text;
    b.className = className;
    b.style.cssText = "width:auto;min-width:3.25rem;margin:0";
    b.addEventListener("click", onclick);
    return b;
  };
  const draw = () => {
    picked.value = order.join(",");
    stress.value = order.includes(stressed) ? order.indexOf(stressed) : "";
    check.disabled = order.length === 0;
    chips.forEach((chip, i) => { chip.disabled = order.includes(i); });
    word.replaceChildren(...order.map((i) => {
      const column = document.createElement("div");
      column.style.cssText = "display:flex;flex-direction:column;gap:0.25rem";
      column.append(button(chips[i].textContent, "", () => {
        order = order.filter((other) => other !== i);
        if (stressed === i) stressed = -1;
        draw();
      }));
      if ("stress" in word.dataset) {
        const mark = button("´", stressed === i ? "contrast" : "outline secondary", () => {
          stressed = stressed === i ? -1 : i;
          draw();
        });
        mark.style.cssText += ";font-size:2rem;line-height:1.5rem;padding-top:1.25rem;padding-bottom:0.25rem";
        mark.setAttribute("aria-label", "Stress on " + chips[i].textContent);
        mark.setAttribute("aria-pressed", stressed === i);
        column.append(mark);
      }
      return column;
    }));
  };
  const restore = () => {
    order = picked.value ? picked.value.split(",").map(Number).filter((i) => i in chips) : [];
    stressed = stress.value === "" ? -1 : order[Number(stress.value)] ?? -1;
    draw();
  };
  chips.forEach((chip, i) => chip.addEventListener("click", () => { order.push(i); draw(); }));
  window.addEventListener("pageshow", restore);
  restore();
})();
</script>
{{end}}`

func reviewURL(planID int64) string {
	return planURL(planID) + "/review"
}

func reviewModeLabel(mode *domain.VocabularyReviewMode) string {
	if mode == nil {
		return "—"
	}
	return reviewModeLabels[*mode]
}

func reviewVerdict(mode domain.VocabularyReviewMode, score int) string {
	switch {
	case score == domain.AnswerExact:
		return "Right"
	case score == domain.AnswerCase:
		return "Right, mind the letter case"
	case score == domain.AnswerAlmost:
		return almostVerdicts[mode]
	case score == domain.AnswerEmpty:
		return "Didn't know"
	default:
		return "Wrong"
	}
}

// ReviewWebHandler renders GET /web/learning/:id/review: the results in ?last=
// and the earliest due review in its planned mode, spelling ones last as a list.
func ReviewWebHandler(c *gin.Context) {
	db, plan, ok := loadPlanParam(c)
	if !ok {
		return
	}
	renderReviewPage(c, db, plan, c.Request.URL.Query(), "")
}

// RecordReviewWebHandler handles POST /web/learning/:id/review: checks the posted answers,
// records score and mode on the posted reviews, then 303 back with ?last= and what was answered
// wrong. A flashcard, whose card has just been read, goes back without results.
func RecordReviewWebHandler(c *gin.Context) {
	db, plan, ok := loadPlanParam(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()

	ids, ok := parseReviewIDs(c.PostFormArray("review_id"))
	if !ok {
		c.String(http.StatusNotFound, "Review not found")
		return
	}
	reviews, err := db.ListVocabularyReviews(ctx, domain.VocabularyReviewFilter{UserID: plan.UserID, LearningPlanID: &plan.ID, IDs: ids})
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load review: %v", err)
		return
	}
	if len(reviews) != len(ids) {
		c.String(http.StatusNotFound, "Review not found")
		return
	}

	form := c.Request.PostForm
	results, err := checkReviews(reviews, form, time.Now())
	if err != nil {
		renderReviewPage(c, db, plan, form, err.Error())
		return
	}
	if err := db.RecordVocabularyReviews(ctx, plan.UserID, results); err != nil {
		renderReviewPage(c, db, plan, form, err.Error())
		return
	}

	if results[0].Mode == domain.ReviewModeFlashcard {
		c.Redirect(http.StatusSeeOther, reviewURL(plan.ID))
		return
	}
	last := make([]string, len(ids))
	answers := ""
	for i, r := range reviews {
		last[i] = strconv.FormatInt(r.ID, 10)
		if score := results[i].Score; score < domain.AnswerExact && score != domain.AnswerEmpty {
			answers += "&" + answerField(r.ID) + "=" + url.QueryEscape(answerText(r, results[i].Mode, form))
		}
	}
	c.Redirect(http.StatusSeeOther, reviewURL(plan.ID)+"?last="+strings.Join(last, ",")+answers)
}

// parseReviewIDs reads 1 to spellingListSize distinct review ids.
func parseReviewIDs(raw []string) ([]int64, bool) {
	if len(raw) == 0 || len(raw) > spellingListSize {
		return nil, false
	}
	ids := make([]int64, 0, len(raw))
	for _, r := range raw {
		id, err := strconv.ParseInt(r, 10, 64)
		if err != nil || slices.Contains(ids, id) {
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

// checkReviews scores the posted form in the mode the reviews were shown in; any error records nothing.
func checkReviews(reviews []domain.VocabularyReview, form url.Values, now time.Time) ([]domain.VocabularyReviewResult, error) {
	mode := domain.VocabularyReviewMode(form.Get("mode"))
	if len(reviews) > 1 && mode != domain.ReviewModeSpelling {
		return nil, fmt.Errorf("Only spelling reviews are checked together.")
	}

	results := make([]domain.VocabularyReviewResult, len(reviews))
	allEmpty := true
	for i, r := range reviews {
		switch {
		case r.Score != nil:
			return nil, fmt.Errorf("%q is already reviewed.", r.Term)
		case r.PlannedFor.After(now):
			return nil, fmt.Errorf("%q is not due yet.", r.Term)
		case !canShowIn(r, mode):
			return nil, fmt.Errorf("%q is planned in another mode.", r.Term)
		}

		score, err := checkReview(r, mode, form)
		if err != nil {
			return nil, err
		}
		allEmpty = allEmpty && score == domain.AnswerEmpty
		if mode != domain.ReviewModeFlashcard && r.Hint != nil && hintOpen(form, r.ID) {
			score = min(score, domain.HintMaxScore)
		}
		results[i] = domain.VocabularyReviewResult{ReviewID: r.ID, Score: score, Mode: mode, ReviewedAt: now.UTC()}
	}
	if mode == domain.ReviewModeSpelling && allEmpty {
		return nil, fmt.Errorf("Type at least one word. To write them on paper, leave the page without checking.")
	}
	return results, nil
}

func checkReview(r domain.VocabularyReview, mode domain.VocabularyReviewMode, form url.Values) (int, error) {
	action := form.Get("action")
	unknownButton := fmt.Errorf("Unknown answer button.")

	if mode == domain.ReviewModeFlashcard {
		switch action {
		case "remember":
			return domain.FlashcardRememberScore, nil
		case "forgot":
			return domain.FlashcardForgotScore, nil
		}
		return 0, unknownButton
	}

	switch {
	case action == "skip" && mode != domain.ReviewModeSpelling:
		return domain.AnswerEmpty, nil
	case action != "check":
		return 0, unknownButton
	}
	switch mode {
	case domain.ReviewModeSyllables:
		return checkSyllableAnswer(r, form)
	case domain.ReviewModeSpelling:
		return domain.CheckTerm(form.Get(answerField(r.ID)), r.Term), nil
	default:
		return domain.CheckAnswer(form.Get(answerField(r.ID)), r.Translation), nil
	}
}

// answerText is what was answered, as «Your answer» shows it.
func answerText(r domain.VocabularyReview, mode domain.VocabularyReviewMode, form url.Values) string {
	if mode != domain.ReviewModeSyllables {
		return strings.TrimSpace(form.Get(answerField(r.ID)))
	}
	task, err := domain.NewSyllableTask(r.Term, r.Syllables)
	if err != nil {
		return ""
	}
	answer, err := parseSyllableAnswer(form)
	if err != nil {
		return ""
	}
	return task.Text(answer)
}

func parseSyllableAnswer(form url.Values) (domain.SyllableAnswer, error) {
	answer := domain.SyllableAnswer{Article: form.Get("article")}
	if raw := form.Get("picked"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			index, err := strconv.Atoi(part)
			if err != nil {
				return answer, fmt.Errorf("Unknown syllable.")
			}
			answer.Picked = append(answer.Picked, index)
		}
	}
	if position, err := strconv.Atoi(form.Get("stress")); err == nil {
		answer.Stress = &position
	}
	return answer, nil
}

func checkSyllableAnswer(r domain.VocabularyReview, form url.Values) (int, error) {
	task, err := domain.NewSyllableTask(r.Term, r.Syllables)
	if err != nil {
		return 0, err
	}
	answer, err := parseSyllableAnswer(form)
	if err != nil {
		return 0, err
	}

	switch {
	case len(answer.Picked) == 0:
		return 0, fmt.Errorf("Build the word first, or press «Don't know».")
	case len(task.Articles) > 0 && answer.Article == "":
		return 0, fmt.Errorf("Pick the article.")
	case task.AskStress && answer.Stress == nil:
		return 0, fmt.Errorf("Mark the stressed syllable.")
	}
	return task.Check(answer), nil
}

// canShowIn reports whether a pending review can be shown in mode: its planned one, or
// one of the fallbacks of shownMode.
func canShowIn(r domain.VocabularyReview, mode domain.VocabularyReviewMode) bool {
	switch {
	case r.Mode == nil:
		return mode == domain.ReviewModeFlashcard || mode == domain.ReviewModeWriteTranslation
	case *r.Mode == domain.ReviewModeSyllables:
		return mode == domain.ReviewModeSyllables || mode == domain.ReviewModeWriteTranslation
	default:
		return mode == *r.Mode
	}
}

// shownMode is the planned mode of a review. One without a mode is a flashcard for a never scored
// word and write_translation otherwise; syllables without a usable set is write_translation too.
func shownMode(c *gin.Context, db gateways.DB, r domain.VocabularyReview) (domain.VocabularyReviewMode, error) {
	if r.Mode == nil {
		scored, err := db.CountVocabularyReviews(c.Request.Context(), domain.VocabularyReviewFilter{
			UserID: r.UserID, VocabularyID: &r.VocabularyID, Pending: util.Ptr(false),
		})
		if err != nil {
			return "", err
		}
		if scored == 0 {
			return domain.ReviewModeFlashcard, nil
		}
		return domain.ReviewModeWriteTranslation, nil
	}
	if *r.Mode == domain.ReviewModeSyllables {
		if _, err := domain.NewSyllableTask(r.Term, r.Syllables); err != nil {
			return domain.ReviewModeWriteTranslation, nil
		}
	}
	return *r.Mode, nil
}

// nextReviews takes the reviews of the next page: the earliest one, or once only spelling
// reviews are left, up to spellingListSize of them, one per word.
func nextReviews(due []domain.VocabularyReview) []domain.VocabularyReview {
	words := map[int64]bool{}
	var spelling []domain.VocabularyReview
	for _, r := range due {
		if r.Mode == nil || *r.Mode != domain.ReviewModeSpelling {
			return []domain.VocabularyReview{r}
		}
		if !words[r.VocabularyID] && len(spelling) < spellingListSize {
			words[r.VocabularyID] = true
			spelling = append(spelling, r)
		}
	}
	return spelling
}

func answerField(reviewID int64) string {
	return fmt.Sprintf("answer_%d", reviewID)
}

func hintOpen(form url.Values, reviewID int64) bool {
	return slices.Contains(form["hint"], strconv.FormatInt(reviewID, 10))
}

// renderReviewPage renders the results in ?last= and the next reviews, filled with what form
// (the query, or the posted form after an error) holds for them.
func renderReviewPage(c *gin.Context, db gateways.DB, plan *domain.LearningPlan, form url.Values, errMsg string) {
	now := time.Now()
	due, err := db.ListVocabularyReviews(c.Request.Context(), domain.VocabularyReviewFilter{
		UserID:         plan.UserID,
		LearningPlanID: &plan.ID,
		Pending:        util.Ptr(true),
		DueAt:          &now,
	})
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load reviews: %v", err)
		return
	}

	data := reviewPageData{
		BackURL:   planURL(plan.ID),
		ActionURL: reviewURL(plan.ID),
		Error:     errMsg,
		Left:      len(due),
	}
	if err := addLastResults(c, db, plan, &data); err != nil {
		c.String(http.StatusInternalServerError, "Failed to load reviews: %v", err)
		return
	}
	if reviews := nextReviews(due); !data.Stop && len(reviews) > 0 {
		mode, err := shownMode(c, db, reviews[0])
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load reviews: %v", err)
			return
		}
		data.Mode = string(mode)
		data.ModeLabel = reviewModeLabels[mode]
		for _, r := range reviews {
			item := reviewItem{ReviewID: r.ID, Prompt: r.Term, Answer: form.Get(answerField(r.ID))}
			if mode == domain.ReviewModeSyllables || mode == domain.ReviewModeSpelling {
				item.Prompt = r.Translation
			}
			if mode != domain.ReviewModeFlashcard {
				item.Hint = deref(r.Hint)
				item.HintOpen = item.Hint != "" && hintOpen(form, r.ID)
			} else if form.Get("show") == strconv.FormatInt(r.ID, 10) {
				card := newWordCard(r)
				item.Card = &card
			}
			data.Items = append(data.Items, item)
		}
		if mode == domain.ReviewModeSyllables {
			data.Syllables = newSyllablesView(reviews[0], form)
		}
	}

	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusBadRequest
	}
	writePage(c, status, plan.Name+" — learn words", "review", data)
}

// newSyllablesView builds the syllables form, keeping what was assembled for the same review.
func newSyllablesView(r domain.VocabularyReview, form url.Values) *syllablesView {
	task, err := domain.NewSyllableTask(r.Term, r.Syllables)
	if err != nil {
		return nil
	}
	if form.Get("review_id") != strconv.FormatInt(r.ID, 10) {
		form = url.Values{}
	}
	view := &syllablesView{Syllables: task.Syllables, AskStress: task.AskStress, Picked: form.Get("picked"), Stress: form.Get("stress")}
	if len(task.Articles) > 0 {
		for _, article := range domain.SyllableArticles {
			view.Articles = append(view.Articles, articleOption{Article: article, Checked: form.Get("article") == article})
		}
	}
	return view
}

// newWordCard is the card of a review's word, without a result.
func newWordCard(r domain.VocabularyReview) wordCard {
	card := wordCard{Term: r.Term, Translation: r.Translation, Hint: deref(r.Hint)}
	if r.Notes != nil {
		card.Notes = splitLines(*r.Notes)
	}
	return card
}

// addLastResults adds the plan's reviews of ?last= in their order: a line for each, except that a
// score of 1 or 2 stops the page on a word card. A spelling list always stops, with lines for all
// its words and cards for the missed ones. Flashcards have no results.
func addLastResults(c *gin.Context, db gateways.DB, plan *domain.LearningPlan, data *reviewPageData) error {
	ids, ok := parseReviewIDs(strings.Split(c.Query("last"), ","))
	if !ok {
		return nil
	}
	reviews, err := db.ListVocabularyReviews(c.Request.Context(), domain.VocabularyReviewFilter{
		UserID: plan.UserID, LearningPlanID: &plan.ID, IDs: ids, Pending: util.Ptr(false),
	})
	if err != nil {
		return err
	}
	slices.SortFunc(reviews, func(a, b domain.VocabularyReview) int {
		return slices.Index(ids, a.ID) - slices.Index(ids, b.ID)
	})

	for _, r := range reviews {
		if r.Mode == nil || *r.Mode == domain.ReviewModeFlashcard || !slices.Contains(domain.PlannedReviewModes, *r.Mode) {
			continue
		}
		mode, score := *r.Mode, *r.Score
		verdict := reviewVerdict(mode, score)
		missed := score <= domain.AnswerEmpty
		answer := ""
		if score < domain.AnswerExact && score != domain.AnswerEmpty {
			answer = c.Query(answerField(r.ID))
		}
		if missed {
			card := newWordCard(r)
			card.Verdict, card.Score = verdict, score
			if mode != domain.ReviewModeSpelling { // there the line has it
				card.Answer = answer
			}
			data.Cards = append(data.Cards, card)
			data.Stop = true
		}
		if mode == domain.ReviewModeSpelling || !missed {
			line := resultLine{Prompt: r.Term, Expected: r.Translation, Answer: answer, Verdict: verdict, Score: score}
			if mode != domain.ReviewModeWriteTranslation {
				line.Prompt, line.Expected = r.Translation, r.Term
			}
			data.Lines = append(data.Lines, line)
			data.Stop = data.Stop || mode == domain.ReviewModeSpelling
		}
	}
	return nil
}
