# Profile - Complete Specification

## Overview

Subdomain (`action/profile`) that makes users real rows in the database and gives each user a profile: their own settings and a link to their manifest. Until now users lived only in the `USERS` env var and every tunable value was hardcoded.

- A **user** is an id, a login name, a bcrypt password hash, settings and `created_at`. The `users` table replaces the `USERS` env var as the login store (see `auth-spec.md`); `USERS` is retired. Existing users are moved once by hand: a SQL insert into the production database with the same ids and bcrypt hashes. The app has no code to create users.
- **Settings** are a key-value JSONB object on the user row. Only values the user changed are stored; a key that is absent reads as its default. Every known key has a kind, a default and its validation in code (see Configuration): an `int` key has an allowed range, a `doc` key holds the id of one of the user's own documents (0 = none). An unknown key or an invalid value is an error. First keys are `manifest_doc_id` and the WIP limits: max active activities in total, max active activities per `progress_type`, max achievements. Nothing reads them yet: enforcing the limits in `create_activity` / `create_achievement` stays the separate backlog item «23-09-26 — Enforce activity/achievement limits», which will read them from here.
- The **manifest** is one of the user's documents (`docs-spec.md`): the setting `manifest_doc_id` says which document it is. No foreign key: ownership is checked in code on write, and a deleted or foreign id reads as no manifest. Its content is read and edited with the existing doc tools. What the manifest contains and how the agent uses it is defined later.

Interfaces:
- **MCP**: `get_profile`, `edit_profile`.
- **Web**: one profile page with a settings form and a manifest document picker, linked from the user menu in the shell header (`webui-spec.md`).

Out of scope: creating users or changing passwords through MCP or web, deleting users, enforcing the limits, defining the manifest.

## Architecture Diagrams

### Entity Relation Diagram

```mermaid
erDiagram
    USERS {
        bigint id PK
        text name "login name, unique"
        text password_hash "bcrypt"
        jsonb settings "changed values only, incl. manifest_doc_id"
        timestamptz created_at
    }
```

### C4 Context Diagram

```mermaid
graph TD
    Agent[Claude / ChatGPT] -->|get_profile, edit_profile| MCP["/app/mcp"]
    User[User browser] -->|GET/POST /web/profile| Web["/web/profile"]
    User -->|login| Auth[action/auth]
    MCP --> Profile[action/profile]
    Web --> Profile
    Profile --> DB[(Postgres: users, docs)]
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
}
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

The caller's name and every known setting with its effective value and default; a `doc` setting also shows the document title. A `doc` id that no longer points to the user's document reads as 0.

### edit_profile

Partial update of `settings` (key → value): only given keys change, a value equal to the default removes the key from storage. A `doc` value must be the user's own document. An empty `settings`, an unknown key, an `int` value out of range or a foreign / non-existent document is an error. Returns the profile as `get_profile` does.

## HTTP Handlers

### GET /web/profile

Profile page: name, a settings form: a number input per `int` setting showing its default, a select per `doc` setting listing the user's documents plus «none». Linked from the shell's user menu.

### POST /web/profile

Saves the form through the same validation and write path as `edit_profile`, then redirects `303` to `GET /web/profile`; on a validation error re-renders the page with an inline error and saves nothing.

## Configuration

- **Setting `manifest_doc_id`**: kind `doc`, default 0 (none)
- **Setting `max_active_activities`**: default 6, range 1–50
- **Setting `max_active_activities_per_progress_type`**: default 3, range 1–50
- **Setting `max_achievements`**: default 6, range 1–50
- **Password hash**: bcrypt, default cost

## E2E Tests

`tests/profile_test.go` (MCP) and `tests/profile_web_test.go` (HTTP), table-driven, state asserted through the repository only.

- `TestGetProfile`: fresh user shows all settings at defaults; changed setting shows its value; `manifest_doc_id` shows the document title
- `TestEditProfile`: one setting changes, others stay; value equal to default removes the key; set and clear `manifest_doc_id`; empty settings, unknown key, value below min or above max, other user's document, non-existent document fail and change nothing
- `TestProfileWeb`: `GET /web/profile` shows settings with defaults and the user's documents in the manifest select, not another user's; `POST` saves and redirects `303`; out-of-range value re-renders with an error and saves nothing

## Changelog

- **21-11-26** — initial version: `users` table replacing the `USERS` env var as the login store (users moved by hand with SQL), key-value settings with WIP limits and `manifest_doc_id` as a link to a document, `get_profile` / `edit_profile`, profile web page
