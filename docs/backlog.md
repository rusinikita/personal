# Backlog

List of ideas for future work. Each idea must be turned into a feature document (`docs/functions/{subdomain}-spec.md`) before implementation starts, per the AI-Driven Development Convention.

Each item is headed by the date it was added (DD-MM-YY), not a sequence number — that way removing a done item never forces renumbering the rest. When one item depends on another, reference it by date + title. Items are listed in rough priority order (top = next), not by date.

## 28-11-26 — Files: S3 file storage on Neon Object Storage (enabler)

A repository around `minio-go` for a private bucket in the existing Neon project, so the features that need files (pronunciation audio, document images and PDFs) have somewhere to put bytes. Nothing else: no table, no tools, no web pages — those come with the features that use it.

- **Repository** in `gateways/`: write a file (key, content type, bytes), read a file by key, create a public read link (presigned GET URL with an expiry). Path-style addressing (`BucketLookupPath`), as Neon requires
- **Configuration**: `AWS_ENDPOINT_URL_S3`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_REGION` and a bucket name env var
- **Integration test**: write a file, read it back with the same bytes, create a read link and fetch the same bytes over plain HTTP

Neon Object Storage facts (checked 28-11-26): S3-compatible, path-style only, SigV4, presigned GET/PUT, max 5 GiB per single PUT; credentials from `neon credentials create --scope storage:read --scope storage:write`. Price: 5 GB per project on Free, $0.023/GB-month on paid plans, no per-request charge, egress shared with Postgres. Docs: https://neon.com/docs/storage/overview, pricing: https://neon.com/pricing

Open question: whether the integration test runs against a local MinIO container or a test bucket in Neon.

**Why:** both pronunciation audio and document images/PDFs need file storage; Postgres blobs cost $0.35/GB-month versus $0.023 for object storage, and one shared repository keeps the two features from building storage twice.

## 02-11-26 — Learning: pronunciation audio for words

A play button next to a word on the flashcard / review page, the vocabulary list and the word page, so the user hears how the term is pronounced (mainly Greek; terms of a plan without a language, like Kubernetes, have no audio).

Two ways to do it, to choose in the feature document:

- **Text-to-speech in the browser** (Web Speech API, `speechSynthesis` with `lang="el-GR"`): free, nothing stored, works for any word right away. But it needs client-side JS, an exception to the "no client-side JS" rule for these pages, and the voice depends on the device: macOS/iOS have a Greek voice, other systems may have none or a poor one, so the same word can sound different on phone and laptop.
- **Audio files prepared on the server** with a TTS API (e.g. Google Cloud TTS, Azure, OpenAI): one stable, good voice everywhere, played with a plain `<audio controls>` element, no JS. Costs a paid API, an API key env var, and storage: generate when a word is added or edited (term changed → regenerate), or on the first request and cache it; store in the database or in file storage.

Open questions: which language a plan's terms are in (a `language` field on the plan, which also tells whether audio applies at all); whether to also voice gap sentences and example phrases; what happens when the TTS API is down (the word saves without audio and gets it later).

**Why:** words are learned from text only, so the user doesn't know how a word sounds and memorizes a wrong pronunciation, especially the stress, which Greek marks but which is easy to ignore when reading.

**Use cases:**
- Hear a new word on its first flashcard
- Replay a word in the vocabulary list before speaking practice
- A future "listen and type the word" review mode

**Depends on:** `docs/functions/learning-spec.md` (implemented); 28-11-26 — Files: S3 file storage on Neon Object Storage (if audio files are prepared on the server); related to the word review modes in `docs/functions/learning-spec.md` (a listening mode)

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

- **Storage**: files stored per user (`user_id` scoped like everything else), with name, content type, size and the document / chunk they belong to; the bytes live in the shared S3 file storage (see 28-11-26 — Files). Size and type limits checked before writing
- **MCP tools**: upload a file to a document (base64 or a URL to fetch), list a document's files, read one (an image an agent can look at, a PDF page or page range), delete one. A chunk can reference an attached file by id in its markdown, so `get_doc` shows which pictures go with which task
- **Web UI on the docs pages**: show attached images inline next to the chunk that references them, a list of the document's files with download links, and an upload form (POST form, write-then-redirect, no client-side JS)

Open questions: whether a PDF is stored whole or split into pages; whether to render PDF pages to images on upload (so the agent and the web page can show one page); thumbnails; per-user storage quota; what happens to files when a document or chunk is deleted.

**Why:** the Greek A1 exercise banks lost their pictures in the transfer from PDF — 56 of 755 tasks of «Ελληνικά για σας» are marked `[картинка]` (clocks, maps, the metro scheme, photos to label, crossword grids), and many can't be done without the picture. With files attached to the document, the agent could show the picture (or the original PDF page) with the task, and the source PDFs would live next to the banks instead of only on the laptop.

**Use cases:**
- A bank task marked `[картинка]` shows its picture in chat and on the docs web page, so it can be planned like any other task
- The agent opens the original PDF page of a task to check the layout or a missed reference
- Attaching a photo or scan to any other document (plans, notes)

**Depends on:** `docs/functions/docs-spec.md` (implemented); 28-11-26 — Files: S3 file storage on Neon Object Storage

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

## 01-11-26 — Move the web UI to a PWA

Turn the web pages into an installable Progressive Web App, so they open from the phone's home screen like a native app instead of as a browser tab.

- Web app manifest: name, icons, theme color, `display: standalone`, linked from the shared `webui` shell.
- Service worker: registered from the shell, served from the root path so its scope covers all pages; caches static assets.
- Mobile fit: the shared shell and `webui` components work in standalone mode (safe areas, no browser back button).

**Why:** The web pages are used on the go, for example logging sets during a workout, and reaching them through a browser tab is slower than opening an app. A PWA gives an app-like entry point without building and maintaining a native client.

**Open question:** decide in the feature doc whether the service worker is an accepted exception to the "no client-side JS" rule for web pages, and how much offline support is needed: only caching static assets and an offline page, or also queuing writes such as logged sets.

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
