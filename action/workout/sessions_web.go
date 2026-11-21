// Package workout's sessions web pages: /web/workouts/sessions is the
// history of the last workouts, /web/workouts/sessions/new and
// /web/workouts/sessions/{id} are the workout screen with a set-adding form.
// A workout row is created lazily, only by the first set posted from the
// new screen (see docs/functions/workout-spec.md).
package workout

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"personal/action/webui"
	"personal/domain"
	"personal/gateways"
)

// historyWorkoutsLimit is how many newest workouts the history page shows.
const historyWorkoutsLimit = 10

// workoutsCrossLinks links the two Workouts sub-sections, shown on top of
// both the personal records list and the sessions history.
const workoutsCrossLinks template.HTML = `<p><a href="/web/workouts">Personal records</a> · <a href="/web/workouts/sessions">Sessions</a></p>`

type historyExercise struct {
	Name     string
	FirstSet string
}

type historyWorkout struct {
	Date      string
	URL       string
	Exercises []historyExercise
}

// historySrc is the sessions history — a local html/template constant, same
// convention as pointFormContentSrc (action/progress).
const historySrc = `<p><a href="/web/workouts/sessions/new" role="button">New workout</a></p>
{{range .}}<article>
<header><a href="{{.URL}}">{{.Date}}</a></header>
{{if .Exercises}}<ul>
{{range .Exercises}}<li>{{.Name}} — {{.FirstSet}}</li>
{{end}}</ul>{{else}}<p>No sets</p>{{end}}
</article>
{{else}}<p>No workouts yet</p>
{{end}}`

var historyTemplate = template.Must(template.New("workoutHistory").Parse(historySrc))

// exerciseOption is one dropdown item. Label is the exercise name plus the
// first set logged for it in the previous workout that had it, when there is
// one. URL reloads the workout screen with this exercise chosen.
type exerciseOption struct {
	Label string
	URL   string
}

// setFormData feeds setFormTemplate. WeightKg and Reps are the raw inputs,
// kept as typed when the form is re-rendered with an error. ExerciseID and
// ExerciseLabel are empty until an exercise is selected.
type setFormData struct {
	Title         string
	Error         string
	ActionURL     string
	Exercises     []exerciseOption
	ExerciseID    string
	ExerciseLabel string
	WeightKg      string
	Reps          string
}

const setFormSrc = `<p><a href="/web/workouts/sessions">← Sessions</a></p>
<h2>{{.Title}}</h2>
{{if .Error}}<p style="color: var(--pico-del-color)">{{.Error}}</p>{{end}}
<form method="POST" action="{{.ActionURL}}">
    <label>Exercise</label>
    <details class="dropdown">
        <summary>{{if .ExerciseLabel}}{{.ExerciseLabel}}{{else}}Choose exercise{{end}}</summary>
        <ul>
            {{range .Exercises}}<li><a href="{{.URL}}">{{.Label}}</a></li>
            {{end}}
        </ul>
    </details>
    <input type="hidden" name="exercise_id" value="{{.ExerciseID}}">
    <div class="grid">
        <label>Weight / difficulty (kg)
            <input type="number" name="weight_kg" min="0" step="0.5" inputmode="decimal" value="{{.WeightKg}}">
        </label>
        <label>Reps
            <input type="number" name="reps" min="1" step="1" inputmode="numeric" value="{{.Reps}}" required>
        </label>
    </div>
    <button type="submit">Add set</button>
</form>`

var setFormTemplate = template.Must(template.New("workoutSetForm").Parse(setFormSrc))

func executeTemplate(t *template.Template, data any) (template.HTML, error) {
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return template.HTML(b.String()), nil
}

// formatSet renders a set as "80 kg × 8", "12 reps" or "60 s".
func formatSet(s domain.Set) string {
	switch {
	case s.WeightKg > 0 && s.Reps > 0:
		return fmt.Sprintf("%g kg × %d", s.WeightKg, s.Reps)
	case s.Reps > 0:
		return fmt.Sprintf("%d reps", s.Reps)
	default:
		return fmt.Sprintf("%d s", s.DurationSeconds)
	}
}

func writeWorkoutsPage(c *gin.Context, status int, title string, content template.HTML) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(status)
	if err := webui.RenderPage(c.Writer, webui.PageData{
		Title:    title,
		Nav:      workoutsNav,
		UserName: c.GetString("user_name"),
		Content:  content,
	}); err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
	}
}

// SessionsWebHandler renders GET /web/workouts/sessions: the last 10
// workouts, each with its exercises and the first set logged for each.
// Built from the same ListSets + GetExercisesByIDs calls list_workouts makes.
func SessionsWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	userID := webui.CurrentUserID(c)

	workouts, err := db.ListWorkouts(ctx, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load workouts: %v", err)
		return
	}
	if len(workouts) > historyWorkoutsLimit {
		workouts = workouts[:historyWorkoutsLimit]
	}

	setsByWorkout := map[int64][]domain.Set{}
	exerciseNames := map[int64]string{}
	if len(workouts) > 0 {
		oldest := workouts[len(workouts)-1].StartedAt
		sets, err := db.ListSets(ctx, userID, oldest, time.Now())
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load sets: %v", err)
			return
		}
		var exerciseIDs []int64
		// ListSets returns newest first; walk it backwards to keep logging order.
		for i := len(sets) - 1; i >= 0; i-- {
			s := sets[i]
			setsByWorkout[s.WorkoutID] = append(setsByWorkout[s.WorkoutID], s)
			if _, ok := exerciseNames[s.ExerciseID]; !ok {
				exerciseNames[s.ExerciseID] = ""
				exerciseIDs = append(exerciseIDs, s.ExerciseID)
			}
		}
		exercises, err := db.GetExercisesByIDs(ctx, userID, exerciseIDs)
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load exercises: %v", err)
			return
		}
		for _, ex := range exercises {
			exerciseNames[ex.ID] = ex.Name
		}
	}

	history := make([]historyWorkout, 0, len(workouts))
	for _, w := range workouts {
		hw := historyWorkout{
			Date: w.StartedAt.Format("2006-01-02"),
			URL:  fmt.Sprintf("/web/workouts/sessions/%d", w.ID),
		}
		seen := map[int64]bool{}
		for _, s := range setsByWorkout[w.ID] {
			if seen[s.ExerciseID] {
				continue
			}
			seen[s.ExerciseID] = true
			hw.Exercises = append(hw.Exercises, historyExercise{Name: exerciseNames[s.ExerciseID], FirstSet: formatSet(s)})
		}
		history = append(history, hw)
	}

	content, err := executeTemplate(historyTemplate, history)
	if err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
		return
	}
	writeWorkoutsPage(c, http.StatusOK, "Workouts — Sessions", workoutsCrossLinks+content)
}

// NewSessionWebHandler renders GET /web/workouts/sessions/new: an empty
// workout screen. It creates nothing — the workout appears only with its
// first set.
func NewSessionWebHandler(c *gin.Context) {
	renderSessionPage(c, nil, setFormData{})
}

// SessionWebHandler renders GET /web/workouts/sessions/{id}: the set-adding
// form for an existing workout plus the sets already logged in it.
func SessionWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	w, ok := loadSessionWorkout(c, db)
	if !ok {
		return
	}
	renderSessionPage(c, w, setFormData{})
}

// CreateSessionSetWebHandler handles POST /web/workouts/sessions/new/sets:
// the first set from the new screen creates the workout. An explicit "New
// workout" always starts a new one, so any still-open workout is closed at
// its last set's time first, same as log_workout_set does past its 2-hour
// window. On success redirects to the new workout's screen.
func CreateSessionSetWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	userID := webui.CurrentUserID(c)

	input, errMsg := parseSetForm(ctx, c, db, userID)
	if errMsg != "" {
		renderSessionPage(c, nil, setFormDataFromPost(c, errMsg))
		return
	}

	lastSet, err := db.GetLastSet(ctx, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load last set: %v", err)
		return
	}
	if lastSet != nil && lastSet.Workout.CompletedAt == nil {
		if err := db.CloseWorkout(ctx, lastSet.Workout.ID, lastSet.Set.CreatedAt); err != nil {
			c.String(http.StatusInternalServerError, "Failed to close previous workout: %v", err)
			return
		}
	}

	now := time.Now()
	workoutID, err := db.CreateWorkout(ctx, &domain.Workout{UserID: userID, StartedAt: now})
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to create workout: %v", err)
		return
	}
	if err := createWebSet(ctx, db, userID, workoutID, input, now); err != nil {
		c.String(http.StatusInternalServerError, "Failed to create set: %v", err)
		return
	}

	c.Redirect(http.StatusFound, fmt.Sprintf("/web/workouts/sessions/%d", workoutID))
}

// AddSessionSetWebHandler handles POST /web/workouts/sessions/{id}/sets: adds
// a set straight into the given workout (no 2-hour rule) and redirects back
// to its screen, where the form is prefilled with this set.
func AddSessionSetWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	userID := webui.CurrentUserID(c)

	w, ok := loadSessionWorkout(c, db)
	if !ok {
		return
	}

	input, errMsg := parseSetForm(ctx, c, db, userID)
	if errMsg != "" {
		renderSessionPage(c, w, setFormDataFromPost(c, errMsg))
		return
	}

	if err := createWebSet(ctx, db, userID, w.ID, input, time.Now()); err != nil {
		c.String(http.StatusInternalServerError, "Failed to create set: %v", err)
		return
	}

	c.Redirect(http.StatusFound, fmt.Sprintf("/web/workouts/sessions/%d", w.ID))
}

// loadSessionWorkout resolves the :id param to the current user's workout,
// writing a 400/404/500 response and returning false when it can't.
func loadSessionWorkout(c *gin.Context, db gateways.DB) (*domain.Workout, bool) {
	workoutID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.String(http.StatusBadRequest, "invalid workout id")
		return nil, false
	}
	workouts, err := db.GetWorkoutsByIDs(c.Request.Context(), webui.CurrentUserID(c), []int64{workoutID})
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load workout: %v", err)
		return nil, false
	}
	if len(workouts) == 0 {
		c.String(http.StatusNotFound, "workout not found")
		return nil, false
	}
	return &workouts[0], true
}

// parseSetForm reads the set form into a LogWorkoutSetInput, validated the
// same way log_workout_set validates it. A non-empty message is a
// user-facing validation error.
func parseSetForm(ctx context.Context, c *gin.Context, db gateways.DB, userID int64) (LogWorkoutSetInput, string) {
	var input LogWorkoutSetInput

	exerciseID, err := strconv.ParseInt(c.PostForm("exercise_id"), 10, 64)
	if err != nil {
		return input, "exercise is required"
	}
	input.ExerciseID = exerciseID

	reps, err := strconv.ParseInt(strings.TrimSpace(c.PostForm("reps")), 10, 64)
	if err != nil || reps <= 0 {
		return input, "reps must be a positive whole number"
	}
	input.Reps = reps

	if raw := strings.TrimSpace(c.PostForm("weight_kg")); raw != "" {
		weight, err := strconv.ParseFloat(raw, 64)
		if err != nil || weight < 0 {
			return input, "weight must be a non-negative number"
		}
		input.WeightKg = weight
	}

	if err := validateLogWorkoutSetInput(input); err != nil {
		return input, err.Error()
	}

	exercise, err := db.GetExercise(ctx, input.ExerciseID, userID)
	if err != nil {
		return input, fmt.Sprintf("failed to load exercise: %v", err)
	}
	if exercise == nil {
		return input, "exercise not found"
	}

	return input, ""
}

func createWebSet(ctx context.Context, db gateways.DB, userID, workoutID int64, input LogWorkoutSetInput, at time.Time) error {
	_, err := db.CreateSet(ctx, &domain.Set{
		UserID:     userID,
		WorkoutID:  workoutID,
		ExerciseID: input.ExerciseID,
		Reps:       input.Reps,
		WeightKg:   input.WeightKg,
		CreatedAt:  at,
	})
	return err
}

// previousFirstSets returns, per exercise ID, the first set logged for it in
// the latest workout containing it, looking only at the last
// historyWorkoutsLimit workouts and skipping excludeWorkoutID (0 = skip
// nothing). Same ListWorkouts + ListSets calls the history page makes.
func previousFirstSets(ctx context.Context, db gateways.DB, userID, excludeWorkoutID int64) (map[int64]domain.Set, error) {
	workouts, err := db.ListWorkouts(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(workouts) > historyWorkoutsLimit {
		workouts = workouts[:historyWorkoutsLimit]
	}
	if len(workouts) == 0 {
		return nil, nil
	}

	// ListWorkouts returns newest first, so a lower rank is a newer workout.
	rank := make(map[int64]int, len(workouts))
	for i, w := range workouts {
		if w.ID != excludeWorkoutID {
			rank[w.ID] = i
		}
	}

	sets, err := db.ListSets(ctx, userID, workouts[len(workouts)-1].StartedAt, time.Now())
	if err != nil {
		return nil, err
	}
	first := map[int64]domain.Set{}
	// ListSets returns newest first; walk it backwards to keep logging order.
	for i := len(sets) - 1; i >= 0; i-- {
		s := sets[i]
		r, ok := rank[s.WorkoutID]
		if !ok {
			continue
		}
		if cur, found := first[s.ExerciseID]; !found || r < rank[cur.WorkoutID] {
			first[s.ExerciseID] = s
		}
	}
	return first, nil
}

// latestFirstSet returns the first set of the exercise's latest workout,
// skipping excludeWorkoutID, or nil when there is none. Unlike
// previousFirstSets it has no workout window.
func latestFirstSet(ctx context.Context, db gateways.DB, userID, exerciseID, excludeWorkoutID int64) (*domain.Set, error) {
	// At most one of the two workouts is the excluded one.
	workouts, err := db.GetExerciseHistory(ctx, userID, exerciseID, 2, 0)
	if err != nil {
		return nil, err
	}
	for _, w := range workouts {
		if w.ID == excludeWorkoutID {
			continue
		}
		sets, err := db.ListSetsByExerciseAndWorkouts(ctx, userID, exerciseID, []int64{w.ID})
		if err != nil {
			return nil, err
		}
		if len(sets) > 0 {
			return &sets[0], nil
		}
	}
	return nil, nil
}

// fillSetInputs replaces the form's weight and reps with the set's numbers; a
// number the set doesn't have stays empty.
func fillSetInputs(form *setFormData, s domain.Set) {
	form.WeightKg, form.Reps = "", ""
	if s.WeightKg > 0 {
		form.WeightKg = strconv.FormatFloat(s.WeightKg, 'f', -1, 64)
	}
	if s.Reps > 0 {
		form.Reps = strconv.FormatInt(s.Reps, 10)
	}
}

// setFormDataFromPost keeps the submitted values so a re-rendered form with
// an error doesn't lose what was typed.
func setFormDataFromPost(c *gin.Context, errMsg string) setFormData {
	return setFormData{
		Error:    errMsg,
		WeightKg: c.PostForm("weight_kg"),
		Reps:     c.PostForm("reps"),
	}
}

// renderSessionPage renders the workout screen: the set form, the selected
// exercise's chart, then (for an existing workout) its sets in logging order. w is nil for the new screen.
// On a re-render with an error the form keeps the posted values; otherwise
// it is prefilled with the workout's last set (exercise, weight, reps), so
// the next set of the same exercise is a single submit. A valid ?exercise_id
// overrides that with the chosen exercise and its latest first set.
func renderSessionPage(c *gin.Context, w *domain.Workout, form setFormData) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	userID := webui.CurrentUserID(c)

	exercises, err := db.ListExercisesByUsage(ctx, userID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load exercises: %v", err)
		return
	}

	var excludeWorkoutID int64
	if w != nil {
		excludeWorkoutID = w.ID
	}
	prevSets, err := previousFirstSets(ctx, db, userID, excludeWorkoutID)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load previous sets: %v", err)
		return
	}

	var workoutSets []domain.Set
	if w != nil {
		sets, err := db.ListSets(ctx, userID, w.StartedAt, time.Now())
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load sets: %v", err)
			return
		}
		// ListSets returns newest first; walk it backwards to keep logging order.
		for i := len(sets) - 1; i >= 0; i-- {
			if sets[i].WorkoutID == w.ID {
				workoutSets = append(workoutSets, sets[i])
			}
		}
	}

	selected := c.PostForm("exercise_id")
	if form.Error == "" && len(workoutSets) > 0 {
		last := workoutSets[len(workoutSets)-1]
		selected = strconv.FormatInt(last.ExerciseID, 10)
		fillSetInputs(&form, last)
	}

	form.Title = "New workout"
	screenURL := "/web/workouts/sessions/new"
	if w != nil {
		form.Title = "Workout " + w.StartedAt.Format("2006-01-02")
		screenURL = fmt.Sprintf("/web/workouts/sessions/%d", w.ID)
	}
	form.ActionURL = screenURL + "/sets"

	// exerciseNames names every exercise, archived ones too, for the set
	// table; the selector and ?exercise_id only take non-archived ones.
	exerciseNames := make(map[int64]string, len(exercises))
	selectable := make([]domain.Exercise, 0, len(exercises))
	form.Exercises = make([]exerciseOption, 0, len(exercises))
	for _, ex := range exercises {
		exerciseNames[ex.ID] = ex.Name
		if ex.Archived {
			continue
		}
		selectable = append(selectable, ex)
		option := exerciseOption{
			Label: ex.Name,
			URL:   fmt.Sprintf("%s?exercise_id=%d", screenURL, ex.ID),
		}
		if prev, ok := prevSets[ex.ID]; ok {
			option.Label += " — " + formatSet(prev)
		}
		form.Exercises = append(form.Exercises, option)
	}

	// selectable only holds this user's non-archived exercises, so a foreign,
	// unknown or archived id is ignored here.
	if chosen, err := strconv.ParseInt(c.Query("exercise_id"), 10, 64); err == nil && form.Error == "" && slices.ContainsFunc(selectable, func(ex domain.Exercise) bool { return ex.ID == chosen }) {
		selected = strconv.FormatInt(chosen, 10)
		form.WeightKg, form.Reps = "", ""
		set, err := latestFirstSet(ctx, db, userID, chosen, excludeWorkoutID)
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load previous set: %v", err)
			return
		}
		if set != nil {
			fillSetInputs(&form, *set)
		}
	}

	var selectedExercise *domain.Exercise
	for i, ex := range selectable {
		if strconv.FormatInt(ex.ID, 10) == selected {
			form.ExerciseID = selected
			form.ExerciseLabel = form.Exercises[i].Label
			selectedExercise = &selectable[i]
		}
	}

	content, err := executeTemplate(setFormTemplate, form)
	if err != nil {
		c.String(http.StatusInternalServerError, "render error: %v", err)
		return
	}

	if selectedExercise != nil {
		chartSets, err := db.ListExerciseSets(ctx, userID, selectedExercise.ID, exerciseHistoryWorkoutsLimit)
		if err != nil {
			c.String(http.StatusInternalServerError, "Failed to load exercise sets: %v", err)
			return
		}
		if len(chartSets) > 0 {
			content += renderExerciseChart(*selectedExercise, chartSets)
		}
	}

	if len(workoutSets) > 0 {
		rows := make([]webui.TableRow, 0, len(workoutSets))
		for _, s := range workoutSets {
			rows = append(rows, webui.TableRow{Cells: []string{exerciseNames[s.ExerciseID], formatSet(s)}})
		}
		content += webui.RenderTable(webui.TableData{
			Columns: []webui.TableColumn{{Label: "Exercise"}, {Label: "Set"}},
			Rows:    rows,
		})
	}

	writeWorkoutsPage(c, http.StatusOK, "Workouts — "+form.Title, content)
}
