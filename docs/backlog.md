# Backlog

List of ideas for future work. Each idea must be turned into a feature document (`docs/functions/{subdomain}-spec.md`) before implementation starts, per the AI-Driven Development Convention.

Each item is headed by the date it was added (DD-MM-YY), not a sequence number — that way removing a done item never forces renumbering the rest. When one item depends on another, reference it by date + title. Items are listed in rough priority order (top = next), not by date.

## 06-12-26 — Achievements: rework into a profile tab of earned achievements

Remove the current achievements feature from MCP and the web (progress tracking per type, `/web/achievements`, the e-ink page, the tiles embedded in Money, Progress and Workouts) and replace it with a tab on the profile page that lists achievements already earned. The agent creates them at the retro, as a record of what was achieved, not a target with computed progress.

**Why:** achievements as targets with computed progress duplicate what activities, steps and plans already track, and they aren't used in the current process. What the retro needs is a place to write down what was actually achieved and see it later.

**Open question:** decide in the feature doc what an earned achievement holds (title, description, date, link to an activity or a value), whether existing achievement rows are migrated or dropped, and what replaces the achievements e-ink page (related to 01-11-26 — New glanceable dashboard for e-ink displays and a desk tablet).

**Depends on:** `docs/functions/achievements-spec.md` (implemented), `docs/functions/profile-spec.md` (implemented)

## 06-12-26 — Planning: plan blocks in the calendar as an .ics feed

Lay plan blocks out in time by their type and serve them as an iCalendar feed, so they show in the calendar apps the user already uses (Google Calendar on the web and Android, macOS Calendar), linked to the block by id instead of by an `activity_id` in the event description.

- **Block types in the profile:** the user sets up block types in profile settings: a name, a block duration, the weekly windows the type runs in (days of the week, start and end time) and an optional limit of blocks per day. The window says when blocks of the type may go, the limit says how many; without a limit the window is filled whole. E.g. "quick" 15 minutes on weekday mornings 08:00–09:00, at most 3 a day; "work" 60 minutes on weekdays 14:00–18:00; "personal" 45 minutes every day after 18:00, at most 1 a day.
- **Type on a block:** a block gets a type instead of a time. The type is required for new blocks in `add_plan_blocks` and settable in `edit_plan_block`, but the column is nullable, so existing blocks keep working without one. A block without a type gets no time: it is listed on the plan screens without a day and time and stays off the calendar.
- **Automatic layout from now, computed on every read:** each type has its own queue (the block order within the type), and the user changes only that order. On every request the system lays pending blocks of a type out in queue order into the type's windows, starting from the current time, not from the plan's start. Slots go back to back from the window start with the type's duration; a pending block takes the first slot that hasn't ended yet, a block doesn't cross the end of a window, and once a day has reached the type's limit the next block goes to the next day. The layout goes up to the plan's `ends_at`; a block that doesn't fit before it gets no time, like an untyped block. Where windows of two types overlap, the slot goes to the block with the higher `priority` (vital, then important, then optional), and on a tie to the block earlier in the plan. Nothing about time is stored, so a block that wasn't done slides to the next slot, and past the end of the window to the next day. E.g. "call the dentist" (quick, 08:00–09:00) is current in the morning; if it isn't done by 09:00 it moves to tomorrow morning, and the current block becomes "perf review" (work, from 14:00). A done block is shown at the slot it was done in (from its progress point's time and the type's duration).
- **Date and time on the plan screens:** `GET /web/plan` and `GET /web/plan/eink` list pending blocks by their computed time instead of queue position, each with its day and time (e.g. «пн 07.12, 18:00–18:45»), from the same layout as the feed. The current block is the one whose slot is now or comes next; «Выполнено» stays only on the current block.
- **Done feedback:** every done (the plan screen forms, the calendar «Выполнено» link and the «Выполнено с заметкой» page) redirects to `GET /web/plan?done={id}`. With `done` set the page shows a banner at the top with the block just marked: «✓ Выполнено: {title}», its value and note. When the calendar link opens an already done block, the banner says it was done earlier, with the time it was done. An unknown or another user's id in `done` is ignored.
- **Feed:** a `GET` `.ics` feed with one VEVENT per laid-out block: `UID` built from the block id, title from the activity / step, ✓ in the title when done. Opened by a personal link with a key, no web session (related to 29-11-26 — Personal links for screen pages instead of the default user).
- **Done links:** the event description has two links:
  - «Выполнено»: `GET /web/plan/blocks/{id}/done` marks the block done right away (+1, note = title, the same validation and writes as `POST /web/plan/blocks/{id}/done`) and redirects to `GET /web/plan`, no extra tap. An already done block just redirects, so opening the link twice doesn't add a second point. Trade-off, accepted to try: a GET that writes can be triggered by a link preview or prefetch.
  - «Выполнено с заметкой»: a page with the comment and value form, as «done with a comment» on the plan screen, posting to `POST /web/plan/blocks/{id}/done`.

  Any pending block can be marked done this way, not only the current one; on the plan screen «Выполнено» stays only on the current block.
- **Raise to the top instead of skip:** the «Пропустить» button and `POST /web/plan/blocks/{id}/skip` are removed. Every pending block except the first of its type gets a «Наверх» button: `POST /web/plan/blocks/{id}/raise` swaps it with the first pending block of the same type through `SwapPlanBlocks`, so the two blocks also swap their slots in the calendar. The event description links to `GET /web/plan` for this.
- **Busy slots in the work calendar:** a Google Apps Script in the work account fetches the feed on a timer and copies each block into the primary calendar as a private "Busy" event (tagged with the `UID`, updated and deleted on later runs), because a calendar subscribed by URL doesn't count for free/busy. The script lives outside the repo; the feature doc only fixes the feed format it relies on. A ready-made script to check first: GAS-ICS-Sync.

**Rejected (spike 06-12-26 with a mock `.ics` feed and a read-only CalDAV server):**
- *Google Tasks* (API or Apps Script): the API keeps only the due date and drops the time, so a task can't sit in a time slot; not shown in macOS Calendar; tasks don't count for free/busy.
- *Calendar API with OAuth or a service account*: needs a Google Cloud project; OAuth also needs a consent screen and token refresh (7-day tokens while the app is in testing).
- *CalDAV server*: Google Calendar on the web can't connect it, Android needs DAVx⁵ or OneCalendar; macOS Calendar received the mock's VTODO but didn't show it.
- *VTODO in the feed*: Google and macOS Calendar ignore tasks in a subscribed feed, so blocks go out as events.

Known trade-off: Google refreshes a subscribed feed every few hours, so a done or a raise shows in Google with a delay (Apple Calendar can poll every 5 minutes).

**Why:** a block is marked done only through the agent at the retro ("did / didn't"), and calendar slots are tied to blocks only by text in the event description. With the feed the calendar shows the plan itself and a block is marked done right from the event in any calendar app, without a third-party task service. Types put blocks into the right part of the day without placing each one by hand, and raising a block to the top is the one reorder the page needs (skip only swaps a block with the next one).

**Depends on:** `docs/functions/planning-spec.md` (implemented)

## 02-11-26 — Learning: pronunciation audio for words

A play button next to a word on the flashcard / review page, the vocabulary list and the word page, so the user hears how the term is pronounced (mainly Greek; terms of a plan without a language, like Kubernetes, have no audio).

Two ways to do it, to choose in the feature document:

- **Text-to-speech in the browser** (Web Speech API, `speechSynthesis` with `lang="el-GR"`): free, nothing stored, works for any word right away. But it needs client-side JS, an exception to the "no client-side JS" rule for these pages, and the voice depends on the device: macOS/iOS have a Greek voice, other systems may have none or a poor one, so the same word can sound different on phone and laptop.
- **Audio files prepared on the server** with a TTS API (e.g. Google Cloud TTS, Azure, OpenAI): one stable, good voice everywhere, played with a plain `<audio controls>` element, no JS. Costs a paid API, an API key env var, and storage: generate when a word is added or edited (term changed → regenerate), or on the first request and cache it; stored in the shared file storage under a key derived from the word (e.g. `learning/audio/{vocabulary_id}.mp3`, overwritten on regenerate), no metadata table.

Open questions: which language a plan's terms are in (a `language` field on the plan, which also tells whether audio applies at all); whether to also voice gap sentences and example phrases; what happens when the TTS API is down (the word saves without audio and gets it later).

**Decided (28-11-26):** web pages show a file through the app handler `GET /web/files/*key` from `docs/functions/files-spec.md`, which streams the bytes (Range requests and audio seeking work, stable URL); a presigned link only where there is no web session (a link in chat or Telegram). Each feature keeps its own file metadata; there is no generic `files` table.

**Why:** words are learned from text only, so the user doesn't know how a word sounds and memorizes a wrong pronunciation, especially the stress, which Greek marks but which is easy to ignore when reading.

**Use cases:**
- Hear a new word on its first flashcard
- Replay a word in the vocabulary list before speaking practice
- A future "listen and type the word" review mode

**Depends on:** `docs/functions/learning-spec.md` (implemented); `docs/functions/files-spec.md` (implemented; if audio files are prepared on the server); related to the word review modes in `docs/functions/learning-spec.md` (a listening mode)

## 25-09-26 — Mechanics/rituals docs for food, workout, finance

Write mechanics and/or rituals documents for food, workout, and finance through `create_doc` / `create_doc_chunk`, same shape as the activities pair («Механика системы», «Ритуалы и процесс») — mechanics normative against the code, rituals covering the actual day-to-day process (when/why, not just what fields exist).

**Why:** `transport/mcp/instructions.md` was trimmed to a dispatcher (subdomain → first tool call) for every subdomain, including food/workout/finance — but unlike activities, they have no `get_doc` fallback yet, so anything beyond "which tool to call first" that used to live in the old instructions text (metaphor scripts, exact wording, detailed procedure) is currently just gone until this is written.

## 02-10-26 — Contacts CRM: collecting information about people

New subdomain for a personal contacts CRM — a place to keep what is known about people the user interacts with, instead of keeping it in memory or scattered across chats.

- A contact: name, short description (who this person is, how the user knows them), created_at, updated_at.
- Notes about a contact: free-text facts and interaction notes added over time (what was discussed, interests, important dates), each with created_at.
- MCP: create/edit a contact, add a note, search contacts and notes, read a contact with its notes.
- Web: list and read contacts with their notes.

**Why:** Information about people (what they do, what was discussed last time, what matters to them) currently lives nowhere structured, so it gets lost between conversations. A dedicated subdomain lets the agent save facts mid-conversation and pull them back up before the next meeting or message.

**Use cases:**
- After a meeting or call, tell the agent what was learned about the person and have it saved as a note.
- Before meeting someone, ask the agent for everything known about them.
- Find a person by a remembered detail ("who was the one working on Kubernetes at ...").

**Open question:** decide in the feature doc which fields are structured (birthday, contacts/links, company, tags) and which stay as free-text notes.

## 11-11-26 — Docs: file storage for images and PDFs, with MCP tools and web UI

Documents hold text chunks only. Add file storage for images (PNG/JPEG) and PDFs, attached to a document (and optionally to one chunk), so a document can carry the pictures and source pages its text refers to:

- **Storage**: files stored per user (`user_id` scoped like everything else), with name, content type, size and the document / chunk they belong to; the bytes live in the shared S3 file storage (`docs/functions/files-spec.md`). Size and type limits checked before writing
- **MCP tools**: upload a file to a document (base64 or a URL to fetch), list a document's files, read one (an image an agent can look at, a PDF page or page range), delete one. A chunk can reference an attached file by id in its markdown, so `get_doc` shows which pictures go with which task
- **Web UI on the docs pages**: show attached images inline next to the chunk that references them, a list of the document's files with download links, and an upload form (POST form, write-then-redirect, no client-side JS)

Metadata lives in a docs-owned table (e.g. `doc_files`: id, user_id, doc_id, chunk_id, name, content type, size, key), not in a generic `files` table.

Open questions: whether a PDF is stored whole or split into pages; whether to render PDF pages to images on upload (so the agent and the web page can show one page); thumbnails; per-user storage quota; what happens to files when a document or chunk is deleted.

**Decided (28-11-26):** web pages show a file through the app handler `GET /web/files/*key` from `docs/functions/files-spec.md`, which streams the bytes (Range requests and audio seeking work, stable URL); a presigned link only where there is no web session (a link in chat or Telegram). Each feature keeps its own file metadata; there is no generic `files` table.

**Why:** the Greek A1 exercise banks lost their pictures in the transfer from PDF — 56 of 755 tasks of «Ελληνικά για σας» are marked `[картинка]` (clocks, maps, the metro scheme, photos to label, crossword grids), and many can't be done without the picture. With files attached to the document, the agent could show the picture (or the original PDF page) with the task, and the source PDFs would live next to the banks instead of only on the laptop.

**Use cases:**
- A bank task marked `[картинка]` shows its picture in chat and on the docs web page, so it can be planned like any other task
- The agent opens the original PDF page of a task to check the layout or a missed reference
- Attaching a photo or scan to any other document (plans, notes)

**Depends on:** `docs/functions/docs-spec.md` (implemented); `docs/functions/files-spec.md` (implemented)

## 13-10-26 — Rework life_parts into Values

Rename and rework `life_parts` into `values` — the user's personal values — and make them a first-class, editable entity instead of a read-only tag list.

- A value: name, description, created_at, updated_at. Replaces the `life_parts` table; existing rows are migrated.
- Full MCP for the user's values: create, edit, delete and list (replaces the read-only `list_life_parts`).
- Activity ↔ value link: replaces `activities.life_part_ids` with a link that carries its own free-text description of how the activity supports, advances or protects that value. Existing `life_part_ids` are migrated into links.
- `create_activity` / `edit_activity` / `get_activity_list` and the Progress web pages switch from life part ids to value links with their descriptions.

**Why:** Life parts can only be inserted by hand via SQL and attach to an activity as a bare id, so the link says nothing about why the activity matters. Values are what «Ритуалы и процесс» actually reasons about ("Ценности: Влияние, Мастерство, Независимость, Здоровье, Близкие"); making them editable and requiring each activity to state how it serves a value turns the link into something reviews can check, not just a category tag.

**Use cases:**
- Add, rename or reword a value in conversation with the agent, without a SQL insert.
- When creating an activity, write down how it supports, advances or protects each value it is linked to.
- At a review, read an activity together with its value links and decide whether it still serves them; see which values have no active activity.

**Open question:** decide in the feature doc whether the link description is required or optional, and whether the kind of contribution (supports / advances / protects) is a structured field or stays inside the free text.

## 29-11-26 — Personal links for screen pages instead of the default user

The e-ink pages open without a login and fall back to user 1: `GET /web/progress`, `GET /web/achievements/eink`, and `GET /web/plan/eink` from `docs/functions/planning-spec.md`. Replace the fallback with a personal link that identifies the user, like `/web/plan/eink?key=<key>`. The screen pages read the user only from the key; with no key or a bad one they return 401, and the fallback to user 1 is removed. The key is long-lived, since a display is set up once, and can be revoked. The user gets a link from a profile page action or an MCP tool.

Two ways to make the key, to choose in the feature document:

- **Signed JWT:** signed with the existing JWT secret (`docs/functions/auth-spec.md`), with the user id inside and its own `aud`, so a web session token or an MCP bearer token can't be used as one. Nothing is stored, but the link is long, and revoking one link without changing the secret needs a token id or a per-user version kept in the profile settings.
- **Sqids:** a short, readable key. Sqids only encodes numbers and has no secret: anyone who knows the alphabet can decode a key or make one for another user id. So the encoded number must not be the user id. It has to be the id of a random row in a new link table that stores the user and the page, and revoking a link deletes that row. The other option is to add a random component to the encoded numbers and check it against the stored value.

**Why:** anyone who knows the URL sees user 1's data. And with real users in the `users` table, a second user can't have their own screens at all.

**Depends on:** `docs/functions/auth-spec.md` (implemented), `docs/functions/profile-spec.md` (implemented)

## 01-11-26 — New glanceable dashboard for e-ink displays and a desk tablet

Come up with a new visualization for the e-ink displays and for a tablet hanging on the desk: one shared dashboard that shows the most important things at once, or rotates through them one at a time.

- Decide what is worth showing: choose across subdomains rather than mirroring one list per page.
- Design it for both devices: e-ink (black and white, slow refresh, fixed viewport) and the tablet (color, can rotate content).
- Add a gamified layer that makes following through on plans visible and rewarding.
- Replaces the current `/web/progress` and `/web/achievements/eink` screens if the new concept covers them.

**Why:** The goal is to not forget, not give up, and actually do what was planned, with the execution gamified. The e-ink displays were built for this same goal, but the concept of the system has changed a lot since then, so they no longer seem useful and the user has stopped looking at them.

**Open question:** decide in the feature doc what the concept is before any screens: which information earns a place, whether it is one screen or a rotation, what the game mechanic is, and whether the rotation is an accepted exception to the "no client-side JS" rule for web pages.

## 01-11-26 — Dynamic transaction parsing rules in Lua

Move transaction import rules out of Go code into Lua scripts stored in the user's profile settings, so the user can tell their agent to add a new import, with its column parsing and category rules, without any Go change or deploy.

- Account types as a profile setting: each account type carries its own Lua CSV parser. The accounts supported on import come from settings instead of the hardcoded list in `ParserFor` and the import form.
- CSV parsing in Lua: the script for an account type turns a bank export's columns into raw transactions. It replaces the Go `RevolutParser` and `BankOfCyprusParser`, whose logic is ported to Lua.
- Category rules in Lua: the script that turns a merchant and description into a category replaces the hardcoded `InferCategory` rules in `action/money/parser.go`.
- MCP: the agent can read, edit and revert these scripts and add a new account type, so a bad change can be rolled back.
- Import: `action/money/import_web.go` reads the scripts' content from the profile and executes them.

**Why:** Every new bank, export format, merchant or category fix currently needs a code change and a deploy. Keeping the rules as per-user scripts lets the agent handle them in conversation, right when a new export or a wrong category shows up, and the rules become personal data instead of being compiled into the app.

**Depends on:** `docs/functions/profile-spec.md` (implemented; the scripts and the account types are settings tied to the profile).

**Open question:** decide in the feature doc how the scripts are sandboxed (no file or network access, time and memory limits), what import does when a script fails, how versions are stored for revert (reuse the docs approach or a separate history), what the Lua contract is (does Go read the CSV and pass rows, or does the script get the raw file), how the agent tests a script on a sample file before saving it, whether merchant recognition (`RecognizeMerchant`) and transaction type rules move to Lua too, and whether category rules are one script per user or per account type.
