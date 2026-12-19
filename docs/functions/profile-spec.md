# Profile - Complete Specification

## Overview

Subdomain (`action/profile`) that makes users real rows in the database and gives each user a profile: their own settings and a link to their manifest. Until now users lived only in the `USERS` env var and every tunable value was hardcoded.

- A **user** is an id, a login name, a bcrypt password hash, settings and `created_at`. The `users` table replaces the `USERS` env var as the login store (see `auth-spec.md`); `USERS` is retired. Existing users are moved once by hand: a SQL insert into the production database with the same ids and bcrypt hashes. The app has no code to create users.
- **Settings** are a key-value JSONB object on the user row. Only values the user changed are stored; a key that is absent reads as its default. Every known key has a kind, a default and its validation in code (see Configuration): an `int` key has an allowed range, a `doc` key holds the id of one of the user's own documents (0 = none), an `activities` key holds a list of ids of the user's own activities (default empty). An unknown key or an invalid value is an error. Keys: `manifest_doc_id`; the WIP limits (max active activities in total, max active activities per `progress_type`); and `limit_exempt_activity_ids`, the active activities left out of both activity limits (service ones such as weekly planning or the journal, «Ритуалы и процесс» §2.6).
- The **limits are enforced** in `progress` (`progress-spec.md`), which reads them through one exported `profile.LoadLimits`.
- The **manifest** is one of the user's documents (`docs-spec.md`): the setting `manifest_doc_id` says which document it is. No foreign key: ownership is checked in code on write, and a deleted or foreign id reads as no manifest. Its content is read and edited with the existing doc tools. What the manifest contains and how the agent uses it is defined later.

Interfaces:
- **MCP**: `get_profile`, `edit_profile`.
- **Web**: one profile page with a settings form, a manifest document picker, the screen links (personal links for the e-ink pages and the plan's calendar feed, `auth-spec.md`) and a link to the plan block types page (`planning-spec.md`), linked from the user menu in the shell header (`webui-spec.md`).

Out of scope: creating users or changing passwords through MCP or web, deleting users, defining the manifest.

## Architecture Diagrams

### Entity Relation Diagram

```mermaid
erDiagram
    USERS {
        bigint id PK
        text name "login name, unique"
        text password_hash "bcrypt"
        jsonb settings "changed values only, incl. manifest_doc_id and limit_exempt_activity_ids"
        timestamptz created_at
    }
    ACTIVITIES {
        bigint id PK
        string status
    }
    USERS ||--o{ ACTIVITIES : "limit_exempt_activity_ids (in settings, no FK)"
```

### C4 Context Diagram

```mermaid
graph TD
    Agent[Claude / ChatGPT] -->|get_profile, edit_profile| MCP["/app/mcp"]
    User[User browser] -->|GET/POST /web/profile| Web["/web/profile"]
    User -->|login| Auth[action/auth]
    MCP --> Profile[action/profile]
    Web --> Profile
    Profile --> DB[(Postgres: users, docs, activities, user_keys)]
    Profile -->|NewScreenKey, EncodeScreenKey| Auth
    Progress[action/progress] -->|LoadLimits| Profile
    Auth --> DB
```

## Database Schema

### SQL DDL

File `gateways/db/migrations/users.sql`.

```sql
CREATE TABLE IF NOT EXISTS users (
    id              BIGINT PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    settings        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (jsonb_typeof(settings) = 'object')
);
```

Cleanup of the removed `max_achievements` setting (idempotent):

```sql
UPDATE users SET settings = settings - 'max_achievements' WHERE settings ? 'max_achievements';
```

`id` is not generated: users moved by hand keep their ids from `USERS`, so every existing `user_id` in other tables stays valid. Other tables keep `user_id` without a foreign key.

## Go Code Structure

### Domain Models

```go
package domain

// User is a login and its profile.
type User struct {
    ID            int64
    Name          string
    PasswordHash  string
    Settings      map[string]json.RawMessage // changed values only; defaults live in action/profile
    CreatedAt     time.Time
}

// UserFilter selects one user: by ID (profile, token refresh) or by Name (login).
type UserFilter struct {
    ID   int64
    Name string
}
```

```go
package profile

// SettingKind says how a setting value is validated.
type SettingKind string

const (
    SettingInt SettingKind = "int" // integer in [Min, Max]
    SettingDoc SettingKind = "doc" // id of the user's own document, 0 = none
    SettingActivities SettingKind = "activities" // list of ids of the user's own active activities, default empty
)

// Setting is one known settings key with its kind, default and range.
type Setting struct {
    Key         string
    Kind        SettingKind
    Description string
    Default     int64
    Min         int64 // int only
    Max         int64 // int only
}

// SettingValue is a setting as shown to the user: effective value and default.
type SettingValue struct {
    Key         string `json:"key"`
    Description string `json:"description"`
    Value       int64  `json:"value"`
    Default     int64  `json:"default"`
    DocTitle    string `json:"doc_title,omitempty"` // doc kind: title of the referenced document
    Activities  []SettingActivity `json:"activities,omitempty"` // activities kind: the listed activities (Value and Default unused)
}

// SettingActivity is one activity in an activities setting, shown with its name.
type SettingActivity struct {
    ID   int64  `json:"id"`
    Name string `json:"name"`
}

// Limits are the effective WIP-limit settings, read by progress.
type Limits struct {
    MaxActiveActivities      int
    MaxActivePerProgressType int
    ExemptActivityIDs        map[int64]bool
}

// LoadLimits reads the user's limit settings, defaults applied.
func LoadLimits(ctx context.Context, db gateways.DB, userID int64) (Limits, error)
```

### Repository Interface

```go
// Users (see docs/functions/profile-spec.md)
CreateUser(ctx context.Context, user *domain.User) error                     // tests only: seeds users; the app never creates users
GetUser(ctx context.Context, filter domain.UserFilter) (*domain.User, error) // by ID or by Name (exactly one set); nil when not found
UpdateUser(ctx context.Context, user *domain.User) error                  // settings; caller has already merged the change onto a fetched user
```

## MCP Tools

### get_profile

The caller's name and every known setting with its effective value and default; a `doc` setting also shows the document title, an `activities` setting lists its activities with names. A `doc` id that no longer points to the user's document reads as 0; an `activities` id that no longer points to the user's own activity is left out.

### edit_profile

Partial update of `settings` (key → value): only given keys change, a value equal to the default removes the key from storage. A value is a number for `int` and `doc` keys and an array of ids for an `activities` key, which replaces the whole list (`[]` clears it, duplicates collapse). A `doc` value must be the user's own document; every id in an `activities` value must be the user's own activity with `status = active`. An empty `settings`, an unknown key, a value of the wrong shape, an `int` value out of range, a foreign / non-existent document or an activity that is foreign, missing or not active is an error. Returns the profile as `get_profile` does.

## HTTP Handlers

### GET /web/profile

Profile page: name, a settings form: a number input per `int` setting showing its default, a select per `doc` setting listing the user's documents plus «none», a multi-select per `activities` setting listing the user's `status = active` activities with the saved ones selected. Linked from the shell's user menu.

Below the settings, a «Ссылки для экранов» section: with a key (`GetUserKey`), the full link (`BASE_URL` + path + `?key=` + `auth.EncodeScreenKey`) for each of `auth.ScreenPages` and a «Новый ключ» button with a note that the old links stop working; without one, only a «Создать ссылки» button. Both buttons post to `POST /web/profile/screen-key`. The feed link (`/web/plan/feed.ics`) gets a note: subscribe to it by URL in Google Calendar or macOS Calendar.

Below the screen links, «Типы блоков»: the number of the user's plan block types and a link to `GET /web/plan/types`, where they are edited (`planning-spec.md`).

### POST /web/profile/screen-key

Replaces the user's key with a new one (`auth.NewScreenKey`: delete the old row, insert a new one), then `303` to `GET /web/profile`. No fields.

### POST /web/profile

Saves the form through the same validation and write path as `edit_profile` (nothing selected in a multi-select clears that list), then redirects `303` to `GET /web/profile`; on a validation error re-renders the page with an inline error and saves nothing.

## Configuration

- **Setting `manifest_doc_id`**: kind `doc`, default 0 (none)
- **Setting `max_active_activities`**: default 6, range 1–50
- **Setting `max_active_activities_per_progress_type`**: default 3, range 1–50
- **Setting `limit_exempt_activity_ids`**: kind `activities`, default empty
- **Password hash**: bcrypt, default cost

## E2E Tests

`tests/profile_test.go` (MCP) and `tests/profile_web_test.go` (HTTP), table-driven, state asserted through the repository only.

- `TestGetProfile`: fresh user shows all settings at defaults; changed setting shows its value; `manifest_doc_id` shows the document title; `limit_exempt_activity_ids` lists activities with names, a deleted activity left out
- `TestEditProfile`: one setting changes, others stay; value equal to default removes the key; set and clear `manifest_doc_id`; empty settings, unknown key, value below min or above max, other user's document, non-existent document fail and change nothing; set, replace and clear `limit_exempt_activity_ids`; paused, other user's or non-existent activity, number instead of array fail and change nothing
- `TestProfileWeb_ScreenKey`: no key → «Создать ссылки», no links; `POST /web/profile/screen-key` → `303`, the page shows the four links (three screen pages and the feed) with a key that opens `/web/plan/eink` with this user's plan; a second `POST` changes the key, the old link gets `401`, one row in `user_keys`; another user's key is untouched
- `TestProfileWeb`: `GET /web/profile` shows settings with defaults and the user's documents in the manifest select, not another user's; the exemption multi-select lists only the user's active activities, saved ones selected; `POST` saves and redirects `303`, including the exemption selection and clearing it; out-of-range value re-renders with an error and saves nothing; «Типы блоков» shows the user's type count and links to `/web/plan/types`

## Changelog

- **19-12-26** — achievements removed: setting `max_achievements` and `Limits.MaxAchievements` dropped; stored `max_achievements` keys deleted by the migration (Overview, Architecture Diagrams, Database Schema, Go Code Structure, Configuration)
- **07-12-26** — «Ссылки для экранов» section on the profile page and `POST /web/profile/screen-key` to replace the user's one key (Overview, Architecture Diagrams, HTTP Handlers, E2E Tests); the plan's calendar feed link among the screen links and a «Типы блоков» link to `/web/plan/types` (Overview, HTTP Handlers, E2E Tests)
- **28-11-26** — limits are now enforced (by progress and achievements through `LoadLimits`); new `activities` setting kind and `limit_exempt_activity_ids` setting for activities outside the WIP limit, multi-select on the web page (Overview, Architecture Diagrams, Go Code Structure, MCP Tools, HTTP Handlers, Configuration, E2E Tests)
- **21-11-26** — initial version: `users` table replacing the `USERS` env var as the login store (users moved by hand with SQL), key-value settings with WIP limits and `manifest_doc_id` as a link to a document, `get_profile` / `edit_profile`, profile web page
