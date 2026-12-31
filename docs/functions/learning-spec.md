# Learning - Complete Specification

## Overview

Structured tracking of long-running study. First two plans: learning Greek (vocabulary-heavy) and learning Kubernetes (practice-heavy). A plan uses only the parts it needs: a plan without words simply has no vocabulary.

The work runs in a weekly cycle:

1. **Plan**: the agent reads the week's answers, review results and mastery, then creates the exercises for the next week, fills the cards of the words it is about to plan (hint, breakdown in notes, syllables), and plans word reviews by day with a mode for each, from first contact to repetition.
2. **Do**: each day the user does the exercises due that day in chat with the agent, and reviews the words due that day on the web with one button; the words to write in Greek can be written on paper instead, sending a photo to the chat.
3. **Analyze**: at the end of the week the agent checks the answers, gives each a score and a note, and the cycle starts again. A word used in an exercise counts as partly repeated, and a skill built on another shows that one still holds. The agent weighs this when planning, the system does not model it.

Entities:

- **Learning plan**: the course or track being followed, e.g. "Greek A1", with a status.
- **Skill**: a topic inside a plan, e.g. "present tense", "pods & deployments".
- **Learning exercise**: one exercise from creation to review. Created ahead with its full text, its optional kind and the day it is planned for. It then gets the user's answer, and later the agent's score (1-5) and note. A task with several sentences is one entry with one score. Kind is free text, e.g. "put into the correct form", "choose the ending", "translate RU→EL", "kubectl". Reviewing a skill means planning another exercise for it, so skills have no dates of their own.
- **Vocabulary word**: a term with its translation, and a card the agent fills before the word is practiced: a two-part hint, a breakdown of the word in the notes, and the ordered set of syllables for the `syllables` mode.
- **Vocabulary review**: one check of a word with a score 1-5, the same scale as exercises. It is either planned on a day with a mode and done on the web or on paper, or logged by the agent after the fact when the word showed up in an exercise answer. A done review keeps its mode; what the user typed or assembled is not stored. Reviews are never overwritten, so they form the word's full history. A review without a score is pending.

**Review modes.** The agent sets the mode of every review when planning it; the user never picks one. Due reviews form one queue per plan, opened by a single «Learn words» button: earliest first, one review per page, then the `spelling` ones at the end, up to 10 words on one page.

| Mode | Shown | User does | Score |
|---|---|---|---|
| `flashcard` | Term, translation hidden | Recalls the translation, presses «Show», reads the word card, then presses «Remembered» / «Didn't remember» | 5 / 2 |
| `write_translation` | Term | Types the translation | Checked, see below |
| `syllables` | Translation, articles, syllables | Picks the article, assembles the word, marks the stress | Checked, see below |
| `spelling` | Up to 10 due words at once, translations only | Types the terms with articles, or writes them on paper and sends a photo to the chat | Checked, see below; from a photo the agent scores by the same table |
| `exercise` | — (agent, `log_vocabulary_reviews`) | Used the word in an exercise answer | Agent picks 1-5 |

`flashcard` has two steps, so the user scores themselves only after seeing the right answer: «Show» opens the word card and records nothing, the score is recorded by the button under the card, and the next review opens right away. Old flashcard scores 3 and 1 stay as they are. `pairs` is retired: it stays only as a mode of old reviews in the history. `spelling` replaces `write_term`, which was one word per page and was never used. A pending review planned before modes were planned has no mode; it is shown as `flashcard` when the word has no scored reviews, otherwise as `write_translation`.

Fill-the-gap practice is not a review mode: the agent writes it as a learning exercise (e.g. kind «fill the gap») with the week's words, the user does it in chat, and at the analysis the agent scores the words in it through `log_vocabulary_reviews`.

**Writing on paper.** The user reads the list from the `spelling` page, leaves it without submitting and sends the photo to the chat. The agent matches it with the pending `spelling` reviews and scores them, after which they are gone from the page. The list is last in the queue, so leaving it blocks nothing.

**Word card.** Term, translation, hint and notes. In `flashcard` it opens with «Show», before the score, with the two score buttons under it. In the other web modes the page stops on it after a score of 1 or 2, with a «Next» button, so a word the user doesn't know is studied instead of skipped. After a score of 3-5 the next review opens right away, with the result of the previous one (expected answer and score) on top. After a `spelling` list the page shows the results of all its words, with the word card for scores 1 and 2, and «Next». Hint and notes are left out when empty. Notes hold the breakdown of the word (root, ending, related words) under the line with the set the word came from; the agent picks new words by that line, so it stays when the breakdown is added.

**Your answer.** When the score in `write_translation`, `syllables` or `spelling` is below 5 and something was answered, the result (word card or result line) shows «Your answer» next to the expected one, so the user sees what exactly was wrong. For `syllables` it is the picked article and the assembled syllables separated by `·`, with `´` before the marked one: `η ε·θνι·´κο·τι·τα`. The answer is passed to the result page in the URL and is not stored.

**Hint.** One line that helps recall the word before the answer in any mode. It has two parts in a fixed order, separated by ` · `, each up to 10 words:

1. **Meaning**, for `write_translation`, where the term is shown and its meaning is missing: a situation or description in the language of the translation, without the translation or words of the same root
2. **Form**, for `syllables` and `spelling`, where the translation is shown and the term is missing: the first letter or two (a letter pair read as one sound counts as one), then what the term sounds like or is related to, never the whole term. Without a natural likeness only the letters stay

| Word | Hint |
|---|---|
| ο κήπος, сад | Место у дома, где растут деревья и цветы · κή-, звучит как начало «кипарис» |
| κλείνω, закрывать | Делаю это с дверью, когда ухожу · κλ-, похоже на «клин» |
| τους, их | Дом принадлежит Марии и Никосу · τ-, как του, но про нескольких |

The whole line is always shown: the part for the other direction repeats what is already on the page, so it gives nothing away. The agent follows this rule from the tool description, the app doesn't check it. The hint is a field of its own because it is shown before the answer, while notes can give the answer away. Every mode except `flashcard` has a «Hint» button for a word that has one; an answer given with the hint open scores at most 3.

**Syllables.** Each word stores the exact set to show, in display order. The default the agent follows is the word's own syllables plus 4 extra ones (similar in sound or from other words), sorted alphabetically. The agent decides per word: a short word can be split into letter pairs or letters, a phrase into words, or the set can hold whole variants to pick one from.

- The target is the first form of the term without its article, in lower case and without accents: `η μητέρα, η μαμά` → `μητερα`, `χοντρός, -ή, -ό` → `χοντρος`. Forms are separated by `,` `;` `/` or `\`. Syllables are shown without accents too, so they don't give the stress away
- A set is valid only when the target can be assembled from it, each syllable used at most once, spaces ignored
- The article is asked when the term starts with one: `ο`, `η`, `το` as buttons. For `ο / η ηθοποιός` either is right
- The stress is asked by marking one of the assembled syllables. It is not asked when the first form has no accent mark, is a phrase, or is in the set as one whole variant

**Answer check** for `write_translation` and `spelling`. Both strings are trimmed and inner spaces collapsed; text in parentheses in the expected value is optional; an expected value with `,` or `;` holds several variants and the best one counts. A term's forms are also separated by `/` or `\`, and bare endings (`-ή`) are not forms.

| Typed answer | Score |
|---|---|
| Same as expected | 5 |
| Differs only in letter case, or ё written as е | 4 |
| `spelling`: right letters, but the accent or the article (or both) wrong, missing or extra | 3 |
| `spelling`: right by ear, see below, whatever the accent and the article | 3 |
| One typo: one letter added, missing or changed, after ignoring case; only for answers of 4+ letters | 3 |
| Empty («Don't know» button) | 2 |
| Anything else | 1 |

**Answer check** for `syllables`:

| Answer | Score |
|---|---|
| Word, article and stress right | 5 |
| Word right, article or stress (or both) wrong | 3 |
| Word right by ear, see below, whatever the article and stress | 3 |
| «Don't know» button | 2 |
| Word wrong | 1 |

**Right by ear.** A word that sounds right but is written with another letter of the same sound is a spelling mistake, not a forgotten word, so it scores 3 and the word stays on its step. Two words are the same by ear when they are equal after dropping case and accents and replacing the letters of one sound: `η`, `ι`, `υ`, `ει`, `οι`, `υι` are one sound, `ο` and `ω` are one, `ε` and `αι` are one. `ου`, `αυ`, `ευ` and `ηυ` are sounds of their own, their `υ` is not replaced. E.g. `βλεπο` for `βλέπω`, `εθνικοτιτα` for `εθνικότητα`.

**Mastery** is a percentage, 0-100, of a skill and of a word; 80% and above means confidently mastered. It is computed at read time, never stored or set by hand, with one formula for both: start at 0%, then walk the scores oldest first, adding each score's step and keeping the value within 0-100.

| Score | 5 | 4 | 3 | 2 | 1 |
|---|---|---|---|---|---|
| Step | +20 | +10 | 0 | −10 | −20 |

A skill's scores come from its reviewed exercises, a word's from its scored reviews; unscored ones do not count. So four perfect results in a row reach 80%. Changing the steps later recomputes every mastery from the same history.

**Uncertainty** grows with the time since the last practice and applies a **debuff** to mastery. Both are computed at read time against now, with one formula for skills and words:

```
S         = 3 + 0.6 × mastery          stability in days: strong items are forgotten slower
U         = t / (t + S)                t = days since the last practice; 0 right after it, 50% after S days
debuff    = mastery × U × 0.5          at most half of mastery is lost after a very long pause
effective = mastery − debuff
```

Last practice is the latest scored review for a word (planned or indirect) and the latest answered exercise for a skill; any result resets `U` to 0, a bad one included, since mastery already took it into account. With no practice, `U` is 100% and the debuff is 0.

| Item | Mastery | Without practice | U | Shown as |
|---|---|---|---|---|
| Word | 80% | 2 weeks | 22% | 80% (−9%), uncertainty 22% |
| Word | 80% | 51 days | 50% | 80% (−20%), uncertainty 50% |
| Word | 80% | half a year | 78% | 80% (−31%), uncertainty 78% |
| Word | 20% | 2 weeks | 48% | 20% (−5%), uncertainty 48% |

Effective mastery is what counts as "mastered" (≥80%) in plan stats and what `max_mastery` filters by, so a word mastered long ago comes back as a review candidate.

Exercise state is computed from its fields: `planned` (no answer), `answered` (answer, no score), `reviewed` (score).

Where each part happens:

- **Exercises: only in chat.** The agent gives the due exercise, the user answers, often handwritten on paper and sent as a photo, and the agent saves the recognized answer word for word. The web only shows them, read-only: planned ones and the history.
- **Word reviews: on the web**, in the mode the agent planned. Only `spelling` can also be done on paper: the user sends a photo to the chat and the agent scores the planned reviews. Besides those, the only reviews the agent writes are scores for words it finds in exercise answers.
- **Vocabulary management**: both on the web (list, search, add, edit, delete) and through MCP.
- Plans, skills, planning and scoring are done only through MCP.

Plans and skills are never deleted in this version: a plan leaves the default list through its status. Learning has no link to activities.

## Architecture Diagrams

### Entity Relation Diagram

```mermaid
erDiagram
    LEARNING_PLANS ||--o{ SKILLS : "breaks into"
    LEARNING_PLANS ||--o{ VOCABULARY : "collects"
    SKILLS ||--o{ LEARNING_EXERCISES : "practiced by"
    SKILLS |o..o{ VOCABULARY : "optional topic"
    VOCABULARY ||--o{ VOCABULARY_REVIEWS : "reviewed in"

    LEARNING_PLANS {
        bigint id PK
        bigint user_id
        varchar name
        text description "goal, nullable"
        varchar status "active | paused | completed"
        timestamp created_at
        timestamp updated_at
    }

    SKILLS {
        bigint id PK
        bigint user_id
        bigint learning_plan_id FK
        varchar name
        timestamp created_at
        timestamp updated_at
        int mastery "computed 0-100 from exercise scores, not stored"
        int uncertainty "computed 0-100 from days since last practice, not stored"
        int debuff "computed from mastery and uncertainty, not stored"
    }

    LEARNING_EXERCISES {
        bigint id PK
        bigint user_id
        bigint skill_id FK
        varchar kind "nullable, free text"
        text content "exercise text"
        timestamp planned_for "midnight of the planned day"
        text answer "nullable, user's answer as written"
        timestamp answered_at "nullable"
        smallint score "nullable, 1-5"
        text note "nullable, mistakes and corrections"
        timestamp reviewed_at "nullable"
        timestamp created_at
    }

    VOCABULARY {
        bigint id PK
        bigint user_id
        bigint learning_plan_id FK
        bigint skill_id FK "nullable"
        varchar term
        varchar translation
        text notes "nullable"
        text hint "nullable, meaning and form parts"
        text_array syllables "nullable, set to show in display order"
        timestamp created_at
        timestamp updated_at
        int mastery "computed 0-100 from review scores, not stored"
        int uncertainty "computed 0-100 from days since last review, not stored"
        int debuff "computed from mastery and uncertainty, not stored"
    }

    VOCABULARY_REVIEWS {
        bigint id PK
        bigint user_id
        bigint vocabulary_id FK
        timestamp planned_for "midnight of the planned day"
        smallint score "1-5, NULL while pending"
        varchar mode "planned mode; NULL only on reviews created before modes"
        timestamp reviewed_at "NULL while pending"
        timestamp created_at
    }
```

### C4 Context Diagram

```mermaid
graph TB
    User((User))
    Agent[AI agent via MCP]

    subgraph App[personal app]
        Web["GET /web/learning<br/>GET /web/learning/:id<br/>GET /web/learning/:id/exercises<br/>GET, POST /web/learning/:id/review<br/>GET, POST /web/learning/:id/vocabulary<br/>GET, POST /web/learning/:id/vocabulary/:word_id<br/>POST /web/learning/:id/vocabulary/:word_id/delete"]
        MCP["create_learning_plan, edit_learning_plan<br/>list_learning_plans, get_learning_plan<br/>create_skill, edit_skill<br/>create_learning_exercises, edit_learning_exercise<br/>submit_learning_exercise, review_learning_exercises<br/>delete_learning_exercise, list_learning_exercises<br/>add_vocabulary, edit_vocabulary, delete_vocabulary<br/>fill_vocabulary_cards<br/>list_vocabulary, search_vocabulary<br/>plan_vocabulary, cancel_vocabulary_reviews<br/>log_vocabulary_reviews, list_vocabulary_reviews"]
        Repo[Repository]
    end

    DB[(PostgreSQL: learning_plans, skills,<br/>learning_exercises, vocabulary,<br/>vocabulary_reviews)]

    User -->|reviews words in planned modes, manages words, reads history| Web
    User -->|does exercises, sends photos of written words, weekly planning and analysis| Agent
    Agent --> MCP
    Web --> Repo
    MCP --> Repo
    Repo --> DB
```

## Database Schema

### SQL DDL

```sql
-- gateways/db/migrations/learning.sql
CREATE TABLE IF NOT EXISTS learning_plans (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    status VARCHAR(20) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'completed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS skills (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    learning_plan_id BIGINT NOT NULL REFERENCES learning_plans(id),
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS learning_exercises (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    skill_id BIGINT NOT NULL REFERENCES skills(id),
    kind VARCHAR(100),
    content TEXT NOT NULL,
    planned_for TIMESTAMPTZ NOT NULL,
    answer TEXT,
    answered_at TIMESTAMPTZ,
    score SMALLINT,
    note TEXT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS vocabulary (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    learning_plan_id BIGINT NOT NULL REFERENCES learning_plans(id),
    skill_id BIGINT REFERENCES skills(id),
    term VARCHAR(255) NOT NULL,
    translation VARCHAR(255) NOT NULL,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS vocabulary_reviews (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    vocabulary_id BIGINT NOT NULL REFERENCES vocabulary(id) ON DELETE CASCADE,
    planned_for TIMESTAMPTZ NOT NULL,
    score SMALLINT,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- word card, filled by the agent before the word is practiced
ALTER TABLE vocabulary ADD COLUMN IF NOT EXISTS hint TEXT;
ALTER TABLE vocabulary ADD COLUMN IF NOT EXISTS syllables TEXT[]; -- shown set in display order

-- planned or done mode; NULL only on reviews created before modes.
-- pairs is retired and stays for old rows
ALTER TABLE vocabulary_reviews ADD COLUMN IF NOT EXISTS mode VARCHAR(20);
ALTER TABLE vocabulary_reviews DROP CONSTRAINT IF EXISTS vocabulary_reviews_mode_check;
UPDATE vocabulary_reviews SET mode = 'spelling' WHERE mode = 'write_term'; -- renamed
ALTER TABLE vocabulary_reviews ADD CONSTRAINT vocabulary_reviews_mode_check
    CHECK (mode IN ('flashcard', 'write_translation', 'syllables', 'spelling', 'exercise', 'pairs'));
```

## Go Code Structure

### Domain Models

```go
// domain/learning.go

type LearningPlanStatus string

const (
    LearningPlanActive    LearningPlanStatus = "active"
    LearningPlanPaused    LearningPlanStatus = "paused"
    LearningPlanCompleted LearningPlanStatus = "completed"
)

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

// CheckAnswer scores a typed translation against the expected value (5, 4, 3, 2 or 1, see Answer check)
func CheckAnswer(answer string, expected string) int

// CheckTerm scores a typed term the same way, plus accent and article mistakes
func CheckTerm(answer string, term string) int

// SyllableTask is what the syllables mode asks for a word, computed from its term and syllables
type SyllableTask struct {
    Articles  []string // accepted articles; empty = not asked
    Target    string   // first form, lower case, no accents, no spaces
    AskStress bool
    Syllables []string // shown set in display order, no accents
}

// SyllableAnswer is what the user assembled
type SyllableAnswer struct {
    Article string
    Picked  []int // indexes in SyllableTask.Syllables, in assembled order; empty = «Don't know»
    Stress  *int  // position in Picked
}

// NewSyllableTask fails when the target can't be assembled from the syllables;
// the same check validates syllables on every write
func NewSyllableTask(term string, syllables []string) (*SyllableTask, error)

// Check scores the answer (5, 3, 2 or 1, see Answer check)
func (t *SyllableTask) Check(answer SyllableAnswer) int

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
    ID           int64      `json:"id" db:"id"`
    UserID       int64      `json:"-" db:"user_id"`
    VocabularyID int64      `json:"vocabulary_id" db:"vocabulary_id"`
    PlannedFor   time.Time  `json:"planned_for" db:"planned_for"`
    Score        *int       `json:"score,omitempty" db:"score" jsonschema:"1-5; empty while pending"`
    Mode         *VocabularyReviewMode `json:"mode,omitempty" db:"mode" jsonschema:"Planned mode, kept once done; empty on reviews created before modes"`
    ReviewedAt   *time.Time `json:"reviewed_at,omitempty" db:"reviewed_at"`
    CreatedAt    time.Time  `json:"created_at" db:"created_at"`
    // Read-only, joined from vocabulary
    Term        string  `json:"term" db:"term"`
    Translation string  `json:"translation" db:"translation"`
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
func ComputeMastery(scores []int, lastPracticedAt *time.Time, now time.Time) MasteryState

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
```

### Repository Interface

```go
// Learning plans
CreateLearningPlan(ctx context.Context, plan *domain.LearningPlan) (int64, error)
GetLearningPlan(ctx context.Context, planID int64, userID int64) (*domain.LearningPlan, error)
ListLearningPlans(ctx context.Context, filter domain.LearningPlanFilter) ([]domain.LearningPlan, error) // active first, then paused, then completed; newest first inside a status
UpdateLearningPlan(ctx context.Context, plan *domain.LearningPlan) error

// Skills
CreateSkill(ctx context.Context, skill *domain.Skill) (int64, error)
GetSkill(ctx context.Context, skillID int64, userID int64) (*domain.Skill, error)
ListSkills(ctx context.Context, planID int64, userID int64) ([]domain.Skill, error) // one query: fills read-only fields, Scores via ARRAY_AGG(score ORDER BY reviewed_at) grouped by skill; ordered by created_at ASC
UpdateSkill(ctx context.Context, skill *domain.Skill) error

// Learning exercises
CreateLearningExercises(ctx context.Context, exercises []domain.LearningExercise) ([]int64, error) // one transaction
GetLearningExercise(ctx context.Context, exerciseID int64, userID int64) (*domain.LearningExercise, error)
ListLearningExercises(ctx context.Context, filter domain.LearningExerciseFilter) ([]domain.LearningExercise, error)
CountLearningExercises(ctx context.Context, filter domain.LearningExerciseFilter) (int, error) // ignores Limit and Offset
GetLearningExerciseStats(ctx context.Context, userID int64, planIDs []int64, dueAt time.Time) ([]domain.LearningExerciseStats, error)
UpdateLearningExercise(ctx context.Context, exercise *domain.LearningExercise) error // kind, content, planned_for
SubmitLearningExerciseAnswer(ctx context.Context, exerciseID int64, userID int64, answer string, answeredAt time.Time) error
ReviewLearningExercises(ctx context.Context, userID int64, reviews []domain.LearningExerciseReview) error // one transaction
DeleteLearningExercise(ctx context.Context, exerciseID int64, userID int64) error

// Vocabulary
CreateVocabulary(ctx context.Context, words []domain.VocabularyWord) ([]int64, error) // one transaction
ListVocabulary(ctx context.Context, filter domain.VocabularyFilter) ([]domain.VocabularyWord, error) // one query: fills read-only fields, Scores via ARRAY_AGG(score ORDER BY reviewed_at) grouped by word
CountVocabulary(ctx context.Context, filter domain.VocabularyFilter) (int, error) // ignores Limit and Offset
SearchVocabulary(ctx context.Context, filter domain.VocabularySearchFilter) ([]domain.VocabularyWord, error) // one query, same read-only fields and Scores as ListVocabulary
FindVocabularyTerms(ctx context.Context, planID int64, userID int64, terms []string) ([]string, error) // case-insensitive; returns terms already in the plan
CountDueVocabularyReviews(ctx context.Context, userID int64, planIDs []int64, dueAt time.Time) (map[int64]int, error) // per plan
UpdateVocabulary(ctx context.Context, words []domain.VocabularyWord) error // one transaction; term, translation, notes, skill, hint, syllables
DeleteVocabulary(ctx context.Context, wordID int64, userID int64) error // its reviews go with it

// Vocabulary reviews
CreateVocabularyReviews(ctx context.Context, reviews []domain.VocabularyReview) ([]int64, error) // one transaction; pending ones with a planned mode from plan_vocabulary
ListVocabularyReviews(ctx context.Context, filter domain.VocabularyReviewFilter) ([]domain.VocabularyReview, error)
CountVocabularyReviews(ctx context.Context, filter domain.VocabularyReviewFilter) (int, error) // ignores Limit and Offset
RecordVocabularyReviews(ctx context.Context, userID int64, results []domain.VocabularyReviewResult) error // one transaction; pending only
LogVocabularyReviews(ctx context.Context, userID int64, indirect []domain.VocabularyReview, results []domain.VocabularyReviewResult) error // one transaction: creates done exercise reviews and records pending spelling ones
DeleteVocabularyReviews(ctx context.Context, userID int64, reviewIDs []int64) error // one transaction; pending only
```

## MCP Tools

### create_learning_plan
Creates a plan in `active` with a name and an optional description.

### edit_learning_plan
Partial update of name, description and status. Any status can change to any other.

### list_learning_plans
Lists plans with optional `statuses` (default: `active` and `paused`). Each plan includes its skill count, exercise stats and vocabulary stats.

### get_learning_plan
Returns one plan with its skills (mastery, uncertainty, debuff and effective mastery, answered and planned exercises, last practiced date, last score), exercise stats (planned, due, awaiting review) and vocabulary stats (total, due, unscheduled, mastered, average mastery).

### create_skill
Adds a skill to a plan. The name must be unique inside the plan, ignoring case.

### edit_skill
Renames a skill.

### create_learning_exercises
Creates 1-50 planned exercises for the coming days: skill, full text, optional kind and planned day. The day cannot be in the past. All or nothing.

### edit_learning_exercise
Partial update of kind, text and planned day of an exercise with no answer yet, also used to move a missed exercise to another day. Fails once it is answered.

### submit_learning_exercise
Saves the user's answer given in chat. When the answer is a photo of handwriting, the agent saves the recognized text word for word, mistakes included. Fails on an empty answer or an exercise that already has one.

### review_learning_exercises
Saves the weekly analysis: 1-50 results of `exercise_id`, score 1-5 and optional note. Fails on an exercise with no answer. A reviewed exercise can be reviewed again to correct it. All or nothing. The skill's mastery follows from the scores.

### delete_learning_exercise
Deletes one exercise by id in any state, returning what was deleted.

### list_learning_exercises
Exercises with full text and skill names, for a `skill_id` or a `learning_plan_id`, exactly one of them. Optional `states` and `due_only` (planned day has come). Newest planned day first, or earliest first when `states` is only `planned`. Paginated via `limit` (default 20) and `offset`. Used both to give today's exercises in chat and for the weekly analysis.

### add_vocabulary
Adds 1-50 words to a plan: term, translation, optional notes, skill (must belong to the plan), hint and syllables (validated as in `fill_vocabulary_cards`). A new word has 0% mastery and no reviews. All or nothing: a term already in the plan or repeated in the call fails the whole call, and the error lists those terms.

### edit_vocabulary
Partial update of term, translation, notes, skill, hint and syllables. `notes: ""`, `hint: ""`, `syllables: []` and `skill_id: 0` clear those fields. A new term that the word's syllables no longer assemble into fails, unless the call also changes or clears the syllables. Reviews are untouched.

### fill_vocabulary_cards
Fills the cards of 1-50 words before they are planned: entries of `word_id` with any of `hint`, `notes` and `syllables`; only provided fields change, and `notes` replaces the whole text, so the description tells the agent to keep the set line. Syllables are 2-20 non-empty items in display order, and the word must be possible to assemble from them. The description tells the agent the default set (own syllables plus 4 extra, alphabetical) and when to deviate from it. An entry with no fields, a repeated word, or an unknown or another user's word fails. All or nothing.

### delete_vocabulary
Deletes one word by id together with its reviews, returning what was deleted.

### list_vocabulary
Words of a plan with notes, hint, syllables, mastery, uncertainty, debuff, effective mastery and computed review fields (scored review count, last review and its score, next planned day), least recently reviewed first, never reviewed on top. Optional `max_mastery` on effective mastery (e.g. 79 for words not mastered or slipping) and `unscheduled` (no pending review). Paginated via `limit` (default 50) and `offset`. With `max_mastery` the action loads all words of the plan in one query, filters by mastery, then pages, since mastery is not in SQL.

### search_vocabulary
Finds words by 1-5 `query_variants` in term, translation and notes, optionally inside one plan. Standard text search ranking. Returns the same mastery and computed review fields as `list_vocabulary`.

### plan_vocabulary
Plans word reviews: 1-100 entries of `word_id` and `reviews`, each a `date` and a `mode` (`flashcard`, `write_translation`, `syllables`, `spelling`), one pending review per date. A date in the past, another mode, a word that already has a pending review on that day, or `syllables` for a word without a syllable set fails. All or nothing. The tool description tells the agent what each mode does; for `flashcard`, that the user sees the word card before scoring themselves.

### cancel_vocabulary_reviews
Deletes 1-100 pending reviews by id, e.g. missed reviews the agent replans. A review with a result cannot be deleted. All or nothing.

### log_vocabulary_reviews
Records 1-100 scores 1-5 given by the agent, each entry with exactly one of:

- `word_id`: an indirect review, by how well the word was used in an exercise answer, saved as a scored review dated today with mode `exercise`. Pending reviews of the word are untouched
- `review_id`: the result of a planned `spelling` review that is due, written on paper and checked from the photo

A score outside 1-5, a review that is not `spelling`, already scored or not due yet, or an unknown or another user's word or review fails. All or nothing.

### list_vocabulary_reviews
Reviews of a plan with term, translation and mode, for the weekly analysis (which mode a word failed in): scored reviews in a `reviewed_from` / `reviewed_to` window (newest first), or pending ones with `pending: true` (earliest first), which is also where the agent finds the `spelling` reviews to match a photo with. Optional `vocabulary_id` returns one word's full history. Paginated via `limit` (default 100) and `offset`.

## HTTP Handlers

### GET /web/learning
Table of plans, one row per plan, linking to its page: name, status, skills, exercises due, words due. Uses `?status=` to show plans with one status; the default shows `active` and `paused`. Nav item «Learning».

### GET /web/learning/:id
Plan page: description, then stat tiles for exercises (due, awaiting review), then a skills table (name, mastery shown as `80% (−20%)`, uncertainty %, answered, planned, last practiced, last score) whose rows link to the skill's exercise history. «Vocabulary» and «Exercises» links are always shown, so the first word can be added from the web. When the plan has words, stat tiles show total, due, unscheduled, mastered and average mastery, and when reviews are due, one «Learn words (N)» button to `/web/learning/:id/review`. 404 for a missing or foreign plan.

### GET /web/learning/:id/exercises
Exercises of a plan, or of one skill with `?skill_id=N`, read-only, in two sections. «Planned»: every exercise without an answer, earliest planned day first, not paginated; each card shows skill, kind, planned day with «Missed» when the day has passed or «Today», and the full `content` with line breaks kept. «History»: answered exercises, newest planned day first, paginated with `?page=N`; each card shows skill, kind, answer date, score or «Not reviewed», then the full `content`, `answer` and `note` with line breaks kept. Each section has its own empty state. A link leads back to the plan. 404 for a missing or foreign plan, or a skill outside the plan.

### GET /web/learning/:id/review
The review session: the earliest due review in its planned mode, with the number of reviews left, and once only `spelling` reviews are left, up to 10 of them on one page. Each due review is its own card, so a word with a missed review and today's review comes twice (in `spelling`, in the next list). With `?last=ID1,ID2` (set by the POST redirect) shows the word card, the result line or the list results (see Word card). `?answer_ID=` next to `?last=` carries what was answered, for «Your answer», shown only for a review in `?last=`. `?show=ID` opens the word card of the `flashcard` review on the page, and is ignored for any other review. `?hint=ID` opens the hint of a review on the page and can repeat; the «Hint» button is a GET submit of the form, so what was typed comes back through the URL. With nothing due, shows an empty state and a link back to the plan. A `syllables` review of a word whose set has been cleared since is shown as `write_translation`. 404 for a missing or foreign plan.

- `flashcard`: the term with «Show», a GET submit that records nothing; with `?show=ID` the word card with «Remembered» and «Didn't remember»
- `write_translation`: the term and a text input, with «Check», «Don't know» and «Hint»
- `spelling`: a list of translations, each with a text input and «Hint», one «Check» for the whole list, and a line saying the words can be written on paper and sent to the chat
- `syllables`: the translation, article buttons, the syllable set in stored order and the word being assembled, with «Check», «Don't know» and «Hint». Deviation from «no client-side JS»: a small inline script moves tapped syllables into the word and back and marks the stressed one; the answer is checked on the server

### POST /web/learning/:id/review
Checks the posted answer in the mode the review was shown in, caps the score at 3 when the hint was open, records score and mode through one `RecordVocabularyReviews` call, then redirects `303` to `GET /web/learning/:id/review?last=...`, with `answer_ID` for each answer that scored below 5 and wasn't empty. After a `flashcard` the redirect has no `?last=`: the user has just read the card, so the next review opens without a result. In a `spelling` list an empty input counts as «Don't know», but a list with every input empty is an error, so a list left for paper can't be failed by accident. A review that already has a result, for example after a double submit, or is not due yet, an unknown button, or an assembled word with a missing article or stress mark, re-renders the page with an inline error and records nothing. 404 for a missing or foreign plan, or a review of a word outside the plan.

### GET /web/learning/:id/vocabulary
Vocabulary of one plan: a form to add a word (term, translation, notes, skill dropdown), a search input (`q`, comma-separated phrases), then a paginated table (`?page=N`): term, translation, notes, skill, mastery shown as `80% (−20%)`, uncertainty %, last score, next review. Rows link to the edit page. Without `q`, newest words first. With `q`, the same search as `search_vocabulary` inside this plan, and more than 5 phrases shows an inline error. A link leads back to the plan. 404 for a missing or foreign plan.

### POST /web/learning/:id/vocabulary
Adds one word through the same validation and repository calls as `add_vocabulary`, then redirects `303` to `GET /web/learning/:id/vocabulary`. On a validation error, including a term already in the plan, re-renders the page with an inline error and the typed values, and creates nothing. 404 for a missing or foreign plan.

### GET /web/learning/:id/vocabulary/:word_id
Edit page of one word: form with term, translation, notes, skill dropdown (with a «No skill» item), hint and syllables (comma-separated, in display order), read-only mastery with its debuff and uncertainty, then the word's review history (planned day, mode, score, review date), newest first, and a delete button inside `<details>` to guard against a misclick. 404 for a missing or foreign plan, or a word outside the plan.

### POST /web/learning/:id/vocabulary/:word_id
Saves the form through the same validation and repository calls as `edit_vocabulary`: empty notes, hint, syllables and «No skill» clear those fields. Redirects `303` to `GET /web/learning/:id/vocabulary`. On a validation error re-renders the edit page with an inline error and changes nothing. 404 as on the edit page.

### POST /web/learning/:id/vocabulary/:word_id/delete
Deletes the word and its reviews through the same repository call as `delete_vocabulary`, then redirects `303` to `GET /web/learning/:id/vocabulary`. 404 as on the edit page.

## Configuration

- **Display timezone**: `Asia/Nicosia`; planned days of exercises and reviews are stored as midnight of that day
- **Mastery**: starts at 0, kept within 0-100; 80 = confidently mastered
- **Mastery steps** (skills and words): score 5 → +20, 4 → +10, 3 → 0, 2 → −10, 1 → −20
- **Stability**: `S = 3 + 0.6 × mastery` days (3 at 0%, 51 at 80%, 63 at 100%)
- **Debuff factor**: 0.5, the share of mastery lost at 100% uncertainty
- **Flashcard scores**: «Remembered» 5, «Didn't remember» 2
- **Syllables scores**: all right 5, wrong article or stress, or right by ear 3, «Don't know» 2, wrong word 1
- **Hint**: two parts separated by ` · `; score capped at 3
- **Word card**: shown before the score in `flashcard`, after scores 1-2 in the other modes
- **Syllable set**: 2-20 items; default is the word's syllables plus 4
- **Typed answer scores**: exact 5, case or ё/е 4, one typo 3, accent or article mistake in a term 3, «Don't know» 2, wrong 1
- **`spelling` list**: at most 10 words
- **Typo tolerance**: edit distance 1, only for answers of 4+ letters
- **list_learning_exercises limit**: default 20
- **list_vocabulary limit**: default 50
- **list_vocabulary_reviews limit**: default 100
- **Batch size**: at most 50 entries in `create_learning_exercises`, `review_learning_exercises`, `add_vocabulary` and `fill_vocabulary_cards`; at most 100 in `plan_vocabulary`, `cancel_vocabulary_reviews` and `log_vocabulary_reviews`
- **Web vocabulary page size**: 50 words
- **Web exercise history page size**: 20 entries

## E2E Tests

`tests/learning_plans_test.go`:

- `TestCreateLearningPlan`: created as `active`; empty name fails
- `TestEditLearningPlan`: each field alone; status change; no fields fails; invalid status fails; another user's plan fails
- `TestListLearningPlans`: default hides `completed`; `statuses` filter; skill count, exercise stats and vocabulary stats filled; other user's plans not returned
- `TestGetLearningPlan`: skills with mastery, answered and planned counts, last practiced date and last score; exercise stats; vocabulary stats with due, unscheduled, mastered and average mastery; plan without words or skills; another user's plan fails

`tests/learning_skills_test.go`:

- `TestCreateSkill`: created with 0% mastery; duplicate name in another case fails; same name in another plan succeeds; empty name fails; another user's plan fails
- `TestEditSkill`: renames; empty name fails; duplicate name fails; another user's skill fails
- `TestSkillMastery`: scores 5, 5, 5, 5 → 80; 5 then 1 → 0; 1 at 0% stays 0; six 5s stay at 100; score 3 changes nothing; answered but unreviewed exercises not counted; re-reviewing an exercise recomputes with the new score; uncertainty counted from the latest answered exercise

`tests/learning_exercises_test.go`:

- `TestCreateLearningExercises`: several exercises saved as `planned` with multi-line text kept word for word; planned day stored as midnight `Asia/Nicosia`; without kind; empty content, past day, 0 or more than 50 entries and another user's skill create nothing
- `TestEditLearningExercise`: each field alone; moves a missed exercise to a later day; no fields fails; answered exercise fails; another user's exercise fails
- `TestSubmitLearningExercise`: answer stored word for word with `answered_at`; state becomes `answered`; empty answer fails; second answer fails and keeps the first; another user's exercise fails
- `TestReviewLearningExercises`: score and note saved, state becomes `reviewed`; several in one call; second review overwrites; score outside 1-5, unanswered exercise, 0 or more than 50 entries and another user's exercise change nothing in the whole call
- `TestDeleteLearningExercise`: deleted and returned in each state; unknown id fails; another user's exercise fails
- `TestListLearningExercises`: by skill; by plan; `states` filter; `due_only` hides future days; newest first; earliest first for `planned` only; full text returned; limit and offset; both or neither of `skill_id` and `learning_plan_id` fails; other user's exercises not returned

`tests/learning_vocabulary_test.go`:

- `TestAddVocabulary`: new word has 0% mastery and no reviews; several words in one call; term already in the plan or repeated in the call, any case, adds nothing and lists the terms; same term in another plan succeeds; skill of another plan fails; with a card; syllables that don't assemble into the term add nothing; empty term or translation fails; 0 or more than 50 words fails; another user's plan fails
- `TestEditVocabulary`: each field alone; `notes: ""`, `hint: ""`, `syllables: []` and `skill_id: 0` clear those fields; reviews unchanged; a new term the syllables don't assemble into fails, and succeeds with new syllables in the same call; no fields fails; duplicate term fails; skill of another plan fails; another user's word fails
- `TestFillVocabularyCards`: several words in one call; only provided fields change; syllable order kept; sets accepted for the first form of several (`η μητέρα, η μαμά`; `χοντρός, -ή, -ό`; `ο / η ηθοποιός`), letter pairs, single letters, words of a phrase, whole variants; a set missing a syllable or using one twice, 1 or more than 20 items, an entry with no fields, a repeated word, an unknown or another user's word, 0 or more than 50 entries change nothing in the whole call
- `TestDeleteVocabulary`: word and its reviews deleted and returned; unknown id fails; another user's word fails
- `TestListVocabulary`: never reviewed first, then least recently reviewed; mastery, scored review count, last score and next planned day computed from reviews; `max_mastery` filter; `unscheduled` filter; limit and offset; other user's words not returned
- `TestSearchVocabulary`: matches term, translation and notes, ignoring case; ranked by `match_count`, then newest first; plan filter; mastery and review fields returned; 0 or more than 5 variants or an empty variant fails; other user's words not returned
- `TestWordMastery`: four 5s → 80; 5 then 1 → 0; 2 at 0% stays 0; 3 changes nothing; six 5s stay at 100; pending reviews not counted; planned and indirect scores counted together in `reviewed_at` order
- `TestMasteryUncertainty`: mastery 80 reviewed today → uncertainty 0, debuff 0; 14 days ago → uncertainty 22, debuff 9, effective 71; 51 days ago → uncertainty 50, debuff 20; mastery 20, 14 days ago → uncertainty 48, debuff 5; no practice → uncertainty 100, debuff 0; an indirect review resets uncertainty; a word at 80% after 51 days is not counted as mastered and is returned by `max_mastery: 79`

`tests/learning_vocabulary_reviews_test.go`:

- `TestPlanVocabulary`: one and several reviews of a word create pending reviews at midnight `Asia/Nicosia` with their modes; several words in one call; a scored review on that day does not block planning; no reviews, a past date, a missing, retired or `exercise` mode, `syllables` for a word without a set, a word with a pending review on that day, an unknown or another user's word, 0 or more than 100 entries change nothing in the whole call
- `TestCancelVocabularyReviews`: pending reviews deleted; a review with a result, an unknown or another user's review, 0 or more than 100 ids delete nothing in the whole call
- `TestLogVocabularyReviews`: scores 4 and 2 create scored reviews dated today with mode `exercise` and move mastery by +10 / −10; pending reviews of the word untouched; a due `spelling` review gets its score by `review_id`; both kinds in one call; both or neither id, a review in another mode, already scored or not due yet, a score outside 1-5, an unknown or another user's word or review, 0 or more than 100 entries change nothing in the whole call
- `TestListVocabularyReviews`: scored reviews in a `reviewed_from` / `reviewed_to` window, newest first; `pending: true` earliest first; `vocabulary_id` returns one word's full history; term and translation joined; mode returned; limit and offset; other user's reviews not returned

`tests/learning_web_test.go`:

- `TestLearningWeb_PlanList`: default hides `completed`; `?status=` filter; due counts for exercises and words; rows link to plan pages; empty state; other user's plans not shown
- `TestLearningWeb_PlanPage`: skills table with mastery as `80% (−20%)` and uncertainty, and rows linking to skill history; vocabulary and exercises links always shown; exercise tiles; plan with words shows word tiles with mastered count and average mastery; with due reviews one «Learn words» button with their count; no button when nothing is due; plan without words shows no word tiles; missing or foreign plan 404s
- `TestLearningWeb_ExerciseHistory`: planned section shows exercises without an answer, earliest first, with full content, kind and planned day, «Missed» for a past day and «Today» for today, and not in the history; history shows answered exercises of all its skills, newest first, with full content, answer, note, kind and score; unreviewed one shows «Not reviewed»; `?skill_id=N` filters both sections to one skill; 21 history entries split into two pages while the planned section stays on every page; another plan's and another user's entries not shown; empty state of each section; skill outside the plan and missing or foreign plan 404
- `TestLearningWeb_ReviewQueue`: earliest due review first, each in its planned mode, with the number left; `spelling` reviews only after all the others; future and done reviews hidden; a word with two due reviews comes twice; a pending review without a mode shown as `flashcard` for a never scored word, otherwise as `write_translation`; empty state when nothing is due
- `TestLearningWeb_ReviewFlashcard`: translation, hint and notes not on the page before «Show»; `?show=ID` shows the word card with both score buttons and records nothing, the review stays due; `?show=` of another review ignored; «Remembered» stores 5, «Didn't remember» 2, with mode `flashcard`; the redirect page shows the next review, without a card or a result line
- `TestLearningWeb_ReviewWrite`: exact answer 5; other case 4; ё as е 4; one typo 3; one typo in a 3-letter word 1; «Don't know» 2; wrong 1; any variant of `a, b` accepted; text in parentheses optional; typed text not stored
- `TestLearningWeb_ReviewSpelling`: 11 due words split into lists of 10 and 1; translations shown, terms not; exact with article 5; other case 4; accent wrong or missing 3; article wrong or missing 3; both 3; one typo 3; typo plus wrong article 1; right by ear 3 (`βλεπο`, several letters, also with a wrong article), `ου` for `οι` 1; any form of `η μητέρα, η μαμά` accepted, `-ή` alone not; either article for `ο / η`; empty input 2; every input empty re-renders with an error and records nothing; one submit records the whole list; the results page shows every word, with cards for scores 1 and 2; a word scored through `log_vocabulary_reviews` is gone from the list
- `TestLearningWeb_ReviewSyllables`: syllables in stored order without accents; all right 5; wrong article, wrong stress or both 3; «Don't know» 2; wrong word 1; right by ear 3, also with a wrong stress; repeated syllables interchangeable; either article accepted for `ο / η`; no article asked for a term without one; no stress asked for a term without an accent, a phrase and a whole variant; missing article or stress re-renders with an error and records nothing; a cleared set falls back to `write_translation`
- `TestLearningWeb_ReviewHint`: button only for a word with a hint; `?hint=ID` shows it; right answer with the hint 3, wrong 1; in a `spelling` list only the hinted word is capped, and typed answers are kept when a hint is opened; `?hint=` of another review ignored
- `TestLearningWeb_ReviewWordCard`: after scores 1 and 2 the card with hint and notes and no next review; after 3-5 the result line with the next review; empty hint and notes left out; `?last=` of another plan's or user's review ignored
- `TestLearningWeb_ReviewYourAnswer`: shown for scores 1, 3 and 4 in `write_translation`, `syllables` (article, syllables, stress) and `spelling`; not shown for 5, «Don't know» and empty inputs; markup in it is escaped; `answer_ID` of a review outside `?last=` ignored
- `TestLearningWeb_ReviewErrors`: a review with a score or not due yet re-renders with an error and changes nothing; review of a word outside the plan, foreign review and foreign plan 404, recording nothing; old `/review/:mode` URLs 404
- `TestLearningWeb_VocabularyList`: newest first; 51 words split into two pages; mastery as `80% (−20%)`, uncertainty, last score and next review shown; rows link to edit pages; another plan's words not shown; empty state; missing or foreign plan 404s
- `TestLearningWeb_VocabularySearch`: two comma-separated phrases match term, translation or notes, ignoring case, ranked by match count; another plan's words not found; more than 5 phrases shows an error
- `TestLearningWeb_VocabularyAdd`: word saved with 0% mastery and no reviews, redirect `303`; with a skill; empty term or translation and a duplicate term re-render with an error and the typed values, creating nothing; skill of another plan fails; foreign plan 404s
- `TestLearningWeb_VocabularyEdit`: page shows the word's values, mastery and review history, newest first; saving changes the fields, keeps reviews, redirects `303`; empty notes, hint, syllables and «No skill» clear those fields; syllables that don't assemble into the term, empty term and duplicate term re-render with an error, changing nothing; word outside the plan and foreign word 404
- `TestLearningWeb_VocabularyDelete`: word and its reviews deleted, redirect `303`; word outside the plan and foreign word 404, deleting nothing

## Follow-ups after implementation

- Write a database document with the weekly ritual: what the agent reads, how it picks exercises and words, how scores are assigned
- Document «Греческий A1 — инструкция»: words on paper that are right by ear score 3 too

## Changelog

- **31-12-26** — «Learn words»: the agent plans the mode of every review and the user opens one queue; new mode `syllables`; `flashcard` becomes the first contact with a word, with two buttons; `write_term` renamed to `spelling`, shows up to 10 words at once and can be done on paper, scored by the agent; pairs retired, their history kept; word card (new `hint` and `syllables`, breakdown in notes) filled by the agent, shown after `flashcard` and after a miss; hint button caps the score at 3, a hint has a meaning part and a form part so it helps in both directions (Overview, ERD, C4, DDL, Domain Models, Repository, vocabulary and review MCP tools with new `fill_vocabulary_cards`, plan, review and word pages, Configuration, E2E Tests, Follow-ups); `flashcard` split into «Show» and the score, so the word card comes first; «Your answer» shown for a score below 5; a word right by ear scores 3 in `syllables` and `spelling`; follow-ups done after the deploy removed (Overview, review page, Configuration, E2E Tests, Follow-ups)
- **19-12-26** — achievements removed: Overview no longer mentions them (Overview)
- **18-11-26** — pairs: an inline script disables a picked translation in the other dropdowns and marks it «✓ », the only client-side JS of the subdomain (`GET /web/learning/:id/review/:mode`, E2E Tests)
- **18-11-26** — Greek accents are checked: right letters with a missing, extra or misplaced accent score 3, not 4 (Answer check, Configuration, E2E Tests)
- **18-11-26** — word review modes picked by the user on the plan page: flashcard, pairs, write translation, write term, with automatic answer check and scores; reviews store mode (typed text is not stored); mode `exercise` for indirect reviews; fill-the-gap stays a chat exercise scored via `log_vocabulary_reviews` (Overview, ERD, C4, DDL, Domain Models, Repository, `plan_vocabulary`, `log_vocabulary_reviews`, `list_vocabulary_reviews`, plan page and review handlers, Configuration, E2E Tests)
- **02-11-26** — initial version: plans, skills, exercises created ahead and scored by the agent, vocabulary with review history, computed mastery with uncertainty debuff; MCP tools, web pages (planned exercises and history, flashcards, vocabulary)
