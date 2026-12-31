package domain

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// LearningPlanStatus is the lifecycle state of a learning plan (see
// docs/functions/learning-spec.md).
type LearningPlanStatus string

const (
	LearningPlanActive    LearningPlanStatus = "active"
	LearningPlanPaused    LearningPlanStatus = "paused"
	LearningPlanCompleted LearningPlanStatus = "completed"
)

// LearningPlanStatuses are every plan status.
var LearningPlanStatuses = []LearningPlanStatus{LearningPlanActive, LearningPlanPaused, LearningPlanCompleted}

// LearningExerciseState is computed from an exercise's fields
type LearningExerciseState string

const (
	LearningExercisePlanned  LearningExerciseState = "planned"
	LearningExerciseAnswered LearningExerciseState = "answered"
	LearningExerciseReviewed LearningExerciseState = "reviewed"
)

// MasterySteps is the mastery change of each score 1-5
var MasterySteps = map[int]int{5: 20, 4: 10, 3: 0, 2: -10, 1: -20}

// VocabularyReviewMode is how a review is planned and done; NULL on reviews created before modes
type VocabularyReviewMode string

const (
	ReviewModeFlashcard        VocabularyReviewMode = "flashcard"
	ReviewModeWriteTranslation VocabularyReviewMode = "write_translation"
	ReviewModeSyllables        VocabularyReviewMode = "syllables"
	ReviewModeSpelling         VocabularyReviewMode = "spelling"
	ReviewModeExercise         VocabularyReviewMode = "exercise" // log_vocabulary_reviews only

	// Retired, only on old reviews
	ReviewModePairs VocabularyReviewMode = "pairs"
)

// PlannedReviewModes are the modes plan_vocabulary accepts
var PlannedReviewModes = []VocabularyReviewMode{ReviewModeFlashcard, ReviewModeWriteTranslation, ReviewModeSyllables, ReviewModeSpelling}

const (
	// MasteredThreshold is the effective mastery from which an item counts as mastered.
	MasteredThreshold = 80
	// stabilityBaseDays and stabilityPerMastery give S = 3 + 0.6 × mastery days.
	stabilityBaseDays   = 3.0
	stabilityPerMastery = 0.6
	// debuffFactor is the share of mastery lost at 100% uncertainty.
	debuffFactor = 0.5
)

type LearningPlan struct {
	ID          int64              `json:"id" db:"id"`
	UserID      int64              `json:"-" db:"user_id"`
	Name        string             `json:"name" db:"name"`
	Description *string            `json:"description,omitempty" db:"description" jsonschema:"Goal of the plan"`
	Status      LearningPlanStatus `json:"status" db:"status" jsonschema:"active, paused or completed"`
	CreatedAt   time.Time          `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at" db:"updated_at"`
}

type Skill struct {
	ID             int64     `json:"id" db:"id"`
	UserID         int64     `json:"-" db:"user_id"`
	LearningPlanID int64     `json:"learning_plan_id" db:"learning_plan_id"`
	Name           string    `json:"name" db:"name"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" db:"updated_at"`
	// Read-only, computed by ListSkills from learning_exercises
	AnsweredCount   int        `json:"answered_count" db:"answered_count"`
	PlannedCount    int        `json:"planned_count" db:"planned_count"`
	LastPracticedAt *time.Time `json:"last_practiced_at,omitempty" db:"last_practiced_at"`
	LastScore       *int       `json:"last_score,omitempty" db:"last_score"`
	Scores          []int      `json:"-" db:"scores"` // reviewed scores, oldest first
	// Computed in the action layer by ComputeMastery(Scores, LastPracticedAt, now)
	MasteryState
}

type LearningExercise struct {
	ID         int64      `json:"id" db:"id"`
	UserID     int64      `json:"-" db:"user_id"`
	SkillID    int64      `json:"skill_id" db:"skill_id"`
	Kind       *string    `json:"kind,omitempty" db:"kind" jsonschema:"Free-text kind of exercise, e.g. translate RU→EL"`
	Content    string     `json:"content" db:"content" jsonschema:"Full exercise text"`
	PlannedFor time.Time  `json:"planned_for" db:"planned_for"`
	Answer     *string    `json:"answer,omitempty" db:"answer" jsonschema:"The user's answer as written, recognized word for word from handwriting when sent as a photo, not corrected"`
	AnsweredAt *time.Time `json:"answered_at,omitempty" db:"answered_at"`
	Score      *int       `json:"score,omitempty" db:"score" jsonschema:"How it went, 1-5"`
	Note       *string    `json:"note,omitempty" db:"note" jsonschema:"Mistakes and corrections"`
	ReviewedAt *time.Time `json:"reviewed_at,omitempty" db:"reviewed_at"`
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
	// Read-only, joined from skills
	SkillName string `json:"skill_name" db:"skill_name"`
}

// State is computed from the answer and score.
func (e LearningExercise) State() LearningExerciseState {
	switch {
	case e.Score != nil:
		return LearningExerciseReviewed
	case e.Answer != nil:
		return LearningExerciseAnswered
	default:
		return LearningExercisePlanned
	}
}

type VocabularyWord struct {
	ID             int64     `json:"id" db:"id"`
	UserID         int64     `json:"-" db:"user_id"`
	LearningPlanID int64     `json:"learning_plan_id" db:"learning_plan_id"`
	SkillID        *int64    `json:"skill_id,omitempty" db:"skill_id"`
	Term           string    `json:"term" db:"term"`
	Translation    string    `json:"translation" db:"translation"`
	Notes          *string   `json:"notes,omitempty" db:"notes"`
	Hint           *string   `json:"hint,omitempty" db:"hint" jsonschema:"One line «meaning · form» that helps recall the word, without the term or its translation"`
	Syllables      []string  `json:"syllables,omitempty" db:"syllables" jsonschema:"Set shown in the syllables mode, in display order"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" db:"updated_at"`
	// Read-only, computed from vocabulary_reviews
	ReviewCount    int        `json:"review_count" db:"review_count" jsonschema:"Scored reviews"`
	LastReviewedAt *time.Time `json:"last_reviewed_at,omitempty" db:"last_reviewed_at"`
	LastScore      *int       `json:"last_score,omitempty" db:"last_score"`
	NextPlannedFor *time.Time `json:"next_planned_for,omitempty" db:"next_planned_for" jsonschema:"Earliest pending review"`
	Scores         []int      `json:"-" db:"scores"` // review scores, oldest by reviewed_at first
	// Computed in the action layer by ComputeMastery(Scores, LastReviewedAt, now)
	MasteryState
}

type VocabularyReview struct {
	ID           int64                 `json:"id" db:"id"`
	UserID       int64                 `json:"-" db:"user_id"`
	VocabularyID int64                 `json:"vocabulary_id" db:"vocabulary_id"`
	PlannedFor   time.Time             `json:"planned_for" db:"planned_for"`
	Score        *int                  `json:"score,omitempty" db:"score" jsonschema:"1-5; empty while pending"`
	Mode         *VocabularyReviewMode `json:"mode,omitempty" db:"mode" jsonschema:"Planned mode, kept once done; empty on reviews created before modes"`
	ReviewedAt   *time.Time            `json:"reviewed_at,omitempty" db:"reviewed_at"`
	CreatedAt    time.Time             `json:"created_at" db:"created_at"`
	// Read-only, joined from vocabulary
	Term        string   `json:"term" db:"term"`
	Translation string   `json:"translation" db:"translation"`
	Notes       *string  `json:"notes,omitempty" db:"notes"`
	Hint        *string  `json:"-" db:"hint"`
	Syllables   []string `json:"-" db:"syllables"`
}

// MasteryState is computed at read time, never stored; shared by skills and words
type MasteryState struct {
	Mastery          int `json:"mastery" db:"-" jsonschema:"Mastery percentage from the score history, 0-100"`
	Uncertainty      int `json:"uncertainty" db:"-" jsonschema:"Percentage, 0-100, growing with days since the last practice"`
	Debuff           int `json:"debuff" db:"-" jsonschema:"Points taken off mastery because of uncertainty"`
	EffectiveMastery int `json:"effective_mastery" db:"-" jsonschema:"mastery - debuff; 80+ is confidently mastered"`
}

// ComputeMastery folds scores, oldest first, with MasterySteps into mastery, then applies
// uncertainty from the days between lastPracticedAt and now; nil lastPracticedAt = 100% uncertainty
func ComputeMastery(scores []int, lastPracticedAt *time.Time, now time.Time) MasteryState {
	mastery := 0
	for _, score := range scores {
		mastery = min(max(mastery+MasterySteps[score], 0), 100)
	}

	uncertainty := 1.0
	if lastPracticedAt != nil {
		days := max(now.Sub(*lastPracticedAt).Hours()/24, 0)
		stability := stabilityBaseDays + stabilityPerMastery*float64(mastery)
		uncertainty = days / (days + stability)
	}

	debuff := 0
	if lastPracticedAt != nil {
		debuff = int(math.Round(float64(mastery) * uncertainty * debuffFactor))
	}

	return MasteryState{
		Mastery:          mastery,
		Uncertainty:      int(math.Round(uncertainty * 100)),
		Debuff:           debuff,
		EffectiveMastery: mastery - debuff,
	}
}

// VocabularyStats is a per-plan summary, computed by the action from the plan's words
type VocabularyStats struct {
	LearningPlanID int64
	Total          int
	Due            int // pending reviews whose day has come
	Unscheduled    int // words with no pending review
	Mastered       int // words with effective mastery >= 80
	AverageMastery int // average effective mastery
}

// LearningExerciseStats is a per-plan summary, computed at read time
type LearningExerciseStats struct {
	LearningPlanID int64
	Planned        int // all without an answer
	Due            int // planned, day has come
	AwaitingReview int // answered, no score yet
}

type LearningPlanFilter struct {
	UserID   int64
	Statuses []LearningPlanStatus // empty = active and paused
}

type LearningExerciseFilter struct {
	UserID         int64
	LearningPlanID *int64
	SkillID        *int64
	States         []LearningExerciseState // empty = every state
	DueAt          *time.Time              // planned_for <= DueAt
	OldestFirst    bool                    // planned_for ASC, id ASC; default planned_for DESC, id DESC
	Limit          int
	Offset         int
}

type VocabularyFilter struct {
	UserID             int64
	LearningPlanID     *int64
	IDs                []int64
	Unscheduled        bool // no pending review
	LeastRecentlyFirst bool // last reviewed ASC NULLS FIRST, then id ASC; default created_at DESC, then id DESC
	Limit              int  // 0 = no limit
	Offset             int
}

// VocabularySearchFilter is a single-variant search; the action merges variants and counts match_count
type VocabularySearchFilter struct {
	UserID         int64
	Query          string // ILIKE substring on term, translation and notes
	LearningPlanID *int64
}

type VocabularyReviewFilter struct {
	UserID         int64
	LearningPlanID *int64
	VocabularyID   *int64
	IDs            []int64
	Pending        *bool      // true = no score yet, false = scored
	DueAt          *time.Time // planned_for <= DueAt; ordered by planned_for ASC, then id ASC
	ReviewedFrom   *time.Time // reviewed_at >= ReviewedFrom
	ReviewedTo     *time.Time // reviewed_at < ReviewedTo
	Limit          int        // 0 = no limit; default order reviewed_at DESC NULLS LAST, planned_for ASC
	Offset         int
}

// VocabularyReviewResult is the outcome of one pending review, done on the web or on paper
type VocabularyReviewResult struct {
	ReviewID   int64
	Score      int
	Mode       VocabularyReviewMode
	ReviewedAt time.Time
}

// LearningExerciseReview is the agent's result for one answered exercise
type LearningExerciseReview struct {
	ExerciseID int64
	Score      int
	Note       *string
	ReviewedAt time.Time
}

// Answer scores, see CheckAnswer, CheckTerm and SyllableTask.Check
const (
	AnswerExact  = 5
	AnswerCase   = 4
	AnswerAlmost = 3 // one typo, right by ear, or a wrong accent, stress or article
	AnswerEmpty  = 2
	AnswerWrong  = 1
	// typoMinLetters is the shortest expected value a one-letter typo is forgiven in
	typoMinLetters = 4
)

// Flashcard scores: «Remembered» and «Didn't remember»
const (
	FlashcardRememberScore = 5
	FlashcardForgotScore   = 2
)

// HintMaxScore caps the score of an answer given with the hint open
const HintMaxScore = 3

// A word's syllable set has MinSyllables to MaxSyllables items
const (
	MinSyllables = 2
	MaxSyllables = 20
)

var (
	parenGroup      = regexp.MustCompile(`\([^)]*\)`)
	separatorSpaces = regexp.MustCompile(`\s*([,;/\\])\s*`)
)

var (
	// SyllableArticles are the articles the syllables mode asks for
	SyllableArticles = []string{"ο", "η", "το"}
	// articles are what CheckTerm treats as an article, plural ones included
	articles = []string{"ο", "η", "το", "οι", "τα"}
)

// CheckAnswer scores a typed translation against the expected value: exact 5, differing only
// in letter case (or ё/е) 4, one typo in a 4+ letter value 3, empty 2, anything else 1.
// Spaces are trimmed and collapsed, text in parentheses is optional, and an expected
// value with "," or ";" holds several variants, the best one counting.
func CheckAnswer(answer string, expected string) int {
	answer = normalizeTyped(answer)
	if answer == "" {
		return AnswerEmpty
	}

	best := scoreTyped(answer, expected, "")
	for _, form := range parenForms(expected) {
		for _, variant := range strings.FieldsFunc(form, func(r rune) bool { return r == ',' || r == ';' }) {
			best = max(best, scoreTyped(answer, variant, variant))
		}
	}
	return best
}

// CheckTerm scores a typed term the same way, plus 3 for a word right by ear (see byEar),
// whatever its accent and article. Forms of the term are also separated by "/" or "\\", and bare
// endings ("-ή") are not forms; for "ο / η ηθοποιός" either article is right.
func CheckTerm(answer string, term string) int {
	answer = normalizeTyped(answer)
	if answer == "" {
		return AnswerEmpty
	}
	sound := byEar(withoutArticle(stripAccents(foldAnswer(answer))))

	best := scoreTyped(answer, term, "")
	for _, form := range parenForms(term) {
		for _, f := range termForms(form, articles) {
			if len(f.articles) == 0 {
				best = max(best, scoreTyped(answer, f.word, f.word))
			}
			for _, article := range f.articles {
				best = max(best, scoreTyped(answer, article+" "+f.word, f.word))
			}
			if sound == byEar(stripAccents(foldAnswer(f.word))) {
				best = max(best, AnswerAlmost)
			}
		}
	}
	return best
}

// scoreTyped scores a normalized answer against one accepted value; word is the part
// of it that must be long enough for a typo to be forgiven.
func scoreTyped(answer, candidate, word string) int {
	candidate = normalizeTyped(candidate)
	folded, foldedCandidate := foldAnswer(answer), foldAnswer(candidate)
	switch {
	case answer == candidate:
		return AnswerExact
	case folded == foldedCandidate:
		return AnswerCase
	case utf8.RuneCountInString(collapseSpaces(word)) >= typoMinLetters && withinOneEdit([]rune(folded), []rune(foldedCandidate)):
		return AnswerAlmost
	default:
		return AnswerWrong
	}
}

// parenForms gives s without its parenthesized text and with it.
func parenForms(s string) []string {
	return []string{parenGroup.ReplaceAllString(s, ""), strings.NewReplacer("(", "", ")", "").Replace(s)}
}

// termForm is one form of a term split from its accepted articles.
type termForm struct {
	articles []string
	word     string
}

// termForms splits a term into its forms. Bare endings are dropped, and a bare
// article ("ο / η ηθοποιός") is one more accepted article of the next form.
func termForms(term string, articles []string) []termForm {
	var forms []termForm
	var bare []string
	for _, part := range strings.FieldsFunc(term, func(r rune) bool { return strings.ContainsRune(`,;/\`, r) }) {
		part = collapseSpaces(part)
		if part == "" || strings.ContainsRune("-‑–—", []rune(part)[0]) {
			continue
		}
		if slices.Contains(articles, foldAnswer(part)) {
			bare = append(bare, part)
			continue
		}
		form := termForm{articles: bare, word: part}
		bare = nil
		if first, rest, ok := strings.Cut(part, " "); ok && slices.Contains(articles, foldAnswer(first)) {
			form.articles = append(form.articles, first)
			form.word = rest
		}
		forms = append(forms, form)
	}
	if len(forms) == 0 { // the term is an article itself
		for _, word := range bare {
			forms = append(forms, termForm{word: word})
		}
	}
	return forms
}

func withoutArticle(s string) string {
	if first, rest, ok := strings.Cut(s, " "); ok && slices.Contains(articles, first) {
		return rest
	}
	return s
}

// SyllableTask is what the syllables mode asks for a word, computed from its term and syllables
type SyllableTask struct {
	Articles  []string // accepted articles; empty = not asked
	Target    string   // first form, lower case, no accents, no spaces
	AskStress bool
	Syllables []string // shown set in display order, no accents

	stressAt int // index of the stressed letter in Target
}

// SyllableAnswer is what the user assembled
type SyllableAnswer struct {
	Article string
	Picked  []int // indexes in SyllableTask.Syllables, in assembled order; empty = «Don't know»
	Stress  *int  // position in Picked
}

// NewSyllableTask fails when the target can't be assembled from the syllables;
// the same check validates syllables on every write
func NewSyllableTask(term string, syllables []string) (*SyllableTask, error) {
	if len(syllables) < MinSyllables || len(syllables) > MaxSyllables {
		return nil, fmt.Errorf("syllables of %q must have %d-%d items", term, MinSyllables, MaxSyllables)
	}

	var forms []termForm
	for _, form := range parenForms(term) {
		if forms = termForms(form, SyllableArticles); len(forms) > 0 {
			break
		}
	}
	if len(forms) == 0 {
		return nil, fmt.Errorf("%q has no word to assemble", term)
	}

	task := &SyllableTask{}
	for _, article := range forms[0].articles {
		task.Articles = append(task.Articles, foldAnswer(article))
	}
	task.Target, task.stressAt = assembledLetters(forms[0].word)
	task.AskStress = task.stressAt >= 0 && !strings.Contains(forms[0].word, " ")

	pieces := make([]string, len(syllables))
	for i, syllable := range syllables {
		letters, _ := assembledLetters(syllable)
		if letters == "" {
			return nil, fmt.Errorf("syllables of %q cannot be empty", term)
		}
		pieces[i] = foldSigma(letters)
		task.Syllables = append(task.Syllables, stripAccents(strings.ToLower(collapseSpaces(syllable))))
		if pieces[i] == foldSigma(task.Target) {
			task.AskStress = false // a whole variant
		}
	}
	if !canAssemble(foldSigma(task.Target), pieces) {
		return nil, fmt.Errorf("%q cannot be assembled from its syllables: the set must hold every part of «%s», each used at most once", term, task.Target)
	}
	return task, nil
}

// Check scores the answer (5, 3, 2 or 1, see Answer check)
func (t *SyllableTask) Check(answer SyllableAnswer) int {
	if len(answer.Picked) == 0 {
		return AnswerEmpty
	}

	var word strings.Builder
	used := map[int]bool{}
	letters, stressed := 0, false
	for position, index := range answer.Picked {
		if index < 0 || index >= len(t.Syllables) || used[index] {
			return AnswerWrong
		}
		used[index] = true
		piece, _ := assembledLetters(t.Syllables[index])
		word.WriteString(piece)
		end := letters + utf8.RuneCountInString(piece)
		if answer.Stress != nil && *answer.Stress == position {
			stressed = t.stressAt >= letters && t.stressAt < end
		}
		letters = end
	}

	assembled, target := foldSigma(word.String()), foldSigma(t.Target)
	switch {
	case byEar(assembled) != byEar(target):
		return AnswerWrong
	case assembled != target:
		return AnswerAlmost
	case len(t.Articles) > 0 && !slices.Contains(t.Articles, answer.Article), t.AskStress && !stressed:
		return AnswerAlmost
	default:
		return AnswerExact
	}
}

// Text shows what the user assembled: the article, then the syllables separated by "·", with
// "´" before the marked one.
func (t *SyllableTask) Text(answer SyllableAnswer) string {
	var parts []string
	for position, index := range answer.Picked {
		if index < 0 || index >= len(t.Syllables) {
			continue
		}
		part := t.Syllables[index]
		if t.AskStress && answer.Stress != nil && *answer.Stress == position {
			part = "´" + part
		}
		parts = append(parts, part)
	}
	word := strings.Join(parts, "·")
	if len(t.Articles) > 0 && answer.Article != "" {
		return answer.Article + " " + word
	}
	return word
}

// assembledLetters gives s in lower case with only its letters and digits, no accents,
// and the index of its first accented letter, -1 when there is none.
func assembledLetters(s string) (string, int) {
	var letters []rune
	accentAt := -1
	for _, r := range norm.NFC.String(strings.ToLower(s)) {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			continue
		}
		if accentAt < 0 && strings.ContainsAny(norm.NFD.String(string(r)), "\u0300\u0301\u0342") {
			accentAt = len(letters)
		}
		letters = append(letters, []rune(stripAccents(string(r)))...)
	}
	return string(letters), accentAt
}

// canAssemble reports whether target is a sequence of pieces, each used at most once.
func canAssemble(target string, pieces []string) bool {
	tried := map[uint32]bool{}
	var fits func(rest string, used uint32) bool
	fits = func(rest string, used uint32) bool {
		if rest == "" {
			return true
		}
		if tried[used] {
			return false
		}
		tried[used] = true
		for i, piece := range pieces {
			bit := uint32(1) << i
			if used&bit == 0 && strings.HasPrefix(rest, piece) && fits(rest[len(piece):], used|bit) {
				return true
			}
		}
		return false
	}
	return target != "" && fits(target, 0)
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// normalizeTyped collapses spaces and drops those around separators.
func normalizeTyped(s string) string {
	return separatorSpaces.ReplaceAllString(collapseSpaces(norm.NFC.String(s)), "$1")
}

// stripAccents drops accents (Greek tonos, dialytika), keeping the breve, so й stays a letter of its own.
func stripAccents(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) && r != '\u0306' {
			continue
		}
		b.WriteRune(r)
	}
	return norm.NFC.String(b.String())
}

// foldAnswer lowercases s and treats ё as е and a final ς as σ. Accents are kept, see CheckTerm.
func foldAnswer(s string) string {
	return foldSigma(strings.ReplaceAll(norm.NFC.String(strings.ToLower(s)), "ё", "е"))
}

// oneSound replaces Greek letters of one sound with one of them. The pairs with their own
// sound come first, so their υ is kept.
var oneSound = strings.NewReplacer(
	"ου", "ου", "αυ", "αυ", "ευ", "ευ", "ηυ", "ηυ",
	"ει", "ι", "οι", "ι", "υι", "ι", "αι", "ε",
	"η", "ι", "υ", "ι", "ω", "ο",
)

// byEar folds a lower case word without accents to how it sounds, so words that differ
// only in spelling (βλεπο, βλεπω) become equal.
func byEar(s string) string {
	return oneSound.Replace(s)
}

func foldSigma(s string) string {
	return strings.ReplaceAll(s, "ς", "σ")
}

// withinOneEdit reports whether a and b differ by at most one added, missing or changed letter.
func withinOneEdit(a, b []rune) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if i == len(a) {
		return true
	}
	if len(a) == len(b) {
		return slices.Equal(a[i+1:], b[i+1:])
	}
	return slices.Equal(a[i:], b[i+1:])
}
