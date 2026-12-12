# Planning - Complete Specification

## Overview

A **plan** is the set of work blocks the user commits to for a period, usually a week: a **focus** (the answer to «Что должно случиться, чтобы период считался успешным?») and an ordered **queue of blocks**. Nobody places a block in time by hand: each block has a **type**, and the system lays pending blocks out into their type's weekly window, from now on, on every read (see **Layout**). The plan runs from its creation until `ends_at`, not tied to a weekly cycle.

Why a separate subdomain: before it the plan existed only as calendar events (`activity_id` in the description) and as free text inside the summary point of 70 «Еженедельное планирование». Nothing could show «what is the next block» or let the user mark it, which the e-ink and desk tablet screens need (backlog item «New glanceable dashboard for e-ink displays and a desk tablet»). The plan now goes to the calendar apps the user already uses as an `.ics` feed of the laid-out blocks, tied to a block by its id (see **Calendar feed**).

**One open plan.** A user has at most one plan with `ends_at` > now: the **open plan**. Plans have no status: a plan is open while `ends_at` > now, and history after. Creating a new plan while one is open ends the open one now (`ends_at` = now): the ritual that plans the next period usually happens before the current one runs out.

**What the screens show**: the open plan; with no open plan, the newest plan marked as **expired**, so the user sees it is time to draw conclusions and plan the next period. Blocks of an expired plan can't be marked.

**Blocks**

- A block is one session of work. Repeating work is repeated blocks: «Греческий», «Подготовка к докладу», «Греческий», «Подготовка к докладу» — four blocks, no counters. A block is one of:
  - **activity block**: work on an activity, optionally narrowed to one of its steps;
  - **spike**: an activity block with an idea (`idea_id`) — thinking is progress too, so it gives a progress point like any activity block, and the block's title and comment are also appended to the idea's body (the spike outcome, §2.5). A spike on an idea about an existing activity is a block of that activity; a spike on a new idea (go / no-go, no activity yet) is a block of 70 «Еженедельное планирование»: deciding whether to take on something new is planning work.
- The go / no-go itself stays at the ritual.
- Each block has a **priority**: `vital` (the week stands on it), `important` (should happen) or `optional` (can be sacrificed, e.g. the gym).
- Each block has a **type** (`type_id`, see **Block types**). A block without one (`type_id` NULL: omitted when the block is made, or made before types) is of the built-in **default** type.
- A block can have its own **time bounds**: `not_before` and / or `not_after`, both optional. The block's slot must start no earlier than `not_before` and end no later than `not_after`, inside its type's window: the bounds narrow the window, they never widen it. A block without bounds obeys only its type. E.g. the planning block gets `not_before` = Saturday of the plan's last weekend, so it doesn't take tonight's «ритуал» window right after the plan is made; an important meeting Wednesday 15:00–16:00 is a default block bounded to exactly that hour; «the bank letter» bounded to Tue–Thu goes in its type's first slot of those days. Bounds are set when the block is made or edited, must be in the future (`not_after`), `not_after` after `not_before`, and must let at least one slot of the type fit (checked on the type's window alone, ignoring other blocks), so «15:00 meeting» on the 17:00–21:00 «вечер» type is an error.
- A pending block whose bounds have no slot left that ends after now (`not_after` has passed, or its last slot inside the bounds is over) is **missed**: it stays at the last slot inside its bounds, in the past, like an event in a calendar. It is never the current block and doesn't block anything; it stays in the feed at that place with its «Выполнено» links, so a meeting that happened is marked from its calendar event afterwards. Not marked, it stays pending as history when the plan ends («not done is not debt»), so an optional meeting skipped doesn't hang anywhere.
- A block is **done** when it has a progress point (`progress_point_id` is set), and **pending** otherwise; there is no status column. Deleting that point makes the block pending again.
- The **current block** is the pending block whose slot is now or comes next (missed blocks left out) (the earliest laid-out slot); when no pending block has a slot, the first pending block in queue order. On the tablet the user acts on it:
  - **done**: a progress point on the block's activity with value +1 and the block's title as the note;
  - **done with a comment**: the same, the note is the title followed by the comment, and the value can be set to anything else (e.g. +2).
- **Raise to the top** replaces skip, and works only on **active types**: a pending block of an active type, except the first pending one of its type, can swap places with that first one, so the two also swap their slots: the raised block becomes the first of its type and takes the first slot the type wins (an overlapping block of another type with a higher priority keeps its slot). Blocks of inactive types can't be raised; untyped blocks are raised within the default type. Bounded blocks take no part in raising: they can't be raised, and «the first pending one of its type» is the first one without bounds (their time is changed by editing the bounds).
- **Active types** are the ones whose blocks can be raised now:
  - only pending blocks without bounds count here (the ones that can be raised);
  - a type with pending blocks in the plan whose window is **open now**: today is one of its weekdays, start ≤ now < end, and it hasn't reached its daily limit today. Overlapping windows make several types active at once; e.g. at 08:30 both «quick» 08:00–09:00 and «anytime» 00:00–23:59;
  - when no such type exists (no window open, or the open ones have no pending blocks), the type with pending blocks whose window **opens next** (the earliest next window start, on a day it isn't at its limit; several when they open at the same time); e.g. at 12:00 between «quick» 08:00–09:00 and «personal» 18:00–21:00, «personal» is active;
  - the default type is active while its window is open and it isn't at its limit, but it doesn't count as an open window here: open default blocks don't keep the next window from being active.
- Any pending block can be marked done (from MCP or from its calendar event), not only the current one; on the tablet «Выполнено» is only on the current block.
- A done block with a repeatable step records it as executed (`executed_step_id`). A done block with a one_time step closes it (`finished`, `completed_by_progress_point_id` = the block's point) when no other pending block of the plan has that step; otherwise the step stays open until its last block is done.
- A block's activity is `active` or `paused`: work that flies in during the week (e.g. a letter to the bank for a paused housing activity) is planned without waking the activity up. A finished or dropped activity can't get a block.
- Blocks carry their `created_at` and a computed **unplanned** flag: the block was created more than 6 hours after the plan's `created_at`, i.e. added after the planning session. Computed on read, never stored; at the retro the agent reads it instead of comparing times itself.
- **Not done is not debt**: blocks still pending when the plan ends stay so as history; nothing is carried into the next plan.

**Block types.** The user sets up block types, shared by all plans: a name, a block duration, one weekly window (a set of weekdays and one time of day, e.g. Tue, Fri–Sun 18:00–21:00) and an optional limit of blocks per day. The window says when blocks of the type may go, the limit how many; without a limit the window is filled whole. E.g. «quick» 15 min, Mon–Fri 08:00–09:00, at most 3 a day; «work» 60 min, Mon–Fri 14:00–18:00; «personal» 45 min, every day 18:00–21:00, at most 1 a day. Two different times of day are two types. Window times are `Asia/Nicosia` wall-clock times; a window doesn't cross midnight.

**Default type.** Blocks without a type are laid out as a built-in type «default»: 60 min, every day 00:00–23:59, at most 2 a day. It isn't stored and isn't listed among the user's types; it can't be edited, and no user type can be named «default». Pages, the feed and `get_plan` show it as «default»; the «Сейчас: …» line of the plan page leaves it out.

**Layout.** Each type has its own queue: its pending blocks in plan order (`position`); the user only changes that order. Nothing about time is stored: on every read (`get_plan`, both pages, the feed) the open plan's pending blocks are laid out from the current time:
- A type's slots on a day of its window go back to back from the window start, each one duration long; the last one ends by the window end.
- A bounded block's slots on a day go back to back from the later of the window start and `not_before`, so a meeting at 15:30 gets 15:30 even when the type's slots run from 00:00; they must end by the earlier of the window end and `not_after`.
- Bounded blocks are laid out first, the earliest `not_after` first (blocks with only `not_before` after them, by `not_before`), each in the earliest free slot inside its bounds; then the blocks without bounds, by the rules below, around them. So a meeting keeps its hour whatever its priority, and a block bounded to a day isn't pushed out of it by unbounded work. Two bounded blocks that can't both fit (two meetings at the same hour): the later one still takes its earliest slot inside its bounds, overlapping the other, like a double booking in a calendar; unbounded blocks never overlap.
- Pending blocks of a type take free slots in queue order. A slot is free when it hasn't ended yet (a slot already under way counts) and doesn't overlap a slot given to another block; a slot that has ended is never used, so an undone block slides to the next slot, and past the window end to the next day of the window.
- A day on which a type has reached its limit, done blocks of the type done that day included, is closed for the type.
- Overlapping windows of two types: the block with the higher `priority` (vital, important, optional) gets the slot, on a tie the one earlier in the plan; the other type's block moves to its next free slot.
- The layout doesn't stop at the plan's `ends_at`: every pending block of an open plan gets its nearest possible slot, as if the period went on. A block whose slot ends after `ends_at` is **past the plan's end**: the pages show it after a «Конец плана» line, the feed leaves it out. An expired plan lays out nothing.
- A done typed block is shown at the slot it was done in: from its point's time (`done_at`) for the type's duration. Done blocks don't take slots from pending ones.

E.g. «call the dentist» (quick, 08:00–09:00) is current in the morning; not done by 09:00, it moves to tomorrow morning, and the current block becomes «perf review» (work, from 14:00). If «call the dentist» were bounded `not_after` today 09:00, it would instead stay missed at 08:00–08:15 today, in the past, and «perf review» would be current.

**Calendar feed.** An iCalendar feed with one event per block that has a slot (a missed block keeps its past slot and its links): the open plan's laid-out pending blocks up to its end (blocks past the plan's end are left out, so they don't mark time busy) and the done typed blocks of plans that ended in the last 14 days. Pending events carry two links: «Выполнено» marks the block done right away (+1, note = title) and «Выполнено с заметкой» opens a page with the comment and value form. Both end on the plan page with a banner naming the block just marked. The feed is subscribed by URL in Google Calendar and macOS Calendar and opened with the screen key (`auth-spec.md`). Google refreshes a subscribed feed every few hours, so a done or a raise shows there with a delay.

**Busy slots in the work calendar.** A Google Apps Script in the work account (outside the repo; GAS-ICS-Sync to try first) fetches the feed on a timer and copies each event into the primary calendar as a private «Busy» event tagged with its `UID`, updated and deleted on later runs, since a calendar subscribed by URL doesn't count for free/busy. This document only fixes the feed format it relies on: a stable `UID` per block, `DTSTART` / `DTEND` in UTC.

Rejected (spike 06-12-26): Google Tasks (the API drops the time of day, not in macOS Calendar, no free/busy); the Calendar API with OAuth or a service account (needs a Google Cloud project, token refresh); a CalDAV server (Google Calendar on the web can't connect it); VTODO in the feed (Google and macOS Calendar ignore tasks in a subscribed feed).

**The planning block.** Activity 70 «Еженедельное планирование» stays as it is. Every plan has a `vital` block of 70 for the ritual that plans the next period, with `not_before` set to the start of the last day(s) the ritual can happen on, so it isn't laid out in the first ritual window right after the plan is made; marking it done with a comment writes the ritual summary as a point of 70, exactly as today. This is a ritual rule the agent follows when it creates a plan, not a server check.

**Diary** stays activity 67 «Дневник и заметки»; the tablet's diary form writes a point of 67 outside the plan. A diary block can still be planned like any other.

Interfaces:
- **MCP**: create a plan with its blocks at the ritual, read (with the computed slots), list, edit (focus, end, order of pending blocks), add / edit / remove pending blocks, mark a block done, delete a plan; list, create, edit and delete block types.
- **Web**: `GET /web/plan/eink` (focus, current block, next blocks with their time, vital and important blocks left); the tablet page `GET /web/plan` (done banner, current block with done / done with a comment, the pending blocks by time with «↑» on active types, achievements of planned activities, diary and idea forms); the done link and the «done with a note» page opened from a calendar event; the block types page `GET /web/plan/types`, linked from the profile page.
- **Calendar**: the `.ics` feed `GET /web/plan/feed.ics`.

## Architecture Diagrams

### Entity Relation Diagram

```mermaid
erDiagram
    PLANS ||--o{ PLAN_BLOCKS : "queue"
    PLAN_BLOCK_TYPES |o--o{ PLAN_BLOCKS : "laid out in the type's window"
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

    PLAN_BLOCK_TYPES {
        bigint id PK
        bigint user_id
        text name "unique per user"
        jsonb schedule "duration_minutes, weekdays, window_start, window_end, max_per_day"
        timestamp created_at
        timestamp updated_at
    }

    PLAN_BLOCKS {
        bigint id PK
        bigint user_id
        bigint plan_id FK
        bigint type_id FK "NULL = the built-in default type"
        int position "queue order; within a type, the type's queue"
        bigint activity_id FK "70 for a spike of a new idea"
        bigint step_id FK "optional, a step of activity_id"
        bigint idea_id FK "spike: an idea in status spike"
        text title "user's words, the note of the point"
        varchar priority "vital | important | optional"
        timestamp not_before "optional bound: slot starts no earlier"
        timestamp not_after "optional bound: slot ends no later"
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
| Block type | `plan_block_types` (new) | Duration, weekly window and daily limit the blocks of the type are laid out by; shared by all plans |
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
    Cal["Calendar apps: Google Calendar, macOS Calendar"]
    GAS[Apps Script in the work account]
    WorkCal[Work Google Calendar]

    subgraph App[personal app]
        MCP["planning MCP tools"]
        Web["planning web pages: e-ink, tablet, done link and page, block types"]
        Feed["GET /web/plan/feed.ics"]
        Layout["layout: slots from types, computed on read"]
        Repo[Repository]
    end

    DB[(PostgreSQL: plans, plan_blocks, plan_block_types)]
    Progress[(activities / steps / activity_progress)]
    Ideas[(ideas)]
    Ach[(achievements)]

    User -->|ritual: focus, blocks; block types| Agent
    Agent --> MCP
    Eink -->|screenshot, ?key=| Web
    User -->|done / comment / raise, diary, idea, block types| Tablet
    Tablet --> Web
    Cal -->|subscribed URL with ?key=| Feed
    User -->|«Выполнено» / «Выполнено с заметкой» in an event, web session| Web
    GAS -->|fetch on a timer| Feed
    GAS -->|private Busy events by UID| WorkCal
    MCP --> Layout
    Web --> Layout
    Feed --> Layout
    Layout --> Repo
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

CREATE TABLE IF NOT EXISTS plan_block_types (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    name TEXT NOT NULL CHECK (name <> ''),
    schedule JSONB NOT NULL CHECK (jsonb_typeof(schedule) = 'object'),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uq_plan_block_type_name UNIQUE (user_id, name)
);

ALTER TABLE plan_blocks ADD COLUMN IF NOT EXISTS type_id BIGINT REFERENCES plan_block_types(id) ON DELETE SET NULL;
ALTER TABLE plan_blocks ADD COLUMN IF NOT EXISTS not_before TIMESTAMP;
ALTER TABLE plan_blocks ADD COLUMN IF NOT EXISTS not_after TIMESTAMP;
```

`schedule` is `domain.PlanBlockSchedule` as JSON, e.g. `{"duration_minutes": 45, "weekdays": [2, 5, 6, 7], "window_start": "18:00", "window_end": "21:00", "max_per_day": 1}`. It is only read whole by the layout, never filtered on, so its fields are checked in the action layer only. Existing blocks keep `type_id` NULL; there is no backfill.

Rules checked in the action layer (no DB constraint):
- At most one open plan per user: creating a plan sets the open plan's `ends_at` to now, in the same transaction; editing `ends_at` keeps it in the future.
- A block's activity is the user's and `active` or `paused`; `step_id`, when set, is an active step of that activity; `idea_id`, when set, is the user's idea in status `spike`; `type_id`, when set, is the user's block type; omitted → the default type.
- A block's bounds, when set (on create, add and edit, and again for the bounded blocks when the block's type is changed): `not_after` in the future and after `not_before`; at least one slot of the block's type (default for untyped) fits inside them on the type's window alone. Editing a block type doesn't re-check the bounds of its blocks: a block that no longer fits gets the first slot of the type after its bounds, as if it had none.
- A block type: non-empty name unique per user; duration 5–480 minutes; at least one weekday; window start before window end, and at least one block long; limit empty or ≥ 1.
- A block type can't be deleted while pending blocks of the open plan have it (the error says how many); the FK `SET NULL` is the backstop for ended plans.
- The plan the screens show: the open one, else the newest by `ends_at` (shown as expired).
- Only pending blocks of the open plan can be marked done, raised, edited, reordered or removed; done blocks and ended plans are frozen.
- Raise swaps `position` with the first pending block without bounds of the same type (`SwapPlanBlocks`); it fails on a bounded block, on a block that isn't of an active type (the default type is active unless it has reached its limit today) and on the first pending block of its type.
- Opening the «Выполнено» link of an already done block writes nothing, so opening it twice doesn't add a second point.
- Marking a block done is existing writes in a row, no new repository method: the point through the same validation and write path as `create_progress_point` (value, note = title [+ comment], `executed_step_id` for a repeatable step); for a spike, the append to the idea's body through the same path as `update_idea`; then `UpdatePlanBlock` sets `progress_point_id`; for a one_time step with no other pending block of the plan, `UpdateStep` closes it with `completed_by_progress_point_id` = the point, the same write as closing a step from the point form on the browse page.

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
    TypeID          *int64          `json:"type_id,omitempty" db:"type_id" jsonschema:"Block type; omitted = the default type (60 min, any time, 2 a day)"`
    Position        int             `json:"position" db:"position"`
    ActivityID      int64           `json:"activity_id" db:"activity_id" jsonschema:"Activity worked on; 70 «Еженедельное планирование» for a spike on a new idea"`
    StepID          *int64          `json:"step_id,omitempty" db:"step_id"`
    IdeaID          *int64          `json:"idea_id,omitempty" db:"idea_id" jsonschema:"Set for a spike: the idea in status spike this block thinks about"`
    Title           string          `json:"title" db:"title" jsonschema:"What the block is, in the user's words; becomes the note of the point"`
    Priority        PlanBlockPriority `json:"priority" db:"priority" jsonschema:"vital: the week stands on it; important: should happen; optional: can be sacrificed"`
    NotBefore       *time.Time      `json:"not_before,omitempty" db:"not_before" jsonschema:"Optional bound: the slot starts no earlier, inside the type's window"`
    NotAfter        *time.Time      `json:"not_after,omitempty" db:"not_after" jsonschema:"Optional bound: the slot ends no later, inside the type's window"`
    ProgressPointID *int64          `json:"progress_point_id,omitempty" db:"progress_point_id"` // nil = pending
    CreatedAt       time.Time       `json:"created_at" db:"created_at"`
    // Computed on read from the plan's CreatedAt, never stored
    Unplanned       bool            `json:"unplanned,omitempty" db:"-"` // created > 6h after the plan
    UpdatedAt       time.Time       `json:"updated_at" db:"updated_at"`
    // Read-only, filled by ListPlanBlocks
    ActivityName string     `json:"activity_name" db:"activity_name"`
    StepName     *string    `json:"step_name,omitempty" db:"step_name"`
    TypeName     *string    `json:"type_name,omitempty" db:"type_name"`
    DoneAt       *time.Time `json:"done_at,omitempty" db:"done_at"` // created_at of the point
    // Computed by LayOut, never stored; nil = no time (an expired plan)
    StartsAt    *time.Time `json:"starts_at,omitempty" db:"-"`
    EndsAt      *time.Time `json:"ends_at,omitempty" db:"-"`
    Missed      bool       `json:"missed,omitempty" db:"-"` // pending, at its last slot inside the bounds, in the past
}

// PlanBlockType says how blocks of the type are laid out in time
type PlanBlockType struct {
    ID        int64             `json:"id" db:"id"`
    UserID    int64             `json:"-" db:"user_id"`
    Name      string            `json:"name" db:"name" jsonschema:"Short name, e.g. quick, work, personal"`
    Schedule  PlanBlockSchedule `json:"schedule" db:"schedule"` // JSONB
    CreatedAt time.Time         `json:"created_at" db:"created_at"`
    UpdatedAt time.Time         `json:"updated_at" db:"updated_at"`
}

// PlanBlockSchedule is when and how long blocks of a type go; stored as JSONB
type PlanBlockSchedule struct {
    DurationMinutes int    `json:"duration_minutes" jsonschema:"Length of one block, 5-480 minutes"`
    Weekdays        []int  `json:"weekdays" jsonschema:"Days of the window, ISO: 1 = Monday .. 7 = Sunday"`
    WindowStart     string `json:"window_start" jsonschema:"Window start, HH:MM, Asia/Nicosia"`
    WindowEnd       string `json:"window_end" jsonschema:"Window end, HH:MM, Asia/Nicosia, after the start"`
    MaxPerDay       *int   `json:"max_per_day,omitempty" jsonschema:"At most this many blocks a day; empty = fill the window"`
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

```go
// action/planning/layout.go

// LayOut fills StartsAt / EndsAt of the plan's blocks at now by the rules in
// Overview › Layout: pending typed blocks of an open plan from the types'
// windows (bounded blocks first, inside their bounds; Missed at their last
// slot when none is left after now), done typed blocks from DoneAt. Pure: no DB, no clock.
func LayOut(plan *domain.Plan, types []domain.PlanBlockType, now time.Time, loc *time.Location)

// FitsBounds reports whether at least one slot of the type fits inside the
// bounds on the type's window alone; the validation of a block's bounds.
func FitsBounds(blockType domain.PlanBlockType, notBefore, notAfter *time.Time, now time.Time, loc *time.Location) bool

// CurrentBlock is the pending block, missed ones left out, with the earliest
// StartsAt, else the first pending block in queue order; nil when none is pending or the plan expired.
func CurrentBlock(plan *domain.Plan, now time.Time) *domain.PlanBlock

// ActiveTypes are the active types at now by the rule in Overview: the types
// with pending blocks whose window is open, else the one whose window opens
// next (the plan's done blocks count toward daily limits), by window start;
// the default type (ID 0) is among them while open and not at its limit.
// Next reports that the user types are the next window, not an open one.
func ActiveTypes(plan *domain.Plan, types []domain.PlanBlockType, now time.Time, loc *time.Location) (active []domain.PlanBlockType, next bool)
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
ListPlanBlocks(ctx context.Context, planIDs []int64, userID int64) ([]domain.PlanBlock, error) // fills ActivityName, StepName, TypeName, DoneAt; ordered by plan_id, position
UpdatePlanBlock(ctx context.Context, block *domain.PlanBlock) error // position, title, step_id, idea_id, type_id, priority, not_before, not_after, progress_point_id, updated_at
SwapPlanBlocks(ctx context.Context, blockID, otherBlockID int64, userID int64) error // swaps position, sets updated_at, one transaction
DeletePlanBlock(ctx context.Context, blockID int64, userID int64) error

// Plan block types
CreatePlanBlockType(ctx context.Context, blockType *domain.PlanBlockType) (int64, error)
ListPlanBlockTypes(ctx context.Context, userID int64) ([]domain.PlanBlockType, error) // ordered by name; earliest window first is sorted in the action layer
UpdatePlanBlockType(ctx context.Context, blockType *domain.PlanBlockType) error // every field but user_id, updated_at
DeletePlanBlockType(ctx context.Context, typeID int64, userID int64) error // blocks keep, type_id set NULL
```

`CreatePlanBlock` and `CreatePlan` also write `type_id`, `not_before` and `not_after`; `ListPlanBlocks` reads them. The pending blocks of a type are counted from `ListPlanBlocks` of the open plan; no extra method.

## MCP Tools

Blocks in every output carry `activity_name`, `step_name` and `type_name` next to their ids, `done_at` when done, `created_at` (when the block was added to the plan), `unplanned` when it was added more than 6 hours after the plan was created, `not_before` / `not_after` when bounded, and `starts_at` / `ends_at` when they have a slot; a pending block of an open plan always has one, possibly after the plan's `ends_at`, or in the past when it is `missed`.

### create_plan
Creates a plan at the ritual: `focus`, `ends_at` (in the future) and a non-empty list of `blocks` (`activity_id`, `title`, `priority`, optional `type_id` (omitted → default), `step_id`, `idea_id`, `not_before`, `not_after` (ISO8601)), queued in the given order. Every block is validated before anything is written. An open plan is ended now in the same transaction. Returns the plan with its blocks laid out.

### get_plan
Returns one plan with all its blocks in queue order, laid out at now, `expired` (`ends_at` ≤ now) and `current_block_id` (none for an expired plan). Without `plan_id`: the open plan, else the newest one flagged expired; no plans at all → an error saying so.

### list_plans
Lists the user's plans without blocks, newest `ends_at` first, with done / total block counts per priority. Optional `ends_from` / `ends_to` for a review of past periods.

### edit_plan
Partial update of the open plan: `focus`, `ends_at` (stays in the future), `block_order` (ids of all its pending blocks in the new order; done blocks keep their places). Fails on an ended plan or a call with no fields.

### add_plan_blocks
Appends blocks (same fields as in `create_plan`) to the end of the open plan's queue. Fails on an ended plan.

### edit_plan_block
Partial update of a pending block of the open plan: `title`, `priority`, `type_id`, `step_id`, `idea_id`, `not_before`, `not_after` (`step_id` and `idea_id` are cleared by 0, the bounds by an empty string, `type_id` only changed). The bounds are re-checked against the resulting type; this is how a missed block is moved to a new time. The activity can't change: remove the block and add a new one. Fails on a done block or an ended plan.

### delete_plan_block
Hard-deletes a pending block of the open plan. Fails on a done block (delete its progress point first) or an ended plan.

### mark_plan_block_done
Marks a pending block of the open plan done: optional `value` (default +1) and `comment`; the note is the title, followed by the comment when given. For a spike, appends the same text to the idea. Same validation and write path as the tablet's done buttons and the calendar links. Returns the block and the created progress point. Fails on a done block or an ended plan; any block can be marked, not only the current one.

### delete_plan
Hard-deletes a plan and its blocks; their progress points stay. Deleting the open plan does not reopen the previous one.

### list_plan_block_types
Lists the user's block types, earliest window first, with the number of pending blocks of the open plan each one has.

### create_plan_block_type
Creates a block type: `name` and `schedule` (`duration_minutes`, `weekdays`, `window_start`, `window_end`, optional `max_per_day`). Same validation as the block types page.

### edit_plan_block_type
Partial update of a block type: `name` and / or `schedule`, which is replaced whole (so `max_per_day` is cleared by leaving it out). The new values apply to the layout right away. Fails on a call with no fields.

### delete_plan_block_type
Deletes a block type. Fails while pending blocks of the open plan have it; blocks of ended plans become default.

## HTTP Handlers

The plan pages and the feed show the plan `get_plan` returns by default: the open plan, else the newest one as expired, laid out at the time of the request. Dates are shown in `Asia/Nicosia`; a slot reads «пн 07.12, 18:00–18:45». Bounds follow the slot in brackets, short: a bound on the slot's day is just its time, a bound at 00:00 just its date, e.g. «пн 14.12, 15:00–15:30 (15:00–16:00)», «сб 19.12, 19:00–20:00 (с 19.12)», «пн 14.12, 08:00–08:15 (до чт 17.12, 12:00)»; bounds equal to the slot are not shown. A missed block shows only its past slot and «прошёл», without bounds: «сб 12.12, 22:36–23:06, прошёл».

### GET /web/plan/eink
**Auth**: screen key (`?key=`, `ScreenMiddleware` in `auth-spec.md`), `401` without it.

Fixed-viewport, black-and-white, monospace screenshot page for the e-ink display, with its own inline CSS like `/web/achievements/eink`. From top to bottom:
- the focus, large, and the end date («до вс 06.12»);
- the current block, largest on the page: title, activity name (· step name), priority, its type and slot («Тип: work · пн 07.12, 17:00–18:00»);
- the next 3 pending blocks by slot, one line each: slot, title and priority, and a «Конец плана {day}, {time}» line before the first one past the plan's end;
- footer: vital and important blocks left (`vital: осталось 2 из 4`).

Expired plan: «План истёк вс 29.11 — подведи итоги и запланируй», the focus and the vital and important blocks left undone. All blocks done: «Все блоки сделаны» instead of the current block. No plans at all: «Плана нет».

### GET /web/plan
Tablet page, behind `WebMiddleware`, nav item «Plan». Built for half of a tablet screen next to Google Calendar. Query params: `done` (block id), `earlier` (`1`). From top to bottom:
1. Done banner, only with `done` set to one of the user's done blocks (an unknown, pending or another user's id is ignored): «✓ Выполнено: {title}», the point's value and note; with `earlier=1`, «уже было выполнено {done_at}» instead.
2. The focus and the end date, and a link to the block types page. An expired plan gets a banner «План истёк — подведи итоги и запланируй», and its blocks have no buttons.
3. The current block card: title, activity name (· step name), priority, type and slot; for a spike, the idea's first line. Actions:
   - «Выполнено»: one-tap form posting to `POST /web/plan/blocks/{id}/done` with no fields (+1, note = title);
   - «С комментарием»: a `<details>` with a comment textarea and a value select (-2..2, +1 selected), posting to the same route.
4. The other pending blocks by slot: slot, title, activity name, type and priority each. Above them «Сейчас: {type} {start}–{end}, …» names the active types with an open window, or «Дальше: {type} {day} {start}–{end}» the one whose window opens next, whose type cells are highlighted (`<mark>`); their pending blocks without bounds, except the first one of each type, get a small «↑» (posting to `POST /web/plan/blocks/{id}/raise`) that makes the block the first of its type. No active type → no line and no arrows; the default type is never named in the line. Before the first block past the plan's end, a row «Конец плана {day}, {time}» (e.g. «Конец плана сб 12.12, 19:00»); the blocks after it keep their arrows. No «Без времени» section: every pending block has a slot; missed blocks come first, at their past slots, with «прошёл». Then the done blocks with their done date.
5. Achievements: tiles of active achievements on the plan's activities (`BuildAchievementTiles` with the plan's activity ids); no section when there are none.
6. Two quick forms, one textarea each, posting to existing routes with a hidden `return_to=/web/plan`:
   - «Дневник»: `note` and a hidden `value=1` to `POST /web/progress/browse/{diary_activity_id}/points` (profile setting `diary_activity_id`; the form is hidden at 0);
   - «Идея»: `body` to `POST /web/ideas`.

### POST /web/plan/blocks/{id}/done
Marks the block done from the form's optional `comment` and `value` (default +1) through the same validation and writes as `mark_plan_block_done`, then `303` to `GET /web/plan?done={id}`. Posted from the plan page and from the «done with a note» page. A done block, an ended plan or an invalid value → re-render the page the form came from with an inline error, nothing written. 404 for a missing or another user's block.

### GET /web/plan/blocks/{id}/done
The «Выполнено» link of a calendar event, behind `WebMiddleware` (not logged in → login, then back to the link). Marks a pending block done right away (+1, note = title, the same validation and writes as the POST), then `303` to `GET /web/plan?done={id}`. An already done block writes nothing and redirects to `GET /web/plan?done={id}&earlier=1`. An ended plan → the plan page with an inline error. 404 for a missing or another user's block. Trade-off, accepted to try: a GET that writes can be triggered by a link preview or a prefetch.

### GET /web/plan/blocks/{id}
The «Выполнено с заметкой» page of a calendar event, behind `WebMiddleware`: the block's title, activity name (· step name), type and slot, and the comment and value form of «С комментарием» posting to `POST /web/plan/blocks/{id}/done`. A done block shows «уже выполнено {done_at}» and no form; an ended plan shows no form. 404 for a missing or another user's block.

### POST /web/plan/blocks/{id}/raise
Swaps the block with the first pending block without bounds of its type (`SwapPlanBlocks`), so they also swap slots, then `303` to `GET /web/plan`. A bounded block, a done block, a block of a type whose window is closed now, the first pending block of its type or an ended plan → re-render with an inline error, nothing changed. 404 for a missing or another user's block. Replaces `POST /web/plan/blocks/{id}/skip`, which is removed.

### GET /web/plan/feed.ics
**Auth**: screen key (`?key=`, `ScreenMiddleware`), `401` without it; listed in `auth.ScreenPages`, so the profile page shows its link.

`text/calendar; charset=utf-8`, `Cache-Control: no-cache`. A `VCALENDAR` with `X-WR-CALNAME:План`, `X-WR-TIMEZONE:Asia/Nicosia`, `REFRESH-INTERVAL;VALUE=DURATION:PT5M` and `X-PUBLISHED-TTL:PT5M`, and one `VEVENT` per block with a slot (Overview › Calendar feed):
- `UID`: `plan-block-{id}@{BASE_URL host}`, stable for the block's life; `DTSTAMP`: now;
- `DTSTART` / `DTEND`: the slot in UTC (`…Z`);
- `SUMMARY`: the title; a done block gets `✓ ` in front;
- `DESCRIPTION`: activity name (· step name), type and priority; for a pending block also «Выполнено: {BASE_URL}/web/plan/blocks/{id}/done», «Выполнено с заметкой: {BASE_URL}/web/plan/blocks/{id}» and «План: {BASE_URL}/web/plan» (to raise or reorder);
- `URL`: `{BASE_URL}/web/plan/blocks/{id}`; `TRANSP:OPAQUE`.

Text is escaped per RFC 5545 and lines are folded at 75 octets. A user without plans or types gets a valid empty calendar.

### GET /web/plan/types
Block types page, behind `WebMiddleware`, linked from the plan page and the profile page. Lists the types, earliest window first, each as an edit form: name, duration (minutes), weekday checkboxes Mon–Sun, window start and end (`<input type="time">`), limit per day (empty = none), and the number of pending blocks of the open plan with the type; below them, an empty form for a new type.

### POST /web/plan/types, POST /web/plan/types/{id}, POST /web/plan/types/{id}/delete
Create, save and delete a type through the same validation and writes as `create_plan_block_type`, `edit_plan_block_type` (the form sends every field; an empty limit clears it) and `delete_plan_block_type`, then `303` to `GET /web/plan/types`. A validation error re-renders the page with an inline error next to that form, nothing written. 404 for a missing or another user's type.

### Changes in other subdomains
- `AchievementFilter` (`achievements-spec.md`): new optional `ActivityIDs []int64`, only achievements on those activities (and on steps of them).
- `BuildAchievementTiles` gets an `activityIDs []int64` parameter passed into the filter; existing callers pass `nil`.
- `webui` nav: new `NavPlan` item «Plan».
- `POST /web/ideas` (`ideas-spec.md`) and `POST /web/progress/browse/{id}/points` (`progress-spec.md`): optional form field `return_to`; on success they redirect there instead of their own page. Only a path starting with `/web/` is accepted, anything else is ignored. Errors re-render their own pages as today.
- Profile (`profile-spec.md`): new setting kind `activity` (id of one of the user's own activities, 0 = none) and setting `diary_activity_id` of that kind, default 0; the user sets it to 67 «Дневник и заметки». At 0 the tablet's diary form is hidden.
- Profile page (`profile-spec.md`): a «Типы блоков» link to `GET /web/plan/types` (planning imports profile, so the forms live on a planning page rather than inside the profile page).
- Auth (`auth-spec.md`): `/web/plan/feed.ics` added to `auth.ScreenPages` and routed through `ScreenMiddleware`.

## Configuration

- Display timezone for plan dates and block type windows: `Asia/Nicosia`
- Next pending blocks on the e-ink page: 3
- Block type duration: 5–480 minutes
- Done blocks of ended plans in the feed: plans that ended in the last 14 days
- Feed refresh hint (`REFRESH-INTERVAL`, `X-PUBLISHED-TTL`): 5 minutes
- Layout search bound: 1 year from now (a safety stop; every valid type has a slot within a week)
- Default type: «default», 60 minutes, every day 00:00–23:59, at most 2 a day
- Unplanned block: created more than 6 hours after the plan's `created_at`

## E2E Tests

`tests/planning_test.go` (MCP), `tests/planning_web_test.go` (HTTP), `tests/planning_layout_test.go` (`LayOut` and `CurrentBlock` with a fixed `now`) and `tests/planning_feed_test.go` (the feed), table-driven, state asserted through the repository only. MCP and web tests that check slots use types whose window covers the whole day on every weekday, so they don't depend on the clock.

- `TestCreatePlan`:
  - creates the plan with blocks in the given order and returns them with activity and step names
  - a block on a paused activity succeeds
  - an open plan gets `ends_at` = now and the new one is the only open plan
  - a spike block on activity 70 with an idea in `spike` succeeds
  - blocks carry `type_id` and `type_name`, and `starts_at` / `ends_at` from the layout
  - a block with `not_before` / `not_after` returns them and a slot inside them
  - fails and writes nothing on: `not_after` in the past or not after `not_before`, bounds no slot of the block's type fits in (a 15:00–16:00 meeting on a 17:00–21:00 type), empty focus, `ends_at` in the past, no blocks, empty title, unknown priority, another user's type, another user's, a finished or a dropped activity, a step of another activity or not active, an idea not in `spike` or of another user; one bad block fails the whole plan and the open plan stays open
- `TestGetPlan`:
  - no `plan_id` → the open plan with `expired` = false, blocks laid out, and `current_block_id` = the pending block with the earliest slot
  - a block without `type_id` → the default type: `type_id` empty, `type_name` «default», a slot of 60 min
  - no open plan → the newest one with `expired` = true and no current block
  - by `plan_id` → that plan; done blocks have `done_at`
  - blocks carry `created_at`: the plan's own equal the plan's `created_at`, one added by `add_plan_blocks` later is now
  - `unplanned`: false for the plan's own blocks and for a block added 5 hours after the plan, true for one added 7 hours after (plan `created_at` moved back in the test)
  - no plans at all, or another user's plan → error
- `TestListPlans`: newest `ends_at` first, without blocks, with done / total counts per priority; `ends_from` / `ends_to` window; another user's plans not returned
- `TestEditPlan`:
  - changes only the given fields (`focus`, `ends_at`)
  - `block_order` reorders pending blocks, and done blocks keep their places
  - fails and changes nothing on: a call with no fields, `ends_at` in the past, `block_order` missing a pending block or with a done block or a foreign id, an ended plan
- `TestAddPlanBlocks`: appended at the end of the queue in the given order; no `type_id` → default; a block on a paused activity succeeds, a finished one fails; another user's type fails and adds nothing; an invalid block fails and adds nothing; an ended plan fails
- `TestEditPlanBlock`: changes only the given fields, clears `step_id` / `idea_id`, sets and clears (empty string) `not_before` / `not_after`, moves a missed block to new bounds where it gets a future slot again; changing `type_id` of a bounded block to a type that doesn't fit its bounds fails; sets `type_id` on an untyped block and changes it on a typed one, `updated_at` changes; another user's type, a done block, an ended plan, a step of another activity, or an idea not in `spike` fails and changes nothing
- `TestDeletePlanBlock`: removes a pending block; a done block, an ended plan, or another user's block fails
- `TestMarkPlanBlockDone`:
  - without fields: a point with value +1 and note = title, the block gets `progress_point_id`
  - with `comment` and `value` 2: note = title + comment, value 2
  - a repeatable step → the point has `executed_step_id`, the step stays active
  - a one_time step → the step is `finished` with `completed_by_progress_point_id` = the point; with a second pending block on the same step it stays active until that one is done too
  - a block on a paused activity → a point on it, the activity stays paused
  - a spike → the same text is appended to the idea's body
  - any pending block can be marked, not only the current one
  - a done block, an ended plan, or a value outside the activity's `progress_type` fails and writes nothing
  - deleting the point (`delete_progress_point`) makes the block pending again
- `TestDeletePlan`: deletes the plan and its blocks, their points stay; deleting the open plan doesn't reopen the previous one; another user's plan fails
- `TestPlanBlockTypes_*`: create and list (earliest window first, pending block counts); edit changes only `name` or replaces the whole `schedule`, a schedule without `max_per_day` clears it; a call with no fields fails; create and edit fail and write nothing on: empty, duplicate or «default» name, duration outside 5–480, no weekdays, a weekday outside 1–7, start not before end, a window shorter than one block, limit 0; delete a type with no pending blocks of the open plan → blocks of ended plans become default; delete with pending blocks fails and changes nothing; another user's type is not listed, edited or deleted
- `TestLayOut_*` (in `tests/planning_layout_test.go`):
  - slots go back to back from the window start with the type's duration, the last one ends by the window end
  - a slot under way at `now` is used; an ended slot is not, so the block takes the next slot, and past the window end the next day of the window (with Tue, Fri–Sun a block not done on Tuesday moves to Friday)
  - pending blocks of a type follow its queue order; blocks of other types don't change it
  - `max_per_day`: extra blocks go to the next day; blocks done today count toward the limit
  - overlapping windows of two types: the higher priority gets the slot, on a tie the earlier `position`; the other block moves to its next free slot
  - blocks go on past the plan's `ends_at` to their nearest slots, as if the period went on
  - an untyped block is laid out as default: 60 min from 00:00, at most 2 a day, competing with other types by priority
  - a done block gets its slot from `done_at` and its type's duration (60 min for default); done blocks don't take slots from pending ones
  - an expired plan lays out no pending block
  - window times are Nicosia wall-clock: the UTC slot shifts with the DST change
  - `not_before`: the planning block of a plan made on Sunday with `not_before` next Saturday 00:00 gets Saturday 19:00 of the «ритуал» window, not tonight; blocks behind it in the type's queue take the earlier slots
  - a block bounded 15:30–16:30 on the default type gets exactly 15:30–16:30, off the 00:00 grid
  - bounded blocks go first: a vital unbounded block of another type overlapping a bounded optional one moves to its next free slot; two bounded blocks, earlier `not_after` first
  - `not_after` passed while pending → `missed` at the last slot inside the bounds, in the past (a 15:00–16:00 meeting stays 15:00–16:00); bounds Tue–Thu not done → Thursday's last slot; two meetings bounded to the same hour → both get it, overlapping; a missed block doesn't take a slot from other blocks
  - `FitsBounds`: true for bounds containing a slot of the window, false for bounds outside it or shorter than the duration
  - `CurrentBlock`: the earliest slot, a missed block never; none laid out → the first pending in queue order; all done or an expired plan → nil
  - `ActiveTypes`: a type whose only pending blocks are bounded isn't active
  - `ActiveTypes`: the types with pending blocks whose window is open now, both of two overlapping ones; a type at its daily limit, off today's weekdays or without pending blocks isn't open; no such type → the one whose window opens next (later today, or on a later day, skipping a day at its limit), with `next`; pending default blocks don't count as an open window; no pending typed blocks → only default, or empty
  - the dentist example from Overview: current in the morning, after 09:00 the next morning, and the work block becomes current
- `TestPlanEinkWeb`:
  - opened with the user's screen key; shows the focus, the end date, the current block with activity, step, type and slot, the next 3 pending blocks by slot with their slots, and vital and important blocks left
  - an expired plan shows «План истёк» with the undone vital and important blocks
  - all blocks done → «Все блоки сделаны»
  - no plans → «Плана нет»
- `TestPlanWeb`:
  - shows the focus, the current block with its slot, «Выполнено» and «С комментарием», the other pending blocks by slot, untyped blocks shown as «default», no «Без времени», and done blocks with their date; no «Пропустить» anywhere
  - «↑» on pending blocks of every active type except the first of each; none on inactive types; the default type gets arrows too but is left out of «Сейчас: …», which names the other active types
  - `?done={id}` of a done block → the banner with its title, value and note; `&earlier=1` → «уже было выполнено» with the time; a pending, unknown or another user's id → no banner
  - an expired plan shows the banner and no block buttons
  - achievement tiles only for the plan's activities
  - the diary form posts to the `diary_activity_id` activity with `return_to=/web/plan`, no diary form when it is 0; the idea form posts to `POST /web/ideas` with `return_to=/web/plan`
  - another user's plan not shown
- `TestPlanWeb_Bounds`: a bounded block shows its bounds in the short form and has no «↑»; bounds equal to the slot aren't shown; a missed block is listed first at its past slot with «прошёл» and no bounds, isn't the current block on the plan and e-ink pages, and its «Выполнено» link from the calendar marks it
- `TestPlanWeb_NextWindow`: no open window with pending blocks → «Дальше: {type} {day} {start}–{end}» names the type whose window opens next, its blocks get «↑» and can be raised
- `TestPlanWeb_PastEnd`: a block that doesn't fit before the plan's end still gets a slot and follows a «Конец плана {day}, {time}» row on the plan page and a «Конец плана» line on the e-ink page; no such row when everything fits (in `TestPlanWeb`)
- `TestPlanBlockDoneWeb`: empty form → point +1 with note = title, `303` to `/web/plan?done={id}`; comment and value → note and value saved; a done block or an ended plan re-renders with an error and writes nothing; unknown or another user's block → 404
- `TestPlanBlockDoneLinkWeb`: `GET /web/plan/blocks/{id}/done` on a pending block that isn't current → point +1 with note = title, `303` to `/web/plan?done={id}`; a second GET writes nothing and redirects with `&earlier=1`; an ended plan → the plan page with an error, nothing written; no session → redirect to login with the link as `redirect`; unknown or another user's block → 404
- `TestPlanBlockPageWeb`: `GET /web/plan/blocks/{id}` shows the title, activity, type, slot and the form posting to `/web/plan/blocks/{id}/done`; posting a comment and value 2 → the point saved, `303` to `/web/plan?done={id}`; a done block shows «уже выполнено» and no form; an ended plan shows no form; unknown or another user's block → 404
- `TestPlanBlockRaiseWeb`: the third pending block of an active type swaps positions and slots with the first of that type, blocks of other types and done blocks unchanged, `303`; an untyped block swaps with the first pending default block; a block of a closed type, a bounded block, the first pending block of its type, a done block or an ended plan re-renders with an error and changes nothing; unknown or another user's block → 404; `POST /web/plan/blocks/{id}/skip` → 404
- `TestPlanTypesWeb`: the page lists the user's types with pending block counts, not another user's; create, save (empty limit clears it) and delete → `303` to `/web/plan/types`; an invalid form re-renders with an error and writes nothing; deleting a type with pending blocks re-renders with an error; another user's type → 404
- `TestPlanFeed_*` (in `tests/planning_feed_test.go`):
  - opened with the user's screen key, `text/calendar`; no key or a bad key → `401`; a session cookie without a key → `401`
  - one `VEVENT` per laid-out pending block and per done typed block, with `UID` `plan-block-{id}@host`, `DTSTART` / `DTEND` in UTC equal to the layout, `SUMMARY` = title, `✓ ` for a done block
  - a pending block's description has the done, done-with-a-note and plan links; a done block's has none
  - untyped blocks are in as «default»; blocks past the plan's end are left out; a missed block is in at its past slot with the done links
  - done blocks of a plan that ended 13 days ago are in, of one that ended 15 days ago are not
  - a raise swaps the `DTSTART` of the two events, `UID`s unchanged
  - commas, semicolons and new lines in a title are escaped; a long description is folded
  - no plans or types → a valid empty `VCALENDAR`; another user's blocks never appear
- `TestIdeasWeb_ReturnTo` (in `tests/ideas_web_test.go`): `return_to=/web/plan` → creates the idea and redirects there; `return_to` outside `/web/` (e.g. `https://example.com`, `//example.com`) → redirects to `/web/ideas`
- `TestBrowseCreatePointWeb_ReturnTo` (in `tests/progress_browse_web_test.go`): `return_to=/web/plan` → creates the point and redirects there; `return_to` outside `/web/` → redirects to the activity page
- `TestListAchievements_ActivityIDs` (in `tests/achievements_test.go`): only achievements on the given activities and their steps
- `TestEditProfile_DiaryActivity` (in `tests/profile_test.go`): set and clear `diary_activity_id`; another user's or a non-existent activity fails

## Changelog

- **13-12-26** — fixes to plan blocks: a done block closes its one_time step when it is the plan's last pending block on it; blocks on paused activities are allowed; blocks carry `created_at` in the MCP output and a computed `unplanned` flag (created more than 6 hours after the plan) (Overview, Database Schema rules, Go Code Structure, MCP Tools, Configuration, E2E Tests). Time bounds of a block: optional `not_before` / `not_after` that narrow the type's window (a meeting at a fixed hour, the planning block not before the last weekend); bounded blocks are laid out first and can't be raised; a pending block with no slot left inside its bounds is missed: it stays at its last slot in the past, in the calendar with its done links, and is never the current block; two bounded blocks may overlap; bounds shown short in brackets after the slot, a missed block without them (Overview, Architecture Diagrams, Database Schema, Go Code Structure, MCP Tools, HTTP Handlers, E2E Tests)
- **07-12-26** — `GET /web/plan/eink` opens with a screen key instead of falling back to user 1 (HTTP Handlers, E2E Tests). Plan blocks in the calendar: block types (`plan_block_types`: name and a JSONB `schedule` of duration, one weekly window of chosen weekdays and one time of day, optional daily limit) with MCP tools and the `GET /web/plan/types` page; `type_id` on blocks (required for new ones, nullable); slots computed on every read from now by type (`LayOut`, `CurrentBlock`), never stored; the current block is the earliest slot; skip replaced by raise to the top of the type (`POST /web/plan/blocks/{id}/raise`); done banner `?done=`; calendar «Выполнено» link `GET /web/plan/blocks/{id}/done` and «Выполнено с заметкой» page `GET /web/plan/blocks/{id}` behind the web session; `.ics` feed `GET /web/plan/feed.ics` with the screen key; raise only within active types (window open now with pending blocks, else the next window), a small «↑» instead of «Наверх» and the active types highlighted on the plan page (`ActiveTypes`); a block without a type is of the built-in default type (60 min, any time, 2 a day), `type_id` optional again; the layout goes past `ends_at` (every pending block has a slot, «Конец плана» row instead of «Без времени», past-end blocks left out of the feed); the e-ink current block shows its type (Overview, Architecture Diagrams, Database Schema, Go Code Structure, MCP Tools, HTTP Handlers, Configuration, E2E Tests)
- **29-11-26** — initial version: architecture of the planning subdomain (Overview, Architecture Diagrams, Database Schema, Go Code Structure); a plan is a focus and a queue of untimed blocks with at most one open plan per user (no statuses, a new plan ends the open one); screens show the open plan, else the newest as expired; every block works on an activity, optionally on a step or as a spike on an idea (a spike on a new idea is a block of 70); priority vital, important or optional; marked done (value +1 and note = title, or a custom value with a comment; no planned value) or skipped by swapping with the next pending block; activity 70 stays and every plan has its planning block; a block is done when its `progress_point_id` is set, no status column; blocks have `updated_at`; no indexes; MCP tools: create_plan, get_plan, list_plans, edit_plan, add_plan_blocks, edit_plan_block, delete_plan_block, mark_plan_block_done, delete_plan (MCP Tools, Overview); marking done = creating the point + `UpdatePlanBlock`, no dedicated repository method; web pages `GET /web/plan/eink`, `GET /web/plan` and its done / skip forms, diary and idea forms posting to the existing routes with `return_to`, `AchievementFilter.ActivityIDs`, profile setting `diary_activity_id` (HTTP Handlers, Configuration, Overview); E2E tests in `tests/planning_test.go` and `tests/planning_web_test.go` (E2E Tests); the follow-ups section removed once «Ритуалы и процесс», «Механика системы» and the MCP instructions were updated
