# FistBump Database Schema

SQLite, accessed from Go through `modernc.org/sqlite` (pure Go, no cgo). The authoritative DDL is `backend/internal/db/migrations/001_init.sql`, embedded with `go:embed`. If this file and the SQL disagree, the SQL wins.

## Conventions

- **Foreign keys** are enforced. `db.Open()` enables them in the DSN (off by default in SQLite).
- **Migrations** run at startup in order and track progress with `PRAGMA user_version`.
- **Timestamps** are UTC ISO 8601 text, `YYYY-MM-DDTHH:MM:SSZ`, set by SQLite defaults. Columns named `*_date` hold user-entered dates as text, and the backend validates their format.
- **JSON columns** are `TEXT` holding a JSON array, guarded by `CHECK (json_valid(...))` and defaulting to `'[]'`. Used for values read and written with the row and never queried individually.
- **Enums** are `TEXT` with a `CHECK (... IN (...))` constraint.
- **Export document version.** `GET /v1/export/full` emits `schema_version: 1` — one JSON document with every user table in dependency order. `POST /v1/import/full` understands version 1 and answers `422` for anything else; future imports migrate forward from this version. API keys are never part of the document.
- **No secrets.** API keys, private calendar addresses, and per-launch bearer tokens stay outside the database. See "API keys and secrets" in [architecture.md](architecture.md).
- **Single user.** One `profile` row in practice. Tables reference `profile_id` so multiple profiles need no schema change.

## Relationships

```mermaid
erDiagram
    profile ||--o{ experiences : has
    profile ||--o{ education : has
    profile ||--o{ resumes : owns
    profile ||--o{ applications : makes
    jobs ||--o{ revisions : "targeted by"
    jobs ||--o{ tailored_resumes : "tailored for"
    jobs ||--o{ applications : "applied to"
    resumes |o--o{ revisions : "base of"
    resumes |o--o{ tailored_resumes : "base of"
    resumes |o--o{ applications : "base of"
    revisions ||--o{ suggestions : contains
    revisions |o--o{ tailored_resumes : produces
    tailored_resumes |o--o{ applications : "used in"
    applications ||--o{ application_events : "logged in"
    applications ||--o{ interview_reflections : "reflected on in"

    profile {
        int id PK
        text full_name
        text email
        text preferred_mode
        int min_desired_pay
        json target_positions
        json clearance_certs
        text summary
        json skills
        json links
    }
    experiences {
        int id PK
        int profile_id FK
        text company_name
        text job_title
        json skills
        int sort_order
    }
    education {
        int id PK
        int profile_id FK
        text institution
        text degree_level
        real gpa
        int sort_order
    }
    resumes {
        int id PK
        int profile_id FK
        text version_label
        text content
    }
    jobs {
        int id PK
        text company_name
        text position_title
        text source
        text external_id
        json req_tech_skills
        json pref_tech_skills
        text searched_at
        text archived_at
        text trashed_at
    }
    revisions {
        int id PK
        int job_id FK
        int base_resume_id FK
        text engine
        text status
    }
    suggestions {
        int id PK
        int revision_id FK
        text section
        int target_id
        text state
    }
    tailored_resumes {
        int id PK
        int job_id FK
        int revision_id FK
        int base_resume_id FK
        text content
        text base_content
    }
    applications {
        int id PK
        int job_id FK
        int profile_id FK
        int tailored_resume_id FK
        text status
        text date_applied
        text rejection_reason
        text rejection_note
        text archived_at
    }
    application_events {
        int id PK
        int application_id FK
        text kind
        text detail
        text batch_id
        text created_at
    }
    career_tracks {
        int id PK
        text name
    interview_reflections {
        int id PK
        int application_id FK
        int event_id
        text event_title
        text event_at
        int rating
        text asked
        text how_it_went
        text study
    }
    settings {
        text key PK
        text value
    }
```

## Delete behavior

| Child | Parent | On parent delete |
|-------|--------|------------------|
| `experiences`, `education`, `resumes` | `profile` | CASCADE |
| `applications` | `profile` | CASCADE |
| `application_events` | `applications` | CASCADE |
| `resumes.track_id` | `career_tracks` | no foreign key (added with ALTER TABLE); deleting a track moves its resumes to track 1 |
| `interview_reflections` | `applications` | CASCADE (`event_id` has no foreign key: calendar plans are not exported) |
| `revisions`, `tailored_resumes` | `jobs` | CASCADE |
| `applications` | `jobs` | **RESTRICT**: a job with an application cannot be deleted |
| `suggestions` | `revisions` | CASCADE |
| `revisions`, `tailored_resumes`, `applications` (`base_resume_id`) | `resumes` | SET NULL |
| `tailored_resumes` (`revision_id`) | `revisions` | SET NULL |
| `bullet_bank` (`experience_id`) | `experiences` | SET NULL |
| `applications` (`tailored_resume_id`) | `tailored_resumes` | SET NULL |

`applications.job_id` RESTRICT keeps tracked jobs out of garbage collection. GC deletes only jobs with no application.

## Tables

### `profile`

The user's identity and job preferences.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | Autoincrement |
| `full_name` | TEXT NOT NULL | |
| `email`, `phone`, `home_location` | TEXT | Optional |
| `target_positions` | JSON array | Titles the user is aiming for. Default `[]` |
| `preferred_mode` | TEXT | `Remote`, `Hybrid`, `On-site`, `Any`, or NULL |
| `min_desired_pay` | INTEGER | Optional minimum pay |
| `clearance_certs` | JSON array | Clearances and certifications. Default `[]` |
| `summary` | TEXT | Professional summary shown at the top of the resume. |
| `skills` | JSON array | General skills not tied to one role, for example a resume's skills list. Counted in matching. Default `[]` |
| `links` | JSON array | Contact links as the user wrote them (for example `linkedin.com/in/you`). Kept from imports, printed on the contact line, never generated. Default `[]` |
| `created_at`, `updated_at` | TEXT | Defaults to now. `updated_at` is maintained by the store layer |

### `experiences`

Work history entries. Together with `education` and `profile`, these form the master resume.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `profile_id` | INTEGER NOT NULL | FK to `profile`, CASCADE |
| `company_name`, `job_title` | TEXT NOT NULL | |
| `start_date`, `end_date` | TEXT | A NULL `end_date` means the role is current |
| `location` | TEXT | |
| `description` | TEXT | Responsibilities |
| `impact` | TEXT | Quantified results |
| `skills` | JSON array | Skills used in this role. This is the source for skill-gap matching. Default `[]` |
| `sort_order` | INTEGER NOT NULL | Display order, default 0 |

### `education`

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `profile_id` | INTEGER NOT NULL | FK to `profile`, CASCADE |
| `institution` | TEXT NOT NULL | |
| `degree_level` | TEXT | For example BS, MS |
| `discipline` | TEXT | Field of study |
| `graduation_date` | TEXT | |
| `gpa` | REAL | |
| `honors`, `details` | TEXT | |
| `sort_order` | INTEGER NOT NULL | Default 0 |

### `resumes`

Saved resume documents used as a base for tailoring. Structured master data lives in `profile`, `experiences`, and `education`. This table holds rendered or imported resume text.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `profile_id` | INTEGER NOT NULL | FK to `profile`, CASCADE |
| `version_label` | TEXT NOT NULL | User-facing name |
| `target_position` | TEXT | Optional |
| `content` | TEXT NOT NULL | Full resume text |
| `created_at`, `updated_at` | TEXT | |

### `jobs`

A job posting, pasted, entered by hand, or imported through a connector.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `company_name`, `position_title` | TEXT NOT NULL | |
| `listing_url` | TEXT | |
| `source` | TEXT NOT NULL | `pasted` (default), `manual`, or `greenhouse` |
| `external_id` | TEXT | The connector's id for the posting. NULL for pasted and manual jobs |
| `board` | TEXT | Greenhouse board token. NULL for pasted and manual jobs |
| `company_url` | TEXT | Direct link to the company (its own job page or site), so a saved job is reachable without Greenhouse. From the posting for Greenhouse jobs; entered by the user for pasted and manual jobs. NULL when unknown. `listing_url` stays the page the job came from |
| `work_mode`, `employment_type`, `location` | TEXT | Free text |
| `pay_min`, `pay_max` | INTEGER | |
| `description` | TEXT | Cleaned text |
| `raw_text` | TEXT | Original input as received |
| `req_tech_skills`, `pref_tech_skills` | JSON array | Required and preferred technical skills |
| `req_soft_skills`, `pref_soft_skills` | JSON array | Required and preferred soft skills |
| `requirements` | JSON array | Requirement statements pulled from the posting |
| `close_date` | TEXT | Application deadline, if known |
| `created_at` | TEXT | First import |
| `searched_at` | TEXT | Refreshed on every re-import. Drives garbage collection |
| `archived_at` | TEXT | When the user archived the job, or NULL. Archive means keep but hide: archived jobs are hidden from lists and pickers, keep their revisions, drafts and applications, and are never removed by garbage collection |
| `trashed_at` | TEXT | When the user moved the job to the Trash, or NULL. Trashed jobs are hidden and can be restored until the app deletes them at its next start, `jobs.trash_days` after they were trashed. A job with an application cannot be trashed |
| `saved_by_rule` | INTEGER NOT NULL, default 0 | Set when a saved search's auto-save rule (item 17) intake created this job, so the list can badge and filter it. From `033_auto_save_rules.sql`, added by `columnMigrations` |

Indexes:
- `idx_jobs_source_external`: unique on `(source, external_id)` where `external_id IS NOT NULL`. A re-imported connector posting updates the existing row instead of duplicating it.
- `idx_jobs_searched_at`: supports the GC query.
- `idx_jobs_archived`: on `archived_at`, for the active and archived lists.

### `revisions`

One suggestion-generating pass for a job.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `job_id` | INTEGER NOT NULL | FK to `jobs`, CASCADE |
| `base_resume_id` | INTEGER | FK to `resumes`, SET NULL |
| `engine` | TEXT NOT NULL | `local`, `remote`, or `rules` (the engine that actually ran) |
| `status` | TEXT NOT NULL | `queued` (default), `running`, `done`, `failed`, `canceled` |
| `error` | TEXT | Set when `failed` |
| `created_at`, `completed_at` | TEXT | `completed_at` is NULL until finished |
| `source` | TEXT NOT NULL, default `'manual'` | The round's origin (item 16): `manual` when the user started it, `auto` when the scheduler queued it from a saved-search run. From `034_revision_source.sql`, added by `columnMigrations`; existing rounds stay `manual` |

### `suggestions`

One proposed change inside a revision.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `revision_id` | INTEGER NOT NULL | FK to `revisions`, CASCADE |
| `section` | TEXT NOT NULL | `summary`, `experience`, `education`, or `skills` |
| `target_id` | INTEGER | Row id within that section, for example an `experiences.id`. NULL for `summary` and `skills`. Not a declared FK because it points at different tables |
| `original_text` | TEXT NOT NULL | Text before the change |
| `proposed_text` | TEXT NOT NULL | What the engine proposed |
| `state` | TEXT NOT NULL | `pending` (default), `accepted`, `rejected`, `edited` |
| `edited_text` | TEXT | The user's version when `state = 'edited'` |
| `reason` | TEXT NOT NULL | A short explanation of the change, written by the engine in the language the round was started with. Empty when a model gave none (migration 004) |
| `engine` | TEXT NOT NULL | `local`, `remote`, or `rules` (default): which engine wrote this suggestion. A model round can include `rules` suggestions that fill targets the model skipped |

Index: `idx_suggestions_revision` on `revision_id`.

Final text for a suggestion: `edited_text` if edited, `proposed_text` if accepted, `original_text` if rejected. Pending suggestions block creation of a tailored resume.

### `bullet_bank`

The master bullet bank (item 96, migration 045): strong resume bullets saved once and reused when tailoring.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `text` | TEXT NOT NULL | One line, at most 400 characters. Unique ignoring case (`bullet_bank_text`) |
| `skills` | TEXT NOT NULL | JSON array of canonical skill names, default `[]` |
| `source` | TEXT NOT NULL | `manual` (default), `resume` or `accepted_suggestion` |
| `experience_id` | INTEGER | FK to `experiences`, SET NULL: the role it came from, kept only while the role exists |
| `uses` | INTEGER NOT NULL | How many times the bullet was inserted into a tailoring round; default 0 |
| `created_at`, `updated_at` | TEXT NOT NULL | RFC 3339 UTC |

Index: `bullet_bank_experience` on `experience_id`. The table is part of the full export, after `experiences`.

### `tailored_resumes`

The reviewed output of a revision.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `job_id` | INTEGER NOT NULL | FK to `jobs`, CASCADE |
| `revision_id` | INTEGER | FK to `revisions`, SET NULL |
| `base_resume_id` | INTEGER | FK to `resumes`, SET NULL |
| `content` | TEXT NOT NULL | Final resume text with decisions applied |
| `base_content` | TEXT | The resume text the revision started from, saved when the tailored resume is built, so the diff view compares against the exact original |
| `created_at` | TEXT | |

Content is stored in full, so deleting the revision or base resume does not affect it.

### `applications`

The tracker table.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER PK | |
| `job_id` | INTEGER NOT NULL | FK to `jobs`, **RESTRICT** |
| `profile_id` | INTEGER NOT NULL | FK to `profile`, CASCADE |
| `base_resume_id` | INTEGER | FK to `resumes`, SET NULL |
| `tailored_resume_id` | INTEGER | FK to `tailored_resumes`, SET NULL |
| `status` | TEXT NOT NULL | Pipeline stage: `Saved` (default), `Applied`, `Interviewing`, `Offered`, `Rejected` |
| `date_applied`, `next_step_date` | TEXT | |
| `exported_pdf_path` | TEXT | Where the user last saved the exported PDF |
| `notes` | TEXT | |
| `rejection_reason` | TEXT | Why it stopped (item 95, migration 044): one id of a fixed taxonomy, enforced by a CHECK: `no_response`, `position_filled`, `not_enough_experience`, `overqualified`, `skills_mismatch`, `location_or_work_mode`, `compensation`, `timing_or_headcount`, `culture_or_fit`, `withdrew`, `other`, `unknown`. NULL until the person says. Only set while `status` is `Rejected`; the API clears it, with an activity-log entry, when the status moves away |
| `rejection_note` | TEXT | The person's own words about the rejection, at most 1000 bytes (CHECK). Same lifetime as `rejection_reason`. Its text is never written to the activity log |
| `archived_at` | TEXT | When the user archived the application, or NULL. Archiving does not change `status`, so a restored application returns to its stage |
| `created_at`, `updated_at` | TEXT | |

Indexes: `idx_applications_status`, and `idx_applications_job`, which is unique so a job has at most one application.

### `settings`

Key-value store for non-secret preferences. `store/settings.go` returns defaults for missing keys, and `001_init.sql` seeds these with `INSERT OR IGNORE`.

| Key | Default | Meaning |
|-----|---------|---------|
| `ai.mode` | `auto` | Provider selection: auto, local, remote, or rules |
| `ai.selected_model` | empty | Catalog id of the chosen local model |
| `ai.idle_minutes` | `5` | Minutes of inactivity before `llama-server` is stopped. Minimum 1 |
| `jobs.retention_days` | `30` | Jobs not seen for this long are eligible for GC. Minimum 1, since 0 would make every untracked job eligible |
| `jobs.trash_days` | `7` | Days a trashed job can be restored before the app deletes it at its next start. Minimum 1 |
| `ai.remote.base_url` | empty | Remote engine endpoint. Not seeded by `001_init.sql`. The store returns this default when the row is absent |
| `ai.remote.model` | empty | Remote model name. Not seeded. Same default behavior |
| `connectors.greenhouse.boards` | `[]` | JSON array of custom Greenhouse board tokens |
| `connectors.greenhouse.categories` | `[]` | JSON array of curated category ids for the industries the user is open to (`[]` means all). Pre-selected as the industry filter in job search; the backend does not apply it on its own. Not seeded by `001_init.sql`. The store returns this default when the row is absent |
| `search.semantic_boost` | `off` | `on` or `off`. When on, searches with an installed embedding model carry a local semantic signal: each result is scored against the query, a relevance page is re-ordered by the published blend, and discovery recalls catalog listings through the FTS5 index. Off is the default and the ranking is byte-identical to the deterministic one |
| `search.embedding_model` | empty | Catalog id of the embedding model semantic search uses when more than one is downloaded. Must name an embedding model that is installed on this computer, else `422`. Empty means automatic: the first catalog embedding model installed here. Deleting the chosen model clears it |

All values are stored as text, so booleans are `'true'` and `'false'` and arrays are JSON strings.

UI preferences and window state are not in this table. UI preferences live in browser `localStorage`, and window geometry is persisted by `tauri-plugin-window-state` before the backend starts.

### `embedding_cache`

Embedding vectors for semantic search, from `030_embedding_cache.sql`. Keyed by the hash of the exact text embedded and the model that produced it, so a model change never mixes vectors and re-fetches reuse them. Created with the other cache migrations and repaired on every open.

| Column | Type | Notes |
|--------|------|-------|
| `content_hash` | TEXT | Hash of the exact text that was embedded (title, description, or resume section). Part of the primary key |
| `model_id` | TEXT | Catalog id of the embedding model that produced the vector. Part of the primary key |
| `dim` | INTEGER | Vector length, must be positive |
| `vector` | BLOB | `dim` float32 values, little-endian |
| `created_at` | TEXT | When the vector was stored or replaced |

Primary key: `(content_hash, model_id)`. Storage cleanup of `cache` deletes every row and counts the bytes toward the freed total.

### `listing_index`

FTS5 index over recently imported catalog listings, from `031_listing_index.sql`. Derived data for the opt-in semantic search boost (`search.semantic_boost`): a discovery search with the boost on rebuilds it from `catalog_listings` when the catalog changed since the last sync, then recalls up to 40 listings by BM25 over title, company and location. Only listings imported within the last 7 days are kept, so the table stays small on its own; no cleanup row is needed.

| Column | Type | Notes |
|--------|------|-------|
| `title`, `company`, `location`, `listing_url` | TEXT | Indexed, porter-stemmed; the words a search matches |
| `work_mode`, `listing_id`, `imported_at` | TEXT | UNINDEXED attributes carried for the hard gates and joining back to `catalog_listings` |

`listing_index_sync` holds one row (`id = 1`) with the catalog's row count and highest id at the last rebuild, so a search only pays for a rebuild when the catalog actually changed. Created with the other cache migrations and repaired on every open.

### `search_shortlist`

Postings a saved search schedule's shortlist rule added, from `006_saved_searches.sql`. The `matched_by` column (`032_shortlist_matched_by.sql`, added by `columnMigrations`, which runs it only when the column is missing) names the score the posting passed with: the posting's value for the rule threshold it cleared with the smallest margin, like `fit:80` or `semantic:76`. Empty when the rule had no numeric threshold, and for entries saved before the column existed. The rule itself gained `minimum_semantic_fit` (0 to 100, like `minimum_fit`) and a server-owned `version` bumped on every save, so a rule edit is visible rather than silent.

### Auto-save rule columns (item 17)

Saved searches themselves live in `saved_searches` (`006_saved_searches.sql`), their schedules in `saved_search_schedules` (`018_saved_search_schedules.sql`), and their run rows in `saved_search_runs` (`021_saved_search_runs.sql`). Migration `033_auto_save_rules.sql` adds three columns in one transaction — `saved_searches.rules_json` (TEXT, default `{}`), `saved_search_runs.saved_count` (INTEGER, default 0), and `jobs.saved_by_rule` (INTEGER, default 0). `columnMigrations` registers all three, so if any one is missing the whole file re-runs.

`rules_json` holds the search's auto-save rule `{ "auto_save": bool, "min_fit": int (0–100), "max_missing": int (0–50) }`; `{}` means no rule. When a run intake postings, it counts them in `saved_count`, and the jobs it created carry `saved_by_rule = 1` so the list badges and filters them. Intake reuses the connector dedupe (`source`, `board`, `external_id`), so a job is never intake twice.

### `search_seen`

Item 24, cross-search dedupe awareness, from `036_search_seen.sql`. One row per (saved search, posting key) a finished check has seen: every scheduled or on-demand run upserts the keys it found, keeping the first sighting's timestamp and moving `last_seen_at` on later ones. The search surfaces read it back to say "seen in N searches" and to hide postings a search already showed. The key is `source/board/external_id` — the shape saved searches already keep in `seen_keys_json` — or the posting's canonical identity when all three are absent.

| Column | Type | Notes |
|--------|------|-------|
| `search_id` | INTEGER | NOT NULL, references `saved_searches(id)` with `ON DELETE CASCADE` |
| `posting_key` | TEXT | NOT NULL; part of the primary key, and indexed on its own for the cross-search question |
| `first_seen_at`, `last_seen_at` | TEXT | UTC stamps, second precision |

Primary key: `(search_id, posting_key)`. Deleting a saved search cascades its rows away; the storage cleanup also runs a sweep that removes any orphan an older database may have left.

### `search_feedback`

Item 45, explicit relevance feedback, from `046_search_feedback.sql`. One row per listing the person voted on in a search: `polarity` is 1 (more like this) or -1 (fewer), and `posting_key` is the listing's stable identity — the same `source/board/external_id` shape `search_seen` uses — so the same listing keeps its vote across searches and launches. The next relevance search reads the votes before ranking: a voted-up listing moves ahead of the rest, a voted-down one behind, and everything else keeps its ranked order. A vote never removes a listing; clearing a vote deletes the row so it ranks as if never answered. Saying it again replaces the earlier answer. The table is read and written only locally — no vote is ever sent to a provider.

| Column | Type | Notes |
|--------|------|-------|
| `posting_key` | TEXT | NOT NULL, the primary key; at most 200 characters |
| `polarity` | INTEGER | NOT NULL, checked to be 1 or -1 |
| `updated_at` | TEXT | UTC stamp, second precision; moved when the vote is replaced |
### `posting_lifecycle`

Item 68, posting lifecycle signals, from `042_posting_lifecycle.sql`. One row per posting key (the `search_seen` key) recording what every search that returned the posting has observed. Live searches and saved-search checks upsert a sighting for each posting they return; a complete saved-search check (no errors, not rate-limited, not partial, no further page, same keywords, work mode and companies as the check before) marks the postings its previous check had and it no longer returns as vanished. Nothing is fetched for it. The migration seeds rows from `search_seen` (earliest first sighting, latest last sighting per key) so postings searches have been seeing for months keep their age.

| Column | Type | Notes |
|--------|------|-------|
| `posting_key` | TEXT | Primary key |
| `role_key` | TEXT | NOT NULL, default `''`; `lower(company\|title\|location)` with spaces collapsed, `''` when company or title is unknown. Partial index where not empty; spots the same role under a new ID |
| `first_seen_at`, `last_seen_at` | TEXT | UTC stamps, second precision. A repost under a new ID inherits the role's earliest `first_seen_at` |
| `content_hash` | TEXT | NOT NULL, default `''`; SHA-256 of the parsed requirement lines and required/preferred tech skills, `''` when the text named none |
| `requirements_changed_at` | TEXT | Nullable; set when a sighting's non-empty hash differs from the stored non-empty hash |
| `reposted_at` | TEXT | Nullable; set when a key is seen again after vanishing or 21+ days unseen, or a new key's role matches a key that vanished or went quiet |
| `repost_count` | INTEGER | NOT NULL, default 0 |
| `vanished_at` | TEXT | Nullable; set by a complete check that no longer returns the posting (only if no search saw it after that check began), cleared by any later sighting |

Storage cleanup deletes rows no search has seen for a year.

### Personal intelligence (`intel_signals`, `intel_skills`, `intel_preferences`, `intel_mutes`, `intel_wins`, `intel_meta`)

From `037_intelligence.sql`. What Fistbump learns about the person's taste and skills. The pure-Go SQLite driver has no whole-file encryption, so each row keeps its content in a `sealed` BLOB: AES-256-GCM, nonce first, written by `internal/secure`. Only ids, kinds and timestamps are readable. The `dedupe` and `key_hash` columns hold keyed HMAC hashes, never the words they stand for.

The key is 32 random bytes. The Tauri host keeps it in the OS keychain (entry `data-key`) and passes it to `fistbump-core` in `FISTBUMP_DATA_KEY`, which the backend removes from its environment at once. When the host passes none (running the core by hand, or no keychain), a key file `intelligence.key` with mode 0600 in the data folder is used instead. If the key no longer opens the stored rows, the routes answer `409 intelligence_locked` and nothing is read or written until the data is forgotten.

| Table | Readable columns | Sealed content |
|-------|------------------|----------------|
| `intel_signals` | `id`, `kind` (`saved`, `applied`, `interviewing`, `offered`, `rejected`, `trashed`, `like`, `dislike`), `dedupe` UNIQUE, `created_at` | job id, a snapshot of the job's traits (title, company, work mode, place, skills, pay), note |
| `intel_skills` | `id`, `key_hash` UNIQUE, `status` (`learning`, `want`, `practiced`), `created_at`, `updated_at` | name, note, the day the person started on it, whether they use it at work |
| `intel_preferences` | `id`, `key_hash` UNIQUE, `trait_kind` (`skill`, `company`, `mode`, `place`, `word`), `polarity` (1 or -1), `created_at` | value, note |
| `intel_mutes` | `id`, `key_hash` UNIQUE, `created_at` | the kind and label of a learned trait the person told Intel to ignore (`038_intel_career.sql`) |
| `intel_wins` | `id`, `occurred_on`, `state` (`new`, `used`, `dismissed`: what became of its resume bullet), `created_at` | title, result, tags (`038_intel_career.sql`) |
| `intel_meta` | `key` | `check`: a sentinel that says whether the key still works. `career`: where the person landed, their yearly pay, the day of their last review, and whether to watch the market |

A signal counts for less as it ages (half as much after 120 days, never below a quarter), so taste that moved is picked up. Muted traits are skipped when the model is built; what the person states outright is never muted. Forgetting clears every table above, including the career record. A backup (`POST /v1/intelligence/export`) opens every sealed row and seals the lot again under a key derived from a passphrase (PBKDF2-SHA256, 600,000 rounds, 16-byte salt first), so it restores on another machine; restoring replaces everything in one transaction.

Signals are derived from `jobs` and `applications` when the Intelligence page opens and at startup (before job cleanup, so an old job's lesson outlives the job). A snapshot means deleting a job does not erase what it taught. The setting `intelligence.learning` (`on` or `off`) stops new derived signals; `DELETE /v1/intelligence` empties all four tables. The tables are not part of the full export, because the sealed rows only open under this computer's key.

## Garbage collection

`store/gc.go` removes jobs that no row in `applications` references and that are either:

- in the Trash, with `trashed_at` older than `jobs.trash_days`, or
- neither archived nor trashed, with `searched_at` older than `jobs.retention_days`.

Archived jobs are never collected. Cascades then remove the job's revisions, suggestions, and tailored resumes. `idx_jobs_searched_at` keeps the scan cheap, and the storage cleanup route runs the same logic on demand.

## Mapping to the proposal

| Proposal entity | Tables |
|-----------------|--------|
| Master_Resumes | `profile`, `experiences`, `education`, `resumes` |
| Job_Postings | `jobs` |
| Tailored_Resumes | `revisions`, `suggestions`, `tailored_resumes` |
| Application_Pipeline | `applications` |

### `outbound_log`

Item 69, "What left my machine", from `043_outbound_log.sql`. One row per HTTP request that left this computer, written by `internal/outbound` (the backend's own requests) and by `POST /v1/outbound-log` (the desktop shell's). The file uses `CREATE TABLE IF NOT EXISTS` and is also in `cacheMigrations`, so it runs on every open. The writer keeps the newest 2000 rows. No column ever holds a query string, a body, a header, a key or a token.

| Column | Type | Notes |
|--------|------|-------|
| `id` | INTEGER | primary key, autoincrement; the trim keeps the newest 2000 ids |
| `at` | TEXT | UTC, RFC 3339 with nanoseconds |
| `host` | TEXT | NOT NULL; lower-case host name, no user info or port; indexed |
| `path` | TEXT | path class: at most three plain-word segments, others `:id`, deeper paths `/…` |
| `purpose` | TEXT | e.g. `AI provider`, `Job search: Greenhouse`, `Other` |
| `method` | TEXT | HTTP method |
| `status` | INTEGER | HTTP status, 0 when no answer came |
| `sent`, `received` | INTEGER | body bytes; -1 when not known |
| `failed` | INTEGER | 1 when the request or the response body failed |
