# Planning - Complete Specification

## Overview

A **plan** is the set of work blocks the user commits to for a period, usually a week: a **focus** (the answer to «Что должно случиться, чтобы период считался успешным?») and an ordered **queue of blocks**. Blocks have no time: they are done one after another, in order. The plan runs from its creation until `ends_at`, not tied to a weekly cycle.

Why a separate subdomain: today the plan exists only as calendar events (`activity_id` in the description) and as free text inside the summary point of 70 «Еженедельное планирование». Nothing can show «what is the next block» or let the user mark it, which the e-ink and desk tablet screens need (backlog item «New glanceable dashboard for e-ink displays and a desk tablet»).

**One open plan.** A user has at most one plan with `ends_at` > now: the **open plan**. Plans have no status: a plan is open while `ends_at` > now, and history after. Creating a new plan while one is open ends the open one now (`ends_at` = now): the ritual that plans the next period usually happens before the current one runs out.

**What the screens show**: the open plan; with no open plan, the newest plan marked as **expired**, so the user sees it is time to draw conclusions and plan the next period. Blocks of an expired plan can't be marked.

**Blocks**

- A block is one session of work. Repeating work is repeated blocks: «Греческий», «Подготовка к докладу», «Греческий», «Подготовка к докладу» — four blocks, no counters. A block is one of:
  - **activity block**: work on an activity, optionally narrowed to one of its steps;
  - **spike**: an activity block with an idea (`idea_id`) — thinking is progress too, so it gives a progress point like any activity block, and the block's title and comment are also appended to the idea's body (the spike outcome, §2.5). A spike on an idea about an existing activity is a block of that activity; a spike on a new idea (go / no-go, no activity yet) is a block of 70 «Еженедельное планирование»: deciding whether to take on something new is planning work.
- The go / no-go itself stays at the ritual.
- Each block has a **priority**: `vital` (the week stands on it), `important` (should happen) or `optional` (can be sacrificed, e.g. the gym).
- A block is **done** when it has a progress point (`progress_point_id` is set), and **pending** otherwise; there is no status column. Deleting that point makes the block pending again.
- The **current block** is the first pending block in queue order. On the tablet the user acts on it:
  - **done**: a progress point on the block's activity with value +1 and the block's title as the note;
  - **done with a comment**: the same, the note is the title followed by the comment, and the value can be set to anything else (e.g. +2);
  - **skip**: the block swaps places with the next pending block; nothing is recorded. The last pending block can't be skipped.
- A done block with a repeatable step records it as executed (`executed_step_id`). A one_time step is not closed by a block; it is closed explicitly, as today.
- **Skip is not debt**: blocks still pending when the plan ends stay so as history; nothing is carried into the next plan.

**The planning block.** Activity 70 «Еженедельное планирование» stays as it is. Every plan has a `vital` block of 70 for the ritual that plans the next period; marking it done with a comment writes the ritual summary as a point of 70, exactly as today. This is a ritual rule the agent follows when it creates a plan, not a server check.

**Diary** stays activity 67 «Дневник и заметки»; the tablet's diary form writes a point of 67 outside the plan. A diary block can still be planned like any other.

Interfaces:
- **MCP**: create a plan with its blocks at the ritual, read, list, edit (focus, end, order of pending blocks), add / edit / remove pending blocks, mark a block done, delete a plan.
- **Web**: `GET /web/plan/eink` (focus, current block, next blocks, vital and important blocks left) and the tablet page `GET /web/plan` (current block with done / done with a comment / skip, the rest of the queue, achievements of planned activities, diary and idea forms).

## Architecture Diagrams

### Entity Relation Diagram

```mermaid
erDiagram
    PLANS ||--o{ PLAN_BLOCKS : "queue"
    ACTIVITIES ||--o{ PLAN_BLOCKS : "works on (70 for a spike of a new idea)"
    STEPS |o--o{ PLAN_BLOCKS : "narrowed to step (optional)"
    IDEAS |o--o{ PLAN_BLOCKS : "spike on idea (optional)"
    ACTIVITY_PROGRESS |o--o| PLAN_BLOCKS : "done as (progress_point_id)"
    ACTIVITIES ||--o{ ACTIVITY_PROGRESS : "points"

    PLANS {
        bigint id PK
        bigint user_id
        text focus "what must happen for the period to count as a success"
        timestamp ends_at "open while ends_at > now"
        timestamp created_at "start of the period"
        timestamp updated_at
    }

    PLAN_BLOCKS {
        bigint id PK
        bigint user_id
        bigint plan_id FK
        int position "queue order"
        bigint activity_id FK "70 for a spike of a new idea"
        bigint step_id FK "optional, a step of activity_id"
        bigint idea_id FK "spike: an idea in status spike"
        text title "user's words, the note of the point"
        varchar priority "vital | important | optional"
        bigint progress_point_id FK "set = done, NULL = pending"
        timestamp created_at
        timestamp updated_at
    }
```

#### Entities and Tables

| Entity | Table | Role here |
|---|---|---|
| Plan | `plans` (new) | Focus and end of the period; at most one open per user |
| Plan block | `plan_blocks` (new) | One session of work on an activity in the queue, optionally on a step or a spike on an idea |
| Progress point | `activity_progress` (existing, unchanged) | Created when a block is marked done; linked from the block. The ritual summary stays a point of 70 |
| Activity | `activities` (existing) | What a block works on; 70 «Еженедельное планирование» is the planning block of every plan and the activity of spikes on new ideas |
| Step | `steps` (existing) | Optional narrowing; a repeatable one is recorded as executed by the point |
| Idea | `ideas` (existing) | Spike target; the block's title and comment are appended to its body |

### C4 Context Diagram

```mermaid
graph TB
    User((User))
    Agent[AI agent via MCP]
    Eink[E-ink display]
    Tablet[Desk tablet]

    subgraph App[personal app]
        MCP["planning MCP tools"]
        Web["planning web pages: e-ink, tablet"]
        Repo[Repository]
    end

    DB[(PostgreSQL: plans, plan_blocks)]
    Progress[(activities / steps / activity_progress)]
    Ideas[(ideas)]
    Ach[(achievements)]

    User -->|ritual: focus, blocks| Agent
    Agent --> MCP
    Eink -->|screenshot| Web
    User -->|done / comment / skip, diary, idea| Tablet
    Tablet --> Web
    MCP --> Repo
    Web --> Repo
    Repo --> DB
    Repo -->|block targets, points on done| Progress
    Repo -->|spike targets, append outcome, new idea| Ideas
    Repo -->|achievements of planned activities| Ach
```

## Database Schema

### SQL DDL

```sql
-- gateways/db/migrations/z_planning.sql (references activities, steps, ideas, activity_progress)
CREATE TABLE IF NOT EXISTS plans (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    focus TEXT NOT NULL CHECK (focus <> ''),
    ends_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT check_plan_period CHECK (ends_at >= created_at)
);

CREATE TABLE IF NOT EXISTS plan_blocks (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    plan_id BIGINT NOT NULL,
    position INT NOT NULL,
    activity_id BIGINT NOT NULL,
    step_id BIGINT,
    idea_id BIGINT,
    title TEXT NOT NULL CHECK (title <> ''),
    priority VARCHAR(20) NOT NULL CHECK (priority IN ('vital', 'important', 'optional')),
    progress_point_id BIGINT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT fk_plan_block_plan FOREIGN KEY (plan_id) REFERENCES plans(id) ON DELETE CASCADE,
    CONSTRAINT fk_plan_block_activity FOREIGN KEY (activity_id) REFERENCES activities(id) ON DELETE CASCADE,
    CONSTRAINT fk_plan_block_step FOREIGN KEY (step_id) REFERENCES steps(id) ON DELETE SET NULL,
    CONSTRAINT fk_plan_block_idea FOREIGN KEY (idea_id) REFERENCES ideas(id),
    CONSTRAINT fk_plan_block_point FOREIGN KEY (progress_point_id) REFERENCES activity_progress(id) ON DELETE SET NULL
);
```

Rules checked in the action layer (no DB constraint):
- At most one open plan per user: creating a plan sets the open plan's `ends_at` to now, in the same transaction; editing `ends_at` keeps it in the future.
- A block's activity is the user's and `active`; `step_id`, when set, is an active step of that activity; `idea_id`, when set, is the user's idea in status `spike`.
- The plan the screens show: the open one, else the newest by `ends_at` (shown as expired).
- Only pending blocks of the open plan can be marked done, skipped, edited, reordered or removed; done blocks and ended plans are frozen.
- Skip swaps `position` with the next pending block of the same plan; with no pending block after it, skip fails.
- Marking a block done is three existing writes in a row, no new repository method: the point through the same validation and write path as `create_progress_point` (value, note = title [+ comment], `executed_step_id` for a repeatable step); for a spike, the append to the idea's body through the same path as `update_idea`; then `UpdatePlanBlock` sets `progress_point_id`.

## Go Code Structure

### Domain Models

```go
// domain/plan.go

type PlanBlockPriority string

const (
    PlanBlockPriorityVital     PlanBlockPriority = "vital"
    PlanBlockPriorityImportant PlanBlockPriority = "important"
    PlanBlockPriorityOptional  PlanBlockPriority = "optional"
)

type Plan struct {
    ID        int64       `json:"id" db:"id"`
    UserID    int64       `json:"-" db:"user_id"`
    Focus     string      `json:"focus" db:"focus" jsonschema:"What must happen for the period to count as a success, in the user's words"`
    EndsAt    time.Time   `json:"ends_at" db:"ends_at" jsonschema:"End of the period; the plan is open while ends_at is in the future"`
    CreatedAt time.Time   `json:"created_at" db:"created_at" jsonschema:"Start of the period"`
    UpdatedAt time.Time   `json:"updated_at" db:"updated_at"`
    Blocks    []PlanBlock `json:"blocks" db:"-"`
}

type PlanBlock struct {
    ID              int64           `json:"id" db:"id"`
    UserID          int64           `json:"-" db:"user_id"`
    PlanID          int64           `json:"plan_id" db:"plan_id"`
    Position        int             `json:"position" db:"position"`
    ActivityID      int64           `json:"activity_id" db:"activity_id" jsonschema:"Activity worked on; 70 «Еженедельное планирование» for a spike on a new idea"`
    StepID          *int64          `json:"step_id,omitempty" db:"step_id"`
    IdeaID          *int64          `json:"idea_id,omitempty" db:"idea_id" jsonschema:"Set for a spike: the idea in status spike this block thinks about"`
    Title           string          `json:"title" db:"title" jsonschema:"What the block is, in the user's words; becomes the note of the point"`
    Priority        PlanBlockPriority `json:"priority" db:"priority" jsonschema:"vital: the week stands on it; important: should happen; optional: can be sacrificed"`
    ProgressPointID *int64          `json:"progress_point_id,omitempty" db:"progress_point_id"` // nil = pending
    CreatedAt       time.Time       `json:"created_at" db:"created_at"`
    UpdatedAt       time.Time       `json:"updated_at" db:"updated_at"`
    // Read-only, filled by ListPlanBlocks
    ActivityName string     `json:"activity_name" db:"activity_name"`
    StepName     *string    `json:"step_name,omitempty" db:"step_name"`
    DoneAt       *time.Time `json:"done_at,omitempty" db:"done_at"` // created_at of the point
}

// PlanFilter defines query parameters for listing plans
type PlanFilter struct {
    UserID   int64
    OpenAt   *time.Time // ends_at > OpenAt (the open plan)
    EndsFrom *time.Time // ends_at >= EndsFrom
    EndsTo   *time.Time // ends_at < EndsTo
    Limit    int        // 0 = all; ordered by ends_at DESC
}
```

### Repository Interface

```go
// Plans
CreatePlan(ctx context.Context, plan *domain.Plan, now time.Time) (int64, error) // ends the open plan (ends_at = now), inserts the plan and its Blocks, one transaction
GetPlan(ctx context.Context, planID int64, userID int64) (*domain.Plan, error) // without Blocks
ListPlans(ctx context.Context, filter domain.PlanFilter) ([]domain.Plan, error) // without Blocks
UpdatePlan(ctx context.Context, plan *domain.Plan) error // focus, ends_at, updated_at
DeletePlan(ctx context.Context, planID int64, userID int64) error // blocks cascade, their points stay

// Plan blocks
CreatePlanBlock(ctx context.Context, block *domain.PlanBlock) (int64, error)
ListPlanBlocks(ctx context.Context, planIDs []int64, userID int64) ([]domain.PlanBlock, error) // fills ActivityName, StepName, DoneAt; ordered by plan_id, position
UpdatePlanBlock(ctx context.Context, block *domain.PlanBlock) error // position, title, step_id, idea_id, priority, progress_point_id, updated_at
SwapPlanBlocks(ctx context.Context, blockID, otherBlockID int64, userID int64) error // swaps position, sets updated_at, one transaction
DeletePlanBlock(ctx context.Context, blockID int64, userID int64) error
```

## MCP Tools

Blocks in every output carry `activity_name` and `step_name` next to their ids, and `done_at` when done.

### create_plan
Creates a plan at the ritual: `focus`, `ends_at` (in the future) and a non-empty list of `blocks` (`activity_id`, `title`, `priority`, optional `step_id`, `idea_id`), queued in the given order. Every block is validated before anything is written. An open plan is ended now in the same transaction. Returns the plan with its blocks.

### get_plan
Returns one plan with all its blocks in queue order, `expired` (`ends_at` ≤ now) and `current_block_id` (the first pending block, none for an expired plan). Without `plan_id`: the open plan, else the newest one flagged expired; no plans at all → an error saying so.

### list_plans
Lists the user's plans without blocks, newest `ends_at` first, with done / total block counts per priority. Optional `ends_from` / `ends_to` for a review of past periods.

### edit_plan
Partial update of the open plan: `focus`, `ends_at` (stays in the future), `block_order` (ids of all its pending blocks in the new order; done blocks keep their places). Fails on an ended plan or a call with no fields.

### add_plan_blocks
Appends blocks (same fields as in `create_plan`) to the end of the open plan's queue. Fails on an ended plan.

### edit_plan_block
Partial update of a pending block of the open plan: `title`, `priority`, `step_id`, `idea_id` (each nullable field can be cleared). The activity can't change: remove the block and add a new one. Fails on a done block or an ended plan.

### delete_plan_block
Hard-deletes a pending block of the open plan. Fails on a done block (delete its progress point first) or an ended plan.

### mark_plan_block_done
Marks a pending block of the open plan done: optional `value` (default +1) and `comment`; the note is the title, followed by the comment when given. For a spike, appends the same text to the idea. Same validation and write path as the tablet's done buttons. Returns the block and the created progress point. Fails on a done block or an ended plan; any block can be marked, not only the current one.

### delete_plan
Hard-deletes a plan and its blocks; their progress points stay. Deleting the open plan does not reopen the previous one.

## HTTP Handlers

Both pages show the plan `get_plan` returns by default: the open plan, else the newest one as expired. Dates are shown in `Asia/Nicosia`.

### GET /web/plan/eink
**Auth**: none, same as `GET /web/achievements/eink` (user 1), until the backlog item «Personal links for screen pages instead of the default user» replaces it.

Fixed-viewport, black-and-white, monospace screenshot page for the e-ink display, with its own inline CSS like `/web/achievements/eink`. From top to bottom:
- the focus, large, and the end date («до вс 06.12»);
- the current block, largest on the page: title, activity name (· step name), priority;
- the next 3 pending blocks, one line each: title and priority;
- footer: vital and important blocks left (`vital: осталось 2 из 4`).

Expired plan: «План истёк вс 29.11 — подведи итоги и запланируй», the focus and the vital and important blocks left undone. All blocks done: «Все блоки сделаны» instead of the current block. No plans at all: «Плана нет».

### GET /web/plan
Tablet page, behind `WebMiddleware`, nav item «Plan». Built for half of a tablet screen next to Google Calendar. From top to bottom:
1. The focus and the end date. An expired plan gets a banner «План истёк — подведи итоги и запланируй», and its blocks have no buttons.
2. The current block card: title, activity name (· step name), priority; for a spike, the idea's first line. Actions:
   - «Выполнено»: one-tap form posting to `POST /web/plan/blocks/{id}/done` with no fields (+1, note = title);
   - «С комментарием»: a `<details>` with a comment textarea and a value select (-2..2, +1 selected), posting to the same route;
   - «Пропустить»: posts to `POST /web/plan/blocks/{id}/skip`; hidden on the last pending block.
3. The queue: the other pending blocks in order, title, activity name and priority each; then the done blocks with their done date.
4. Achievements: tiles of active achievements on the plan's activities (`BuildAchievementTiles` with the plan's activity ids); no section when there are none.
5. Two quick forms, one textarea each, posting to existing routes with a hidden `return_to=/web/plan`:
   - «Дневник»: `note` and a hidden `value=1` to `POST /web/progress/browse/{diary_activity_id}/points` (profile setting `diary_activity_id`; the form is hidden at 0);
   - «Идея»: `body` to `POST /web/ideas`.

### POST /web/plan/blocks/{id}/done
Marks the block done from the form's optional `comment` and `value` (default +1) through the same validation and writes as `mark_plan_block_done`, then `303` to `GET /web/plan`. A done block, an ended plan or an invalid value → re-render with an inline error, nothing written. 404 for a missing or another user's block.

### POST /web/plan/blocks/{id}/skip
Swaps the block with the next pending block (`SwapPlanBlocks`), then `303` to `GET /web/plan`. A done block, an ended plan or no pending block after it → re-render with an inline error. 404 for a missing or another user's block.

### Changes in other subdomains
- `AchievementFilter` (`achievements-spec.md`): new optional `ActivityIDs []int64`, only achievements on those activities (and on steps of them).
- `BuildAchievementTiles` gets an `activityIDs []int64` parameter passed into the filter; existing callers pass `nil`.
- `webui` nav: new `NavPlan` item «Plan».
- `POST /web/ideas` (`ideas-spec.md`) and `POST /web/progress/browse/{id}/points` (`progress-spec.md`): optional form field `return_to`; on success they redirect there instead of their own page. Only a path starting with `/web/` is accepted, anything else is ignored. Errors re-render their own pages as today.
- Profile (`profile-spec.md`): new setting kind `activity` (id of one of the user's own activities, 0 = none) and setting `diary_activity_id` of that kind, default 0; the user sets it to 67 «Дневник и заметки». At 0 the tablet's diary form is hidden.

## Configuration

- Display timezone for plan dates: `Asia/Nicosia`
- Next pending blocks on the e-ink page: 3

## E2E Tests

`tests/planning_test.go` (MCP) and `tests/planning_web_test.go` (HTTP), table-driven, state asserted through the repository only.

- `TestCreatePlan`:
  - creates the plan with blocks in the given order and returns them with activity and step names
  - an open plan gets `ends_at` = now and the new one is the only open plan
  - a spike block on activity 70 with an idea in `spike` succeeds
  - fails and writes nothing on: empty focus, `ends_at` in the past, no blocks, empty title, unknown priority, another user's or a paused activity, a step of another activity or not active, an idea not in `spike` or of another user; one bad block fails the whole plan and the open plan stays open
- `TestGetPlan`:
  - no `plan_id` → the open plan with `expired` = false and `current_block_id` = the first pending block
  - no open plan → the newest one with `expired` = true and no current block
  - by `plan_id` → that plan; done blocks have `done_at`
  - no plans at all, or another user's plan → error
- `TestListPlans`: newest `ends_at` first, without blocks, with done / total counts per priority; `ends_from` / `ends_to` window; another user's plans not returned
- `TestEditPlan`:
  - changes only the given fields (`focus`, `ends_at`)
  - `block_order` reorders pending blocks, and done blocks keep their places
  - fails and changes nothing on: a call with no fields, `ends_at` in the past, `block_order` missing a pending block or with a done block or a foreign id, an ended plan
- `TestAddPlanBlocks`: appended at the end of the queue in the given order; an invalid block fails and adds nothing; an ended plan fails
- `TestEditPlanBlock`: changes only the given fields, clears `step_id` / `idea_id`, `updated_at` changes; a done block, an ended plan, a step of another activity, or an idea not in `spike` fails and changes nothing
- `TestDeletePlanBlock`: removes a pending block; a done block, an ended plan, or another user's block fails
- `TestMarkPlanBlockDone`:
  - without fields: a point with value +1 and note = title, the block gets `progress_point_id`
  - with `comment` and `value` 2: note = title + comment, value 2
  - a repeatable step → the point has `executed_step_id`, and a one_time step stays open
  - a spike → the same text is appended to the idea's body
  - any pending block can be marked, not only the current one
  - a done block, an ended plan, or a value outside the activity's `progress_type` fails and writes nothing
  - deleting the point (`delete_progress_point`) makes the block pending again
- `TestDeletePlan`: deletes the plan and its blocks, their points stay; deleting the open plan doesn't reopen the previous one; another user's plan fails
- `TestPlanEinkWeb`:
  - no auth needed; shows the focus, the end date, the current block with activity and step, the next 3 pending blocks, and vital and important blocks left
  - an expired plan shows «План истёк» with the undone vital and important blocks
  - all blocks done → «Все блоки сделаны»
  - no plans → «Плана нет»
- `TestPlanWeb`:
  - shows the focus, the current block with «Выполнено», «С комментарием», «Пропустить», the rest of the queue, and done blocks with their date
  - no «Пропустить» on the last pending block
  - an expired plan shows the banner and no block buttons
  - achievement tiles only for the plan's activities
  - the diary form posts to the `diary_activity_id` activity with `return_to=/web/plan`, no diary form when it is 0; the idea form posts to `POST /web/ideas` with `return_to=/web/plan`
  - another user's plan not shown
- `TestPlanBlockDoneWeb`: empty form → point +1 with note = title, `303` to `/web/plan`; comment and value → note and value saved; a done block or an ended plan re-renders with an error and writes nothing; unknown or another user's block → 404
- `TestPlanBlockSkipWeb`: swaps positions with the next pending block, skipping done blocks between them, `303`; the last pending block or an ended plan re-renders with an error and changes nothing; unknown or another user's block → 404
- `TestIdeasWeb_ReturnTo` (in `tests/ideas_web_test.go`): `return_to=/web/plan` → creates the idea and redirects there; `return_to` outside `/web/` (e.g. `https://example.com`, `//example.com`) → redirects to `/web/ideas`
- `TestBrowseCreatePointWeb_ReturnTo` (in `tests/progress_browse_web_test.go`): `return_to=/web/plan` → creates the point and redirects there; `return_to` outside `/web/` → redirects to the activity page
- `TestListAchievements_ActivityIDs` (in `tests/achievements_test.go`): only achievements on the given activities and their steps
- `TestEditProfile_DiaryActivity` (in `tests/profile_test.go`): set and clear `diary_activity_id`; another user's or a non-existent activity fails

## Follow-ups after implementation

- «Ритуалы и процесс»: §3.2 step 8 (focus → `plans.focus`), step 9 (the chosen spike becomes a block: of the related activity, or of 70 for a new idea's go / no-go), step 10 (blocks in queue order, each vital, important or optional, always with the planning block of 70; calendar slots optional), step 11 (the summary point of 70 is written by marking the planning block done); §2.5 (a spike is a plan block, its outcome is appended to the idea and gives a progress point)
- «Механика системы»: new section on plans
- Add `action/planning` to `docs/architecture.md`, route planning in `transport/mcp/instructions.md`

## Changelog

- **29-11-26** — initial version: architecture of the planning subdomain (Overview, Architecture Diagrams, Database Schema, Go Code Structure); a plan is a focus and a queue of untimed blocks with at most one open plan per user (no statuses, a new plan ends the open one); screens show the open plan, else the newest as expired; every block works on an activity, optionally on a step or as a spike on an idea (a spike on a new idea is a block of 70); priority vital, important or optional; marked done (value +1 and note = title, or a custom value with a comment; no planned value) or skipped by swapping with the next pending block; activity 70 stays and every plan has its planning block; a block is done when its `progress_point_id` is set, no status column; blocks have `updated_at`; no indexes; MCP tools: create_plan, get_plan, list_plans, edit_plan, add_plan_blocks, edit_plan_block, delete_plan_block, mark_plan_block_done, delete_plan (MCP Tools, Overview); marking done = creating the point + `UpdatePlanBlock`, no dedicated repository method; web pages `GET /web/plan/eink`, `GET /web/plan` and its done / skip forms, diary and idea forms posting to the existing routes with `return_to`, `AchievementFilter.ActivityIDs`, profile setting `diary_activity_id` (HTTP Handlers, Configuration, Overview); E2E tests in `tests/planning_test.go` and `tests/planning_web_test.go` (E2E Tests)
