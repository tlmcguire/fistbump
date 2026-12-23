# FistBump Backend API

Routes exposed by the Go backend (`fistbump-core`). Only the Tauri Rust host calls it. See [architecture.md](architecture.md) for the design and [schema.md](schema.md) for tables.

JSON field names match column names in [schema.md](schema.md). The "DB" column lists the tables each route reads and writes.

## Conventions

**Transport**
- HTTP/1.1 on `127.0.0.1`, random port, JSON bodies (`Content-Type: application/json`) unless noted.
- Every request needs `Authorization: Bearer <token>`. The Tauri host generates the token per launch and passes it to Go in the `FISTBUMP_TOKEN` environment variable. A missing or wrong token returns `401`.
- All routes live under `/v1`.

**Process contract (not HTTP)**
- Flag: `--data-dir <path>`.
- stdout: exactly one line, `PORT=<n>`, once the listener is ready. Nothing else is written to stdout.
- stderr: logs. Request logs never include `Authorization` or request bodies for secret-bearing routes.
- The process exits when stdin closes.

**Other callers.** The command line ([cli.md](cli.md)) is a second front end for the agent routes (`/v1/agent/...`): it reads `.agent-endpoint.json` from the data directory, checks `X-Fistbump-Instance`, and sends a connection token created in Settings. It adds no routes.

**Formats**
- Integer ids. Dates are `YYYY-MM-DD`. Timestamps are RFC 3339 UTC.
- SQL `NULL` is JSON `null`. JSON columns (`skills`, `target_positions`, and others) are JSON arrays.
- Unknown fields in a request body are rejected with `422`. Read-only fields (`id`, `created_at`, `updated_at`, `archived_at`, `trashed_at`, `base_content`) are ignored on write; archive, trash and restore have their own routes.
- List routes return a bare JSON array unless noted.
- Enumerated fields use the exact values allowed by the schema `CHECK` constraints. Other values return `422`.

**Error shape**

```json
{ "error": { "code": "validation_failed", "message": "preferred_mode is not valid", "details": { "field": "preferred_mode" } } }
```

| Status | `code` | Meaning |
|--------|--------|---------|
| 400 | `bad_request` | Malformed JSON or query |
| 401 | `unauthorized` | Missing or wrong bearer token |
| 404 | `not_found` | No such resource |
| 409 | `conflict` | State forbids the action (pending suggestions, job with applications) |
| 422 | `validation_failed` | Well-formed but invalid fields |
| 500 | `internal` | Unexpected error (panic recovery also lands here) |
| 501 | `not_implemented` | The route is planned and registered but not built yet |
| 502 | `upstream_error` | A remote API or connector failed |
| 503 | `ai_unavailable` | The requested engine cannot run (only when the caller forced one) |

AI routes do not fail on a missing model in `auto` mode. They fall back to the `rules` engine and report the engine that ran.

## Shared shapes

```jsonc
// Profile
{ "id": 1, "full_name": "", "email": null, "phone": null, "home_location": null,
  "target_positions": ["Backend Engineer"], "preferred_mode": "Remote|Hybrid|On-site|Any|null",
  "min_desired_pay": null, "clearance_certs": [], "summary": null, "skills": [], "links": [], "created_at": "", "updated_at": "" }

// Experience
{ "id": 1, "profile_id": 1, "company_name": "", "job_title": "", "start_date": "2022-06-01", "end_date": null,
  "location": null, "description": null, "impact": null, "skills": ["go", "sql"], "sort_order": 0 }

// Education
{ "id": 1, "profile_id": 1, "institution": "", "degree_level": null, "discipline": null,
  "graduation_date": null, "gpa": null, "honors": null, "details": null, "sort_order": 0 }

// ResumeVersion (resumes table: a saved resume document)
{ "id": 1, "profile_id": 1, "version_label": "", "target_position": null, "content": "", "created_at": "", "updated_at": "" }

// Job
{ "id": 1, "company_name": "", "position_title": "", "listing_url": null, "source": "pasted|manual|greenhouse",
  "external_id": null, "board": null, "company_url": null, "work_mode": null, "employment_type": null, "location": null, "pay_min": null, "pay_max": null,
  "description": null, "raw_text": null,
  "req_tech_skills": [], "pref_tech_skills": [], "req_soft_skills": [], "pref_soft_skills": [], "requirements": [],
  "close_date": null, "created_at": "", "searched_at": "", "archived_at": null, "trashed_at": null }

// Revision
{ "id": 1, "job_id": 1, "base_resume_id": null, "engine": "local|remote|rules",
  "status": "queued|running|done|failed|canceled", "error": null, "created_at": "", "completed_at": null }

// Suggestion
{ "id": 1, "revision_id": 1, "section": "summary|experience|education|skills", "target_id": null,
  "original_text": "", "proposed_text": "", "reason": "", "state": "pending|accepted|rejected|edited", "edited_text": null }

// TailoredResume
{ "id": 1, "job_id": 1, "revision_id": null, "base_resume_id": null, "content": "", "base_content": "", "created_at": "" }

// Application
{ "id": 1, "job_id": 1, "profile_id": 1, "base_resume_id": null, "tailored_resume_id": null,
  "status": "Saved|Applied|Interviewing|Offered|Rejected", "date_applied": null, "next_step_date": null,
  "exported_pdf_path": null, "notes": null, "archived_at": null, "created_at": "", "updated_at": "" }
```

`archived_at` and `trashed_at` are timestamps or `null`. Archive means keep but hide; it never changes an application's `status`, so restoring returns it to its stage. A trashed job can be restored until `jobs.trash_days` have passed, then the app deletes it the next time it starts.

`target_id` on a suggestion is a row id in the table named by `section` (`experiences.id` or `education.id`). It is `null` for `summary` and `skills`.

## Health

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/health` | none | `{ "status": "ok", "version": "0.1.0", "schema_version": 1 }` | Reads `PRAGMA user_version` |
| `GET /v1/lock` | none | `{ "enabled", "locked" }`. Always reachable, even while locked | none |
| `POST /v1/lock/enable` | `{ "password" }` (6–200 characters) | `200` lock state; the app stays open for this session. `409` if a password is already set | Writes the salted PBKDF2-SHA256 hash to the `settings` row `lock.password_hash`, which `GET/PUT /v1/settings` and the export never show |
| `POST /v1/lock/unlock` | `{ "password" }` | `200` lock state. `403` `wrong_password`; after five misses each further one waits 1 s doubling to 32 s (`429` `too_many_attempts`) | none (memory) |
| `POST /v1/lock/lock` | none | `200` lock state, now locked | none (memory) |
| `POST /v1/lock/change` | `{ "current", "password" }` | `200`. `403` if `current` is wrong, `423` while locked | UPDATE the hash |
| `POST /v1/lock/disable` | `{ "password" }` | `200`, lock off. `403` wrong password, `423` while locked | DELETE the hash |
| `GET /v1/agent/lock` | none (agent connection) | `{ "enabled", "locked" }`. Reachable while locked | none |
| `POST /v1/agent/lock/unlock` | `{ "password" }` (agent connection) | `200` `{ "enabled", "locked", "token", "expires_at" }`. Checks the password through the same path as `/v1/lock/unlock`, so `403` `wrong_password` and `429` `too_many_attempts` and the shared wait apply. With the lock off it is a no-op: no token. The token is `fbu_…`, held in memory only, bound to the connection token that asked, and valid for `lock.auto_minutes` (15 minutes when that is `0`). It never opens the app: the window stays locked. Send it as `X-Fistbump-Unlock` | none (memory) |
| `POST /v1/agent/lock/lock` | none | `204`. Ends the caller's session now | none (memory) |

While the app lock is closed an agent request is admitted only with a live `X-Fistbump-Unlock` token issued to the same connection token. Sessions end when they expire, are revoked, the Lock button is used, the password is changed or removed, or the backend restarts. Neither the password nor a token is logged; the activity log keeps the route and outcome only.

The Tauri host calls this after the port line to confirm readiness.

Job search requests can set `query.radius_miles` to a whole number between 1 and 5,000. In this mode, `query.location` is the center and defaults to the resume profile’s home location. `POST /v1/connectors/location-radius` accepts `{location, radius_miles, locations}` with up to 500 posting locations and returns `{matches: [boolean, ...]}` in request order. Both paths use the bundled [U.S. Census Gazetteer place coordinates](https://www.census.gov/geographies/reference-files/time-series/geo/gazetteer-files.2025.html).

## Resume (`resume.go`)

The master resume is `profile` plus `experiences` plus `education`. One profile exists in practice.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/resume` | none | `{ "profile": Profile \| null, "experiences": [Experience], "education": [Education], "skills": ["go"] }`. `skills` is derived: the de-duplicated union of `profile.skills` and `experiences.skills`. | SELECT `profile`, `experiences` and `education` (each by `sort_order`) |
| `PUT /v1/resume/profile` | Profile fields without read-only fields. Every field may be blank, `full_name` included. | Profile. Creates the row if none exists. | UPSERT `profile`, sets `updated_at` |
| `GET /v1/resume/experiences` | none | `[Experience]` ordered by `sort_order` | SELECT `experiences` |
| `POST /v1/resume/experiences` | Experience without read-only fields or `profile_id`. `company_name` and `job_title` required. A `null` `end_date` means the role is current. | `201` Experience. `sort_order` defaults to the next value. `409` if no profile exists. | INSERT `experiences` |
| `PUT /v1/resume/experiences/{id}` | Experience fields (full replace) | Experience. `404` if missing. | UPDATE `experiences` |
| `DELETE /v1/resume/experiences/{id}` | none | `204` | DELETE `experiences` |
| `GET /v1/resume/health[?job_id=N]` | none | `{ "score": 0-100, "reasons": [{ "code", "message", "points" }], "job_id" }`. Deterministic, no model: contact details, summary, skills, date gaps, tense, bullet length, measurable results, ATS-hostile characters, and with `job_id` the posting's required skills. `score` is 100 minus the sum of `points`; reasons are ordered by points. `422` bad `job_id`, `404` unknown job | SELECT profile, experiences, jobs |
| `GET /v1/resume/education` | none | `[Education]` ordered by `sort_order` | SELECT `education` |
| `POST /v1/resume/education` | Education without read-only fields or `profile_id`. `institution` required. | `201` Education. `409` if no profile exists. | INSERT `education` |
| `PUT /v1/resume/education/{id}` | Education fields (full replace) | Education | UPDATE `education` |
| `DELETE /v1/resume/education/{id}` | none | `204` | DELETE `education` |

`resume.active_track` (item 52, integer, default `1`) is the career track the Resume, Tailor and Library views show. `resume.education_layout` defaults to `consolidate`. Set it to `split` to render each degree on a separate line. This setting applies whenever Fistbump renders the master resume, including previews, exports, and new versions generated from it.
While the app lock is closed, every route except `GET /v1/health` and `/v1/lock*` (agent routes included) answers `423` with error code `locked`. The unlocked state is held in memory, so a restart locks again. The lock stops other people using the app; it does not encrypt the database file. `lock.auto_minutes` (integer, default `0` = never) is the idle time after which the window locks itself.

`resume.education_layout` defaults to `consolidate`. Set it to `split` to render each degree on a separate line. This setting applies whenever Fistbump renders the master resume, including previews, exports, and new versions generated from it.

Dates sent as `YYYY-MM` are stored as `YYYY-MM-01`; blank strings are stored as `null`. A `PUT` to an experience or education entry keeps its `sort_order` unless the body sends one. Reordering is two `PUT`s.

When `POST /v1/connectors/greenhouse/fetch` has no keywords and nothing else to search by (location, industry, boards, company), it uses `profile.target_positions`, else the title of the latest experience (a current role first, then the newest start date). `keywords_used` reports what was searched.

Validation: `end_date` must not precede `start_date`. `gpa` is between 0 and 5. Skills are trimmed, lower-cased for matching, and de-duplicated. Experience `description` and `impact` are the text AI suggestions target.

## Resume import and generation (`resume_import.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `POST /v1/resume/import` | `{ "filename": "cv.pdf", "data_base64": "..." }` or `{ "text": "..." }`, plus `"engine": "rules"` (default) or `"auto"`. PDF, `.txt` and `.md`, at most 5 MB. | `{ "text", "draft": { "profile", "experiences", "education", "skills", "warnings" }, "hidden_text", "size_warnings", "engine", "notice" }`. `hidden_text` is `{ "words", "reasons", "sample" }`, or `null` when nothing was hidden. `size_warnings` is a list, empty unless the file is over 1 MiB or the text is over about four pages; neither blocks the import. `422` for a PDF without a text layer. With `auto`, a model structures the text when one is available; values not found in the text are dropped, and failures fall back to rules with a `notice`. | None (preview) |
| `POST /v1/resume/import/apply` | `{ "draft": {...}, "replace": false, "save_copy"?: { "version_label", "content" } }` | Same as `GET /v1/resume`. Empty draft fields keep current values. `replace` deletes existing experience and education first. `422` names the bad entry with `details.experience_index` or `details.education_index`. | UPSERT `profile`, INSERT `experiences`, `education`, optionally `resumes` |
| `POST /v1/resume/summary` | `{ "engine"?: "auto" }` | `{ "summary", "engine" }`. A draft summary for review; not saved. Rules fallback: latest title, years, top skills. | Reads master tables |
| `GET /v1/resume/preview` | none | `{ "markdown" }` rendered master resume | Reads master tables |
| `POST /v1/resume/export` | `{ "format": "pdf" }`, `"docx"`, `"md"` or `"html"` (`style` optional). `html` is one standalone page with the style's font and accent colour, no scripts and no external loads (item 55) | Raw bytes with `Content-Disposition` | Reads master tables |

## Saved resumes (`resume.go`)

Saved resume documents used as the base for tailoring.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/resumes[?track=N]` | none | `[ResumeVersion]` without `content`, newest first | SELECT `resumes` |
| `GET /v1/career-tracks` | none | `[CareerTrack]` (`id`, `name`, `resume_count`, `tailored_count`, `created_at`), default track first. Item 52 | SELECT `career_tracks` |
| `POST /v1/career-tracks` | `{ "name", "from_master"?: true }` (name 1–60 characters, unique in any case) | `201` CareerTrack. With `from_master` (the default) the current master resume is saved as the track's first version. `409` if the name is taken | INSERT `career_tracks`, `resumes` |
| `PUT /v1/career-tracks/{id}` | `{ "name" }` | `200` CareerTrack. `409` if the name is taken, `404` unknown id | UPDATE `career_tracks` |
| `DELETE /v1/career-tracks/{id}` | none | `204`. The track's resumes move to the default track, and the default becomes active if this one was. `409` for the default track | UPDATE `resumes`, DELETE `career_tracks` |
| `POST /v1/resumes` | `{ "version_label", "target_position"?, "content"?, "from_master"? }`. Either `content` or `"from_master": true` is required. `from_master` renders the master resume to text. | `201` ResumeVersion | Reads master tables when `from_master`. INSERT `resumes`. |
| `GET /v1/resumes/{id}` | none | ResumeVersion with `content` | SELECT `resumes` |
| `GET /v1/resumes/{id}/diff?compare={other_id}` | none | `{ "from": {id, version_label, target_position, created_at}, "to": {…}, "hunks": [{section, heading, status, before, after, words}], "identical": false }` | What changed from the `compare` version to this one, with the Tailor's section and word diff. Read-only. 422 when `compare` is missing or the versions belong to different profiles; 404 for an unknown id |
| `PUT /v1/resumes/{id}` | `{ "version_label"?, "target_position"?, "content"? }` | ResumeVersion | UPDATE `resumes`, sets `updated_at` |
| `DELETE /v1/resumes/{id}` | none | `204`. Revisions, tailored resumes, and applications that referenced it keep their rows with `base_resume_id` set to `null`. | DELETE `resumes` (`ON DELETE SET NULL` on dependents) |
| `GET /v1/resumes/{id}/diff?compare={other_id}` | none | `{ "hunks": [...] }`, the same hunk shape as the tailored-resumes diff: the saved version at `{id}` is the "before" and the one `compare` names the "after". Identical versions come back all-unchanged. `422` when `compare` is missing, non-numeric, equal to `{id}`, or belongs to another profile; `404` when either version is unknown. Read-only and computed in `diff`, never stored. | SELECT `resumes` |

## Jobs (`jobs.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `POST /v1/jobs/parse` | `{ "raw_text": "..." }` | `{ "description": "", "req_tech_skills": [], "pref_tech_skills": [], "req_soft_skills": [], "pref_soft_skills": [], "requirements": [], "inferred": { "company_name", "position_title", "location", "work_mode" }, "hidden_text": { "characters": 3 } }`. `hidden_text` is `null` when the text hid nothing. | None (stateless preview) |
| `POST /v1/jobs` | `{ "company_name", "position_title", "source": "pasted" \| "manual", "raw_text"?, "listing_url"?, "company_url"?, "location"?, "work_mode"?, "employment_type"?, "pay_min"?, "pay_max"?, "close_date"? }`. `raw_text` is required for `pasted`. `company_url` must be an `https` URL, else `422`. A missing `company_name` or `position_title` is taken from the parser's inferred values, else `422`. | `201` Job plus `hidden_text`, as in parse. A pasted job runs `parser` to fill `description`, the four skill lists, and `requirements`; a manual job is stored as given. | INSERT `jobs` |
| `GET /v1/jobs` | Query: `q` (company or title substring), `source`, `archived` (omit to exclude archived jobs, `include`, or `only`), `trashed` (omit to exclude trashed jobs, or `only` for the Trash), `saved_by_rule` (`true`/`false`: only jobs a saved-search auto-save rule intake, or only the rest), `limit`, `offset` | `[Job]` without `raw_text` and `description`, newest `searched_at` first. Each job carries `saved_by_rule`, set when a saved search's auto-save rule intake created it, and `seen_in_searches`/`seen_in_search_names`/`first_seen_at` when saved searches have seen the job's listing (item 24), and `lifecycle` when its board posting carries lifecycle signals (item 68) | SELECT `jobs`, `search_seen`, `posting_lifecycle` |
| `GET /v1/jobs/{id}` | none | Job, with `lifecycle` when its board posting carries lifecycle signals (item 68, see below) | SELECT `jobs`, `posting_lifecycle` |
| `GET /v1/jobs` | Query: `q` (company or title substring), `source`, `archived` (omit to exclude archived jobs, `include`, or `only`), `trashed` (omit to exclude trashed jobs, or `only` for the Trash), `saved_by_rule` (`true`/`false`: only jobs a saved-search auto-save rule intake, or only the rest), `limit`, `offset` | `[Job]` without `raw_text` and `description`, newest `searched_at` first. Each job carries `saved_by_rule`, set when a saved search's auto-save rule intake created it, and `seen_in_searches`/`seen_in_search_names`/`first_seen_at` when saved searches have seen the job's listing (item 24) | SELECT `jobs`, `search_seen` |
| `GET /v1/jobs/{id}` | none | Job, plus `red_flags` (item 66) when the posting shows scam or AI-training-gig signs: `[{ "code", "kind": "scam"\|"gig", "label", "quote" }]`. Computed on read, never stored; a PUT may send it back and it is ignored. | SELECT `jobs` |
| `GET /v1/jobs/{id}/similar` | none | `{ "similar": [{ "id", "company_name", "position_title", "similarity" }] }`. The saved jobs most similar to this one, matched locally from cached embeddings: top 5 by cosine similarity of title+company text, rounded to three places, never the job itself. `503` `ai_unavailable` when no embedding model is installed. | SELECT `jobs`, `embedding_cache`; saved jobs without a vector are embedded in one bounded batch (50). |
| `GET /v1/jobs/{id}/similar-applications` | none | `{ "matches": [{ "application_id", "job_id", "company_name", "position_title", "status", "date_applied", "archived_at" }] }`. The duplicate-application guard (item 72): earlier applications, never the job's own, that look like this job — the same normalized company (case, punctuation and legal suffixes such as Inc/LLC ignored) and the same normalized title (case, punctuation, word order, `Sr.`/`Senior`, `Mgr`/`Manager`, `&`/`and` and parenthetical text such as `(Remote)` ignored). The listing URL is not compared, so a re-posted role under a new link still matches. A different seniority, specialty, level number or company does not match. `Saved` applications are skipped (nothing was sent); archived ones count. Newest first, at most 5; `[]` when none. Purely informational: nothing is ever refused. `404` for an unknown job. No model is used. | SELECT `jobs` JOIN `applications` |
| `GET /v1/jobs/{id}/semantic-related` | none | `{ "related": [{ "section", "score", "excerpt" }] }`. Resume sections related to the posting — profile summary, each experience and education entry, visible custom sections, the skill list — scored locally by cosine similarity between the posting text and each section. Top 3 at or above 0.45, with a short excerpt. `503` `ai_unavailable` without an embedding model, `409` without a profile, and an empty list when the posting has no text. The deterministic skill analysis (`/analyze`) is unaffected: this is an additive view. | SELECT `jobs`, `profile`, `experiences`, `education`; embeds the posting text (namespace `jobdesc`) and the sections (namespace `section`), cached by content hash. |
| `PUT /v1/jobs/{id}` | Any subset of the writable Job fields, including `company_url` (an `https` URL, else `422`). Changing `raw_text` re-runs the parser unless the skill lists are also supplied. | Job | UPDATE `jobs` |
| `DELETE /v1/jobs/{id}` | none | `204`. `409` if an application references the job. | DELETE `jobs`. Cascades to `revisions`, `suggestions`, `tailored_resumes`. `applications.job_id` is `RESTRICT`. |
| `POST /v1/jobs/{id}/analyze` | none | see below | SELECT `jobs`, `profile`, `experiences`. No writes. |
| `POST /v1/cost` | `{ title, location, work_mode, pay_min, pay_max, text }` (all optional) | `{ supported, location, pay, benefits, lifestyle, notes, summary, pay_transparency }`: whether the pay is competitive for the role and place, how good the benefits listed in `text` are, and whether the pay covers living costs there. Works for any posting, saved or not. Pay is read from `text` when `pay_min` and `pay_max` are 0. `pay_transparency` (item 89) is `null` unless the posting's place has a pay-range disclosure law; a hybrid or on-site job is judged by its own place, a remote one by the profile's home location, and an unknown place or a place outside the US gives `null`. When set it is `{ id, jurisdiction, state, city?, citation, effective, employees_min, disclosure, remote, source_name, source_url, basis, pay_listed, as_of, also }`: `effective` is `YYYY-MM-DD` or empty and `employees_min` is 0 when it could not be confirmed from an official page (the app then says to check the official source); `disclosure` is `range` or `range_benefits`; `remote` is `covered` only where the official page says remote roles are covered, otherwise `check`; `basis` is `job` or `home`; `pay_listed` says whether the posting states its pay; `as_of` is the date of the bundled data; `also` names other laws in the same place, most specific first. Information, not legal advice. | SELECT `profile` (home location, minimum desired pay). No writes. Deterministic, offline, from bundled US figures: estimates, not quotes. |
| `POST /v1/jobs/compare` | `{ "job_ids": [id, id, id?] }` — 2 or 3 distinct saved job ids (`422` otherwise; `404` for an unknown id). | `{ "jobs": [{ "job_id", "company_name", "position_title", "location", "work_mode", "employment_type", "pay_min", "pay_max", "pay_mid", "pay", "benefits", "skills", "fresh_at", "stage" }] }` in request order (item 83). `pay` is the market rating from the cost analysis (`verdict`, `diff_percent`, market range; null when the posting lists none), `benefits` the benefits found in the posting text, `skills` the required skills against the master resume (`analyzed`, `fit_percent` — null when the posting names no required technical skills — `required_total`, `have`, `likely`, `missing`; `analyzed` is false with no profile), `fresh_at` when the posting was last seen, `stage` the tracker stage (empty when untracked). | SELECT `jobs`, `profile`, `experiences`, `applications`. No writes. Deterministic and offline; no model is called. The renderer marks the better value per row and never names an overall winner. |
| `POST /v1/cost` | `{ title, location, work_mode, pay_min, pay_max, text }` (all optional) | `{ supported, location, pay, benefits, lifestyle, notes, summary }`: whether the pay is competitive for the role and place, how good the benefits listed in `text` are, and whether the pay covers living costs there. Works for any posting, saved or not. Pay is read from `text` when `pay_min` and `pay_max` are 0. | SELECT `profile` (home location, minimum desired pay). No writes. Deterministic, offline, from bundled US figures: estimates, not quotes. |
| `POST /v1/cost` | `{ title, location, work_mode, pay_min, pay_max, pay_currency?, text }` (all optional) | `{ supported, location, pay, benefits, lifestyle, notes, summary }`: whether the pay is competitive for the role and place, how good the benefits listed in `text` are, and whether the pay covers living costs there. Works for any posting, saved or not. Pay is read from `text` when `pay_min` and `pay_max` are 0. `pay.market_compare` (item 73, the pay-vs-market chip) is `{ percent, direction, label, area, basis, role, level, mid, market_mid, source, updated_at }`: the posted midpoint against the market midpoint for the role and place, as a signed whole percent (negative is below), `direction` `above`, `below` or `at`, a plain `label` such as `12% below market`, the place (`job` location, or `home` for a remote job), and the pay data source and the date of its bundled figures. It is `null`, never a guess, when the posting lists no pay, the role has no market figure, the place is only the national fallback, or `pay_currency` is set to anything but USD (the figures are US market data). The percent always equals `pay.diff_percent`. `pay_currency` is the ISO code a search result carries in `pay_currency`; omit it for dollars. | SELECT `profile` (home location, minimum desired pay). No writes. Deterministic, offline, from bundled US figures: estimates, not quotes. |
| `POST /v1/cost/compare` | `{ "offers": [ { "label"?, "title"?, "location"?, "work_mode"?, "pay_min"?, "pay_max"?, "bonus"?, "annual_equity"?, "deductions"?: { "tax_percent"?, "retirement_percent"?, "insurance_yearly"?, "signing_bonus"? }, "text"? } ] }` — 2 to 5 offers (`422` otherwise). Compensation amounts cannot be negative; deduction percentages must be between 0 and 100 and deduction amounts non-negative (`422`). | `{ "offers": [{ "label", "bonus", "annual_equity", "total_comp", "breakdown", "analysis" }] }`. `total_comp` keeps its shipped meaning (base + bonus + equity). `breakdown` (item 65) is the salary-breakdown Sankey arithmetic: `components` (base — the midpoint of a listed range — plus bonus, equity and one-time signing), `gross`, `deductions` (tax and retirement as percentages of gross rounded to the dollar, plus fixed insurance), `deductions_total`, and `net`, clamped at 0. Nodes with no amount are left out; with no deductions entered, net equals gross and nothing is guessed. | SELECT `profile` (home location, minimum desired pay). No writes. Deterministic, offline: figures are estimates from entered and posted numbers, not tax advice. |
| `POST /v1/jobs/{id}/archive` | `{ "archive_application"?: true }` | Job with `archived_at` set. With `archive_application`, the job's application is archived too. | UPDATE `jobs.archived_at`, optionally `applications.archived_at` |
| `POST /v1/jobs/{id}/unarchive` | none | Job with `archived_at` null. The job's application is restored too, if it is archived. | UPDATE `jobs.archived_at`, `applications.archived_at` |
| `POST /v1/jobs/{id}/trash` | none | Job with `trashed_at` set. `409` with `details.application_id` if an application references the job. | UPDATE `jobs.trashed_at` |
| `POST /v1/jobs/{id}/restore` | none | Job with `trashed_at` null. An archived job returns to the archived list. | UPDATE `jobs.trashed_at` |
| `GET /v1/answers` | none | `[Answer]` (`id`, `question`, `tags`, `body`, `version`, timestamps) at the latest version, most recently changed first. Item 54 | SELECT `answers`, `answer_versions` |
| `GET /v1/answers/match?q=` | none | Up to five answers whose question or tags fit `q`, best first, each with `score` (0.35 or more). `POST /v1/jobs/{id}/drafts` with `kind: "qa"` and `generate: true` uses the top answer's text when its score is 0.6 or more, in any mode, and answers with `engine: "answers"` and `answer_id` | SELECT `answers` |
| `POST /v1/answers` | `{ "question", "tags"?, "body" }` (question 300 chars, body 20,000, 12 tags) | `201` Answer at version 1 | INSERT `answers`, `answer_versions` |
| `GET /v1/answers/{id}` | none | Answer with `versions` (every wording, newest first). `404` unknown id | SELECT |
| `PUT /v1/answers/{id}` | `{ "question", "tags"?, "body" }` | `200` Answer. A body that differs from the latest adds a version; older versions are kept | UPDATE `answers`, INSERT `answer_versions` |
| `DELETE /v1/answers/{id}` | none | `204`; its versions go with it | DELETE `answers` |
| `GET /v1/jobs/{id}/drafts` | none | `[Draft]`, most recently updated first | SELECT `application_drafts` |
| `POST /v1/jobs/{id}/drafts` | `{ "kind", "prompt"?, "content"?, "base_content"?, "instruction"?, "mode"?: "deterministic"\|"ai", "generate"?: true, "tone"?: "brief"\|"warm"\|"formal" }`. `kind` is one of `cover_letter`, `qa`, `interview_prep`, `questions`, `thank_you`, `follow_up`, `withdrawal`. `prompt` defaults per kind ("Cover letter", "Interview prep", "Thank-you note", "Follow-up", "Withdrawal"); Q&A needs one. `tone` shapes the short emails and defaults to `brief`. With `instruction` the draft is refined from `base_content` (or the existing `content`) instead of regenerated. | Draft plus `engine` (`rules`, `local`, or `remote`) when it was generated. `questions` with `mode: "ai"` returns `{ "questions": [...] }` instead. `422` for an unknown kind or tone, a missing Q&A prompt, or a short-email draft over 150 words. `503` when AI mode has no ready model. | INSERT `application_drafts` |
| `PUT /v1/jobs/{id}/drafts/{did}` | Any subset of `prompt`, `content`. Empty content is `422`. | Draft | UPDATE `application_drafts` |
| `DELETE /v1/jobs/{id}/drafts/{did}` | none | `204` | DELETE `application_drafts` |

The three short-email kinds — `thank_you`, `follow_up`, `withdrawal` — are capped at 150 words: output over the cap is rejected, never silently trimmed. They reuse the resume-fact grounding and guard pipeline of cover letters; personal statements come only from the master resume. Follow-up timing language ("about N weeks since I applied") is built only from the job's tracked application's real `date_applied`; with no application, no elapsed-time claim is made.

Pasted and manual jobs always create a new row. Only connector imports upsert, on `(source, external_id)`.

Archive, trash and restore examples:

```jsonc
// POST /v1/jobs/7/archive   { "archive_application": true }
// 200
{ "id": 7, "company_name": "Acme", "position_title": "Data Analyst", "archived_at": "2026-10-10T18:00:00Z", "trashed_at": null, ... }

// POST /v1/jobs/7/trash   (job has an application)
// 409
{ "error": { "code": "conflict", "message": "job has an application", "details": { "application_id": 3 } } }

// GET /v1/jobs?trashed=only
// 200
[{ "id": 9, "company_name": "Globex", "position_title": "Analyst", "trashed_at": "2026-10-08T14:12:00Z", ... }]
```

Analyze compares each job skill list with the master resume's skills. The master skills are `experiences.skills` plus `profile.clearance_certs`. Evidence also searches experience `description` and `impact` text. The analysis is deterministic, never calls an AI engine, and targets under 1.5 s.

The comparison is lenient, because a resume is not a list of every skill a person has. A skill the resume shows under another name matches too: `rest` covers `api`, and a skill whose words are all in another skill's words covers it (`google analytics` covers `analytics`). A soft skill the resume does not name is not missing: resumes rarely list them, so it is reported under `unmentioned` and never counts against the person. The `score` counts the required technical skills only.

```json
{
  "job_id": 1,
  "required": {
    "tech": { "matched": [{ "skill": "go", "experience_ids": [2, 5] }], "missing": ["kubernetes"], "unmentioned": [] },
    "soft": { "matched": [], "missing": [], "unmentioned": ["mentoring"] }
  },
  "preferred": {
    "tech": { "matched": [], "missing": ["terraform"], "unmentioned": [] },
    "soft": { "matched": [], "missing": [], "unmentioned": [] }
  },
  "score": 0.62,
  "duration_ms": 14
}
```

`score` is the fraction of required (tech and soft) skills matched.

## Companies (`company.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/companies/{name}/overview` | none | `{ "company", "site", "sources", "boards", "possible_matches", "history": { "jobs", "applications" }, "dossier": { "applications", "reflections", "watched", "summary" } }`. Everything Fistbump knows about one company: the user's saved jobs (trashed excluded, archived kept) and applications (archived kept), matched by exact case-insensitive company name; the boards known for it from the public catalog and the user's watchlist, plus the boards their saved jobs came from (`saved` marks those); the company site and ATS sources gathered from those jobs. When no board matches exactly, `possible_matches` offers up to 10 close catalog names instead of guessing. Open roles are not fetched here — the drawer runs the existing search route with `company` set, so live fetching stays user-initiated. `dossier` (item 50) is the local "what Fistbump knows" view: every application with its stage, notes and stage moves (`moves`, oldest first), the interview reflections for the company (item 49), whether a watchlist board belongs to it, and a count summary. `422` on an empty or over-long name. | SELECT `jobs`, `applications`, `application_events`, `interview_reflections` |

The company drawer is the renderer's slide-over for this route: identity (logo, site, sources), known boards, the user's own history with stages, and a **Find open roles** button that runs the search pipeline with the company set, so fit, rating and rate-limit handling stay exactly as everywhere else. A company name opens it from search results, saved jobs and tracker rows.

## Revisions (`revisions.go`)

A revision is one suggestion-generating pass for a job.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `POST /v1/revisions` | `{ "job_id": 1, "base_resume_id"?: 1, "engine": "auto", "language"?: "en" }`. `engine` is `auto`, `local`, `remote`, or `rules`; when omitted, the `ai.mode` setting is used (`auto` by default). `language` is `en`, `es`, `fr` or `de` (anything else is `en`) and is the language of each suggestion's `reason`; the suggested resume text stays in the resume's own language. | `202` Revision with `status: "queued"`. `engine` holds the first engine that will be tried, and is updated to the engine that wrote the suggestions when the round ends. `409` if there is no profile, `404` for an unknown job, `422` for an unknown `engine` or `base_resume_id`, `503 ai_unavailable` if a forced engine cannot run. | INSERT `revisions`. Suggestions are INSERTed as the engine produces them. |
| `POST /v1/revisions/queue` | `{ "job_ids": [1, 2], "engine"?: "auto" }` (1 to 50 ids). Enqueues one round per job — the same one-at-a-time rule as a single round. Jobs that already have a queued or running round, unknown jobs, and repeats inside one request are skipped, not errors. `engine` works as above. | `202` `{ "queued": [Revision], "skipped": [job ids] }`. Every queued revision carries `source: "manual"`. `409` if there is no profile, `422` for an unknown engine or an empty list, `503` if no engine is ready. | INSERT `revisions`. The scheduler uses the same path for rule-intaked jobs above `automation.auto_tailor_min_fit`, with `source: "auto"`. |
| `GET /v1/revisions` | Query: `job_id` | `[Revision]` newest first | SELECT `revisions` |
| `GET /v1/revisions/{id}` | none | Revision plus `"suggestions": [Suggestion]` | SELECT `revisions`, `suggestions` |
| `POST /v1/revisions/{id}/cancel` | none | Revision with `status: "canceled"`. `409` unless `queued` or `running`. | UPDATE `revisions` (`status`, `completed_at`) |
| `DELETE /v1/revisions/{id}` | none | `204`. Tailored resumes built from it keep their rows with `revision_id` set to `null`. | DELETE `revisions` (cascades to `suggestions`) |
| `POST /v1/revisions/{id}/suggestions/{sid}/accept` | none | Suggestion with `state: "accepted"` | UPDATE `suggestions.state` |
| `POST /v1/revisions/{id}/suggestions/{sid}/reject` | none | Suggestion with `state: "rejected"` | UPDATE `suggestions.state` |
| `POST /v1/revisions/{id}/suggestions/{sid}/edit` | `{ "edited_text": "..." }` (non-empty) | Suggestion with `state: "edited"` | UPDATE `suggestions.edited_text`, `state` |

Generation runs in the background. The UI polls `GET /v1/revisions/{id}` until `status` is `done`, `failed`, or `canceled`. In `auto` mode, if the chosen engine errors mid-run, the backend retries with the next engine and updates `revisions.engine` to the engine that produced the suggestions. A `failed` revision has `error` set. Each suggestion has `section` and `target_id` pointing at its source text, with `original_text` copied from it. The prompt contains only master resume text and the job text. Every revision carries `source`: `"manual"` for rounds the user started, `"auto"` for rounds the scheduler queued from a saved-search run. The queue only pre-runs generation — suggestions always wait for a human decision.

## Master bullet bank (`bullets.go`)

Strong resume bullets saved once, with the skills they show, and offered again when tailoring (item 96). Suggesting is deterministic skill matching through the skill dictionary; no model is called and nothing leaves the computer.

A Bullet is `{ "id", "text", "skills": [string], "source": "manual" | "resume" | "accepted_suggestion", "experience_id": int | null, "uses": int, "created_at", "updated_at" }`. `text` is one line of at most 400 characters (a leading list marker and extra spacing are dropped) and is unique ignoring case. `skills` holds canonical skill names, at most 12.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/bullets` | Query: `skill` (a bullet that lists it under any spelling: `js` finds `javascript`), `q` (case-insensitive part of the text). Both optional. | `[Bullet]`, most recently changed first | SELECT `bullet_bank` |
| `POST /v1/bullets` | `{ "text", "skills"?, "source"?: "manual", "experience_id"? }`. When `skills` is omitted the dictionary reads them out of `text`; an empty list stays empty. | `201` Bullet. `422` for blank or over-long text, an unknown `source`, more than 12 skills, or an `experience_id` that is not a role. `409` when the same text is already in the bank. | INSERT `bullet_bank` |
| `PUT /v1/bullets/{id}` | `{ "text", "skills"? }`; `source`, role and `uses` are kept | Bullet. `404`, `422`, `409` (the new text is another bullet's) | UPDATE `bullet_bank` |
| `DELETE /v1/bullets/{id}` | none | `204`, `404` | DELETE `bullet_bank` |
| `POST /v1/bullets/skills` | `{ "text" }` | `{ "skills": [string] }`: the skills the dictionary finds in the text, to pre-fill the capture form. | none |
| `POST /v1/bullets/suggest` | `{ "job_id" }` | `[BulletMatch]`, at most 10, best first. A BulletMatch is a Bullet plus `score`, `why` (the job's skills it speaks to, as the job spells them), `gaps` (those among them the master resume has no evidence for) and `on_resume` (the bullet is already in a role's text). `[]` for an empty bank or a job that lists no skills. `404` for an unknown job. | SELECT `bullet_bank`, `jobs`, master resume tables. No writes. |
| `POST /v1/bullets/{id}/insert` | `{ "revision_id", "experience_id" }` | `201` Suggestion: a `pending` change to that role's text in the revision, with `engine: "rules"` and a `reason` that starts "From your bullet bank". Accept, reject, edit and the tailored resume treat it like any other. `409` when the revision is not `done`, the bullet is already in the role or already suggested for it, the role's text is already rewritten by an undecided change, or the role has no text; `422` for an unknown role; `404` for an unknown bullet or revision. | INSERT `suggestions`, UPDATE `bullet_bank.uses` (+1), together |

**Ranking.** Each skill the job lists counts 3 (required technical), 1.5 (required soft) or 1 (preferred). A bullet earns it in full when its own skill list has that skill, three quarters when one of its skills covers it through the dictionary (`rest` covers `api`), and half when only its text names it. A skill the master resume has no evidence for (missing, likely, or matched with no role showing it) counts half again as much. Ties break by more skills matched, then the older bullet, so the order never changes between calls.

## Tailored resumes (`tailored.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `POST /v1/tailored-resumes` | `{ "revision_id": 1 }` | `201` TailoredResume plus `"warnings": [string]`, one per change whose text was not found in the base (empty when all applied). `409 conflict` with `details.pending` (count) if any suggestion is `pending`, or if the revision is not `done`. | Reads `revisions`, `suggestions`, `resumes` (or master tables). INSERT `tailored_resumes` with `job_id` and `base_resume_id` copied from the revision, and `base_content` set to the resume text the revision started from. |
| `GET /v1/tailored-resumes` | Query: `job_id` | `[TailoredResume]` without `content` and `base_content` | SELECT `tailored_resumes` |
| `GET /v1/tailored-resumes/{id}` | none | TailoredResume | SELECT `tailored_resumes` |
| `GET /v1/tailored-resumes/{id}/diff` | none | `{ "hunks": [{ "section", "heading", "target_id", "status": "unchanged\|changed\|added\|removed", "before", "after", "words": [{ "op": "eq\|add\|del", "text" }] }] }` | SELECT `tailored_resumes`. Compares `base_content` with `content`. Computed in `diff`, not stored. |
| `POST /v1/tailored-resumes/{id}/export` | `{ "format": "pdf" }`, `"docx"`, `"md"` or `"html"` | Raw bytes. `Content-Type: application/pdf`, `text/markdown` or `text/html`, plus `Content-Disposition: attachment; filename="..."`. | SELECT `tailored_resumes`. No writes. |
| `DELETE /v1/tailored-resumes/{id}` | none | `204`. Applications that used it keep their rows with `tailored_resume_id` set to `null`. | DELETE `tailored_resumes` |

Final text per suggestion: `edited_text` if `state` is `edited`, `proposed_text` if `accepted`, `original_text` if `rejected`. The base is the `resumes.content` of the revision's `base_resume_id`, or the rendered master resume when that is `null`. `content` is stored in full.

Export returns bytes. The Tauri host shows the save dialog and writes the file, so Go never accepts a filesystem path from the UI. After saving, the host records the path with `PUT /v1/applications/{id}` (`exported_pdf_path`) when the tailored resume belongs to an application. On PDF failure the response is `500` and the UI offers `md`.

## Applications (`applications.go`)

CSV exports treat formula-like values in company names, positions, and notes as literal spreadsheet text. The calendar export escapes line breaks in imported fields.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/applications` | Query: `status`, `q` (company or title substring), `archived` (omit to exclude archived applications, `include`, or `only`) | `[Application]`, each with `company_name` and `position_title` from the job | SELECT `applications` JOIN `jobs` |
| `POST /v1/applications` | `{ "job_id", "base_resume_id"?, "tailored_resume_id"?, "status"?, "date_applied"?, "next_step_date"?, "notes"? }`. `status` defaults to `Saved`. `profile_id` is set to the current profile. | `201` Application. `422` for an unknown job or resume id. `409` with `details.application_id` if the job is already tracked. | INSERT `applications` |
| `GET /v1/applications/{id}` | none | Application | SELECT `applications` |
| `GET /v1/applications/{id}/events` | none | `[ApplicationEvent]`, oldest first. `404` for an unknown id | SELECT `application_events` |
| `GET /v1/applications/{id}/kit` | none | `application/zip` with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`: one folder (`<Company> - <Role> - Application kit/`) holding `resume.pdf`, `resume.txt`, `cover-letter.txt`, `posting.txt`, `notes.md` and `README.txt`. Built from stored data only (no model call, no network); a part that does not exist is listed in the README instead of failing. `404` for an unknown id; `422` if the text exceeds 8 MB. | SELECT `applications`, `jobs`, `tailored_resumes`, `resumes`, `application_drafts`, `application_events`; INSERT `application_events` (`kit_exported`) |
| `GET /v1/applications/{id}/journey` | none | The application's journey (item 85): `{ application_id, company_name, position_title, status, steps, totals, warnings }`. `steps` are ordered `{ kind, label, at, gap_days, detail?, stage? }`: `kind` is `saved`, `applied`, `interviewing`, `offered` or `rejected` for the first arrival into a stage, `status` for any later move (label "Moved to X" or "Moved back to X"), or `note`, `next_step`, `resume_attached`, `pdf_exported`, `archived`, `restored`. `at` is a UTC stamp (the applied step uses the person's own `date_applied` at 00:00:00Z, with `detail` "Recorded <day>" when it was logged on another day). `gap_days` is whole UTC calendar days since the previous step (0 for the first and for a step dated before the save). The saved step is always first; the rest are in time order. `totals`: `total_days`, `days_to_first_response` (applied to first Interviewing or Offered, same meaning as `time_to_response`; null when unknown), `days_in_stage` (per stage, summed over visits; the open stage runs to now or the archive time; Rejected never counts) and `days_since_last_step` (0 once archived). `warnings` name what could not be placed, e.g. an Applied status with no date. Deterministic; emails and drafts are not logged, so they are not steps. `404` for an unknown id | SELECT `applications`, `application_events` |
| `POST /v1/applications/email-suggestion` | `{ "email": "<raw .eml text>" }` | `{ "subject", "from", "signal", "status", "needs_review", "evidence", "candidates" }`. Item 48. Read-only: classifies a recruiter reply by matching phrases (no model, no network). `signal` is `interview`, `offer`, `rejection`, `update`, `mixed` or `unclear`; `status` is the proposed stage and is empty unless exactly one clear signal was found (`mixed` and `unclear` set `needs_review`); `evidence` lists the matched phrases; `candidates` are the active applications whose company is named in the email. `422` if the email cannot be read | none |
| `POST /v1/applications/{id}/email-stage` | `{ "status", "evidence"?: [string], "subject"?: string }` | `200` Application. Applies a suggestion the user accepted: moves the stage, writes the usual `status` event (`Old → New`) and an `email_suggestion` event holding the subject and matched phrases. `422` for an unknown stage, `404` unknown id | UPDATE `applications`, INSERT `application_events` |
| `GET /v1/applications/{id}/reflections` | none | `[Reflection]`, newest interview first. `404` for an unknown application | SELECT `interview_reflections` |
| `POST /v1/applications/{id}/reflections` | `{ "event_id", "rating"?: 0–5, "asked"?, "how_it_went"?, "study"? }` (each text up to 4000 characters; at least a rating or one note). The event must be an `interview` planned for this application's job. | `201` Reflection (the event's title and start are copied in). `422` for a bad rating, an empty note, or an event that is not this job's interview. `409` if that interview already has a reflection | INSERT `interview_reflections` |
| `PUT /v1/reflections/{id}` | `{ "rating"?, "asked"?, "how_it_went"?, "study"? }`; the interview cannot change | `200` Reflection. `404` unknown id | UPDATE `interview_reflections` |
| `DELETE /v1/reflections/{id}` | none | `204`. `404` unknown id | DELETE `interview_reflections` |
| `POST /v1/applications/import` | `{ "csv"?, "rows"?, "dry_run"?: true, "include_duplicates"?: true }`. CSV (header names case and punctuation insensitive, BOM stripped, a semicolon separator detected) or a JSON array of row objects; columns company, title, status, date_applied, next_step_date, notes, listing_url. At most 1 MiB and 2,000 rows. | With `dry_run`: `{ counts, rows, note, cap }`, each row with a `state` of `ok`, `duplicate` or `invalid` plus a reason and warnings; nothing is written. Otherwise one transaction commits the good rows: `{ imported, duplicates_skipped, invalid_skipped, warnings }`. `409` without a master resume. | INSERT `jobs` (stub) + `applications` |
| `GET /v1/applications/stats` | Query: `archived` (same values as `GET /v1/applications`) | Stats object: `total`, `by_stage`, `top_missing_skills`, `timeline`, `by_role`, `time_to_response`, `time_in_stage`, `by_rejection_reason` | SELECT `applications` JOIN `jobs`, `application_events` |
| `PUT /v1/applications/{id}` | Any subset of `status`, `date_applied`, `next_step_date`, `notes`, `base_resume_id`, `tailored_resume_id`, `exported_pdf_path`, `rejection_reason`, `rejection_note` | Application. Setting `status` to `Applied` with no `date_applied` sets today's date. `rejection_reason` and `rejection_note` are accepted only while the resulting `status` is `Rejected` (see below). | UPDATE `applications`, sets `updated_at` |
| `GET /v1/applications/stats` | Query: `archived` (same values as `GET /v1/applications`) | Stats object: `total`, `by_stage`, `top_missing_skills`, `timeline`, `by_role`, `time_to_response`, `time_in_stage`, `by_source` | SELECT `applications` JOIN `jobs`, `application_events` |
| `POST /v1/calendar/import/preview` | `{ "ics" }`: the text of a `.ics` file, at most 1 MiB and 200 events. | `{ events, warnings, cap }`. Each event: `{ index, event, kind, guess_company, guess_role, match, candidates, already_imported, existing_event_id? }`. `event` is the parsed VEVENT (`uid`, `summary`, `start`, `end`, `all_day`, `floating`, `location`, `description`, `url`, `organizer_name`, `organizer_email`, `cancelled`); `match` and `candidates` are existing applications whose company matches the guess (`application_id`, `job_id`, `company_name`, `position_title`, `status`, `archived`). Nothing is written. `422` for a file that is not a calendar or is over the caps. | SELECT only |
| `POST /v1/calendar/import/apply` | `{ "ics", "decisions": [{ "uid", "action": "match"\|"create"\|"skip", "application_id"?, "company"?, "title"?, "kind"? }] }`. The server re-parses `ics`; a decision names an event by `uid`. | `{ created_events, updated_events, removed_events, created_applications, skipped, application_ids }`. One transaction, validated first. `match` adds the event to that application, `create` makes a job stub (source `manual`) and an application in `Interviewing`, `skip` writes nothing. `409` without a master resume when creating. | INSERT/UPDATE `events`, INSERT `jobs`, `applications`, `application_events` |
| `GET /v1/applications/stats` | Query: `archived` (same values as `GET /v1/applications`) | Stats object: `total`, `by_stage`, `top_missing_skills`, `timeline`, `by_role`, `time_to_response`, `time_in_stage`, `by_speed`, `speed_basis` | SELECT `applications` JOIN `jobs`, `application_events` |
| `GET /v1/applications/stats` | Query: `archived` (same values as `GET /v1/applications`) | Stats object: `total`, `by_stage`, `top_missing_skills`, `timeline`, `by_role`, `time_to_response`, `time_in_stage` | SELECT `applications` JOIN `jobs`, `application_events` |
| `GET /v1/achievements` | none | `[Achievement]` in catalog order: `{ id, title, description, art, earned_at, progress? }`. `earned_at` is the earliest time the stored data supports, or `null`. `progress` is `{ current, target, unit }` (`unit`: `applications` or `applications_week`) on the counting achievements. Computed on every call from saved searches, tailored resumes, drafts, applications and their activity log; nothing is stored or written. | SELECT `saved_searches`, `tailored_resumes`, `application_drafts`, `applications`, `application_events` |
| `GET /v1/applications/goal` | none | `{ "goal": 5, "week": "2026-12-14", "applied": 3, "met": false, "streak": 2, "days": [{ "date": "2026-06-22", "count": 0, "level": 0 }] }` | Reads `goal.weekly_applications` from `settings` and counts applications (archived included) by the Monday (UTC) of `date_applied`. See the note below the table. |
| `GET /v1/applications/stats` | Query: `archived` (same values as `GET /v1/applications`) | Stats object: `total`, `by_stage`, `top_missing_skills`, `timeline`, `by_role`, `by_resume`, `time_to_response`, `time_in_stage` | SELECT `applications` JOIN `jobs`, `application_events` |
| `PUT /v1/applications/{id}` | Any subset of `status`, `date_applied`, `next_step_date`, `notes`, `base_resume_id`, `tailored_resume_id`, `exported_pdf_path` | Application. Setting `status` to `Applied` with no `date_applied` sets today's date. | UPDATE `applications`, sets `updated_at` |
| `DELETE /v1/applications/{id}` | none | `204` | DELETE `applications` |
| `POST /v1/applications/bulk-status` | `{ "ids": [1, 2], "status": "Rejected" }` (1 to 1000 ids) | `[Application]` updated | UPDATE `applications` |
| `POST /v1/applications/{id}/archive` | none | Application with `archived_at` set. `status` is unchanged. | UPDATE `applications.archived_at` |
| `POST /v1/applications/{id}/unarchive` | none | Application with `archived_at` null | UPDATE `applications.archived_at` |
| `POST /v1/applications/bulk-archive` | `{ "ids": [1, 2], "archived": true }` (1 to 1000 ids). `false` restores. | `[Application]` updated | UPDATE `applications.archived_at` |

One job has at most one application; the database enforces it with a unique index.

`GET /v1/achievements` evaluates a fixed catalog (11 milestones: first saved search, first tailored resume, first cover letter, first PDF export, first application sent, the 10th and 25th, five in one week, first follow-up, first interview, first offer) against stored data and returns every one in catalog order. `earned_at` is the earliest time the data supports (an application's sent time is its first move to Applied, Interviewing or Offered in the activity log, or its `date_applied` if that is earlier), never the time of the request, so a deleted application can only lower what is earned. The endpoint reads and never writes; the only stored piece is the `achievements.seen` setting, which the app uses so a toast shows once.
`GET /v1/applications/goal` is the opt-in weekly goal (item 76). `goal` is the setting (`0` = off, in which
case `met` is false and `streak` is 0), `week` is the current week's Monday, `applied` the applications dated
in it, and `met` is `applied >= goal`. `streak` counts consecutive weeks that met the goal, ending this week
when it is met, otherwise last week: a week still in progress never breaks the streak, and the first missed
past week ends it. The current goal is applied to the whole history, so changing it re-evaluates past weeks.
`days` feeds the Home heatmap: one `{date, count, level}` per day from the Monday 25 weeks before the current
week's Monday through today (26 week columns), oldest first, zero-filled. `level` is 0 for no applications, then 1
for one, 2 for two, 3 for three or four, 4 for five or more.

`GET /v1/applications/stats` answers the tracker's analytics. `timeline` buckets applications by the
week (Monday) of `date_applied`, oldest first, through the current week; weeks without applications
are zero-filled, never skipped. Each bucket carries `applied`, `responded` (reached Interviewing or
Offered — the current status or a logged move in the activity log), `response_rate`, and
`rolling_rate`, the mean response rate of the last four weeks that have applications. `by_role`
groups every application by a deterministic keyword bucket of the job title, checked in order:
`engineer` (engineer, engineering, developer, programmer, devops, sre, architect, dev), `designer`
(designer, design, ux, ui), `analyst` (analyst, analytics), otherwise `other`.
`by_resume` (item 67) groups the applications that were sent (an applied date, or a stage past Saved)
by the resume they went out with: `{ "resume_id", "label", "tailored", "applications", "responded",
"response_rate" }`, one row per base resume and whether a tailored copy was sent. `resume_id` is null
and `label` "No resume recorded" when the application names no resume; a resume deleted since keeps its
id with the label "Deleted resume". Largest first. A response is counted the same way as for `timeline`.
`time_to_response` averages the days from `date_applied` to the first logged move into Interviewing
or Offered; applications without a logged transition are excluded rather than guessed.
`time_in_stage` averages how long applications spend in each stage, from the activity log;
applications without a log fall back to `date_applied` and their current stage. Rates round to three
decimals, days to one.

### Why applications stop (item 95)

Every application carries `rejection_reason` and `rejection_note` (both `null` by default), returned by
`GET /v1/applications`, `GET /v1/applications/{id}` and every write. The reason is one id of a fixed
taxonomy: `no_response` (ghosted), `position_filled`, `not_enough_experience`, `overqualified`,
`skills_mismatch`, `location_or_work_mode`, `compensation`, `timing_or_headcount`, `culture_or_fit`,
`withdrew` (the person withdrew), `other` and `unknown` (the person does not know). The note is free
text the person writes, trimmed, at most 1000 bytes; a blank note is stored as `null`.

`PUT /v1/applications/{id}` rules:

- Both fields are accepted only while the resulting `status` is `Rejected`. Sending a non-null value for
  an application that is not Rejected is `422` with `details.field` naming it. A `null` is always fine.
- A `rejection_reason` outside the taxonomy is `422` (`rejection_reason`); a note over 1000 bytes is `422`
  (`rejection_note`).
- When `status` moves away from `Rejected` (by `PUT` or `POST /v1/applications/bulk-status`) both fields are
  cleared in the same transaction. A client that writes a whole row back while it changes the stage is not
  an error: the values are dropped.
- A reason is never required. Moving to `Rejected` leaves both `null`.

Reason changes are written to the activity log as kind `rejection_reason`: `detail` is the new reason id,
`(cleared)` when it is removed, or `note updated` / `note cleared` when only the note changed. The note's
text never goes into the log.

`by_rejection_reason` in `GET /v1/applications/stats` counts the applications whose current `status` is
`Rejected` (and so follows the `archived` query like the rest of the stats):

```jsonc
"by_rejection_reason": {
  "total": 12,
  "reasons": [                       // most common first, ties in taxonomy order; reasons with none are left out
    { "reason": "compensation", "count": 5, "share": 0.417,
      "stopped_after": [             // the same split, within this reason
        { "stage": "after_applying", "count": 2, "share": 0.4 }, { "stage": "after_interview", "count": 3, "share": 0.6 },
        { "stage": "after_offer", "count": 0, "share": 0 },      { "stage": "unknown", "count": 0, "share": 0 } ] },
    { "reason": "unknown", "count": 3, "share": 0.25, "stopped_after": [ /* ... */ ] }
  ],
  "stopped_after": [                 // always the four stages, in this order
    { "stage": "after_applying", "count": 6, "share": 0.5 }, { "stage": "after_interview", "count": 4, "share": 0.333 },
    { "stage": "after_offer", "count": 1, "share": 0.083 },  { "stage": "unknown", "count": 1, "share": 0.083 } ]
}
```

A Rejected application with no reason counts under `unknown`, the same as one where the person chose
"I don't know". `stopped_after` is the furthest stage the activity log shows the application reached
before its last move into Rejected: `after_applying` (Applied), `after_interview` (Interviewing) or
`after_offer` (Offered). It is `unknown` when the log does not say: an import that arrived already
Rejected, an application rejected straight from Saved (it was never applied), or one with no log. Shares
round to three decimals and are of `total` (of the reason's own count inside `reasons[].stopped_after`).
The numbers are counts of the person's own applications, not a prediction; the renderer says nothing
about a leading reason below ten rejections.
`POST /v1/import/linkedin/preview` and `/apply` read the zip a person requests from LinkedIn ("Get a copy of
your data"). The column names are assumptions, matched after lowercasing and dropping punctuation, and a
file is recognized by its columns as well as its name. Job applications are duplicates of a saved job when the
listing URL matches or the company and normalized title match; positions when company, title and start month
match (or either start is missing); education by the master resume's own school and degree rules; skills by
case-insensitive name. Screening answers are kept in the application's notes with email addresses and phone
numbers removed. Dates read as `Jan 2022`, `2022-01-05`, `01/05/2022` (month first, unless the first number
is above 12), `2022`. `Profile.csv` is recognized and nothing is read from it. See
`docs/plans/91-linkedin-export-import.md`.
`by_source` (item 84) groups the saved jobs and the applications by source family, most applications
first: `greenhouse`, `lever`, `ashby`, `workable`, `smartrecruiters`, `recruitee`, `personio`,
`bamboohr`, `icims`, `feeds` (Arbeitnow, Remotive, Himalayas, USAJobs, Adzuna), `catalog`,
`community`, `pasted` (pasted, manual and imported jobs) and `other`. Only the family is reported,
never a board token or company. Each entry has `jobs` (saved, not trashed), `fit_jobs` and `avg_fit`
(the mean required-skill fit in percent, over saved jobs that list at least one required technical
skill; `null` with no resume or no such job), `applied` (applications past Saved, or with a date
applied), `responded` (reached Interviewing or Offered, the same test as `timeline`),
`response_rate`, `offers` (Offered now or by a logged move) and `small_sample`, true under 5
applied. It is computed from local rows with the same analysis the Skills view uses; no model, no
network. Applications follow the `archived` query; jobs are always every saved job.
`by_speed` (item 79) groups applications by whole days from the posting date to `date_applied`:
`bucket` is `0` (same day), `1-3`, `4-7`, `8-14` or `15+`, with `applications`, `responded` (counted
exactly as in `timeline`) and `response_rate`. Only non-empty buckets appear, shortest gap first. The
posting date is the earliest time a saved search first saw the listing (`first_seen_at`), else the
job's `created_at`; connectors' own posted dates are not stored, so they are not a source.
`speed_basis` says what was used: `first_seen` and `job_saved` count the applications placed with
each source, and `excluded` counts those left out for no `date_applied`, no posting date, or an
application dated before the posting (a negative gap is excluded, never clamped).

`POST /v1/applications/import` is the way in for an existing spreadsheet: a Fistbump CSV export
re-imports cleanly, and unknown statuses default to `Saved` with a warning rather than failing the
row. A row without a company or title, or with a date that is not `YYYY-MM-DD`, is invalid and is
never written; duplicates — the same listing URL, or the same company, title and date as an
existing application or an earlier row in the file — are skipped unless `include_duplicates` is
set. Each imported row creates a minimal job stub with source `manual`: the jobs table's source
constraint cannot be extended without an unsafe table rebuild, and nothing reads the source of a
stub. The whole commit is one transaction, so a failure leaves the database untouched.

`POST /v1/calendar/import/preview` and `/apply` bring `.ics` interview invites in (item 77). The
parser reads each VEVENT: line folding, escaped text, all-day dates, UTC, floating and `TZID` times
(an unknown zone name, such as Outlook's, reads as local time and the row says so). The company and
role are guesses from the summary, the description and the organizer's domain; Zoom, Meet, Teams and
scheduling-tool hosts and free-mail domains never count as the company. The person confirms every
row in the review dialog. An applied event becomes a calendar event on that application's job, an
upcoming one also moves a later or empty `next_step_date` forward, and a `calendar` entry is added
to the activity log. The invite's UID is kept as an `[ics-uid: …]` line in the event's notes, so
importing the same UID again updates that event in place and never duplicates it (no schema change);
a re-import marked `STATUS:CANCELLED` removes it.

Every mutation writes to an append-only activity log, `application_events`: `created` on insert;
`status`, `notes`, `resume_attached`, `next_step`, `rejection_reason` and `pdf_exported` on change, each describing the
`status`, `notes`, `resume_attached`, `next_step` and `pdf_exported` on change, `kit_exported` when an application kit is built, each describing the
move (old → new) in `detail`; `archived` and `restored` on archive changes. Bulk operations write one
event per affected application, all sharing a `batch_id` so the timeline can group them. Events are
written server-side inside the same transaction as the change, so the log cannot drift from what
actually happened; no route edits or deletes them, and they cascade with the application.

```jsonc
// GET /v1/applications/3/events
// 200
[
  { "id": 1, "application_id": 3, "kind": "created", "detail": "Saved", "created_at": "2026-10-01T09:00:00Z" },
  { "id": 2, "application_id": 3, "kind": "status", "detail": "Saved → Applied", "created_at": "2026-10-02T09:00:00Z" },
  { "id": 3, "application_id": 3, "kind": "notes", "detail": "Referral from a friend", "created_at": "2026-10-02T09:05:00Z" },
  { "id": 4, "application_id": 3, "kind": "status", "detail": "moved to Applied", "batch_id": "bulk-1728000000000000000", "created_at": "2026-10-03T09:00:00Z" }
]
```

```jsonc
// POST /v1/applications   { "job_id": 7 }   (job already tracked)
// 409
{ "error": { "code": "conflict", "message": "job already has an application", "details": { "application_id": 3 } } }

// POST /v1/applications/3/archive
// 200
{ "id": 3, "job_id": 7, "status": "Interviewing", "archived_at": "2026-10-10T18:00:00Z", ... }

// POST /v1/applications/bulk-archive   { "ids": [3, 4], "archived": false }
// 200
[{ "id": 3, "status": "Interviewing", "archived_at": null, ... }, { "id": 4, "status": "Applied", "archived_at": null, ... }]
```

## Saved searches (`saved_searches.go`, `saved_search_schedule.go`)

A saved search pins a query and optionally a schedule that re-runs it in the background. Its `rules_json` carries the auto-save rule: `{ "auto_save": bool, "min_fit": int, "max_missing": int }`. With the rule on, each run intake new postings whose fit is at or above `min_fit` and that list at most `max_missing` skills they lack; those jobs are marked `saved_by_rule` and counted in the run's `saved_count`. A posting without a fit rating is never intake, and nothing is saved twice: intake reuses the connector dedupe, so a replay matches the rows the first run created. Nothing is tailored, tracked, or exported by a rule — intake only.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/saved-searches` | none | `[SavedSearch]` with `query_json` and `rules_json` | SELECT `saved_searches` |
| `POST /v1/saved-searches` | `{ "name" (1–120 chars), "query" \| "query_json" (valid JSON), "seen_keys"? }` | `201` SavedSearch | INSERT `saved_searches` |
| `PUT /v1/saved-searches/{id}/rules` | `{ "auto_save", "min_fit" (0–100), "max_missing" (0–50) }` | SavedSearch with the stored `rules_json`. `422` outside the ranges, with `details.field` | UPDATE `saved_searches.rules_json` |
| `POST /v1/saved-searches/{id}/mark-seen` | `{ "seen_keys": [...] }` | SavedSearch | UPDATE `saved_searches.seen_keys` |
| `DELETE /v1/saved-searches/{id}` | none | `204` | DELETE search, schedule, runs; its `search_seen` rows cascade away |
| `GET /v1/saved-search-schedules` | none | Schedules, each `{ search_id, interval_hours, next_run_at, last_run_at, running_at?, last_error?, latest_* }` | SELECT `saved_search_schedules` |
| `GET /v1/saved-searches/{id}/schedule` | none | Schedule. The postings in `latest_result` carry `seen_in_searches`, `seen_in_search_names` and `first_seen_at` counting the other saved searches only (item 24), and `lifecycle` when they carry lifecycle signals (item 68) | SELECT `saved_search_schedules`, `search_seen`, `posting_lifecycle` |
| `PUT /v1/saved-searches/{id}/schedule` | `{ "interval_hours" }` | Schedule with the new interval | INSERT/UPDATE schedule |
| `POST /v1/saved-searches/{id}/schedule/run` | none | `202` Schedule. Queues the check; the scheduler runs it one at a time. `409` while schedules are paused | INSERT queue row, wake scheduler |
| `GET /v1/saved-searches/{id}/schedule/history` | none | `[ { finished_at, error?, new_count, changed_count, partial?, shortlisted_count?, saved_count? } ]`, newest first, at most 12 | SELECT `saved_search_runs` |

Shortlist routes (`GET /v1/saved-searches/{id}/shortlist`, `PUT .../shortlist/rule`, `POST .../shortlist/preview`, `PUT .../shortlist/dismiss`) manage the rule that highlights postings a check found beyond the search's own filters.

Every finished check — scheduled or run on demand — records the posting keys it saw in `search_seen` (item 24). The key is `source/board/external_id`, the shape saved searches already keep, or the posting's canonical identity when all three are absent. Search results, the latest result of a saved-search schedule (excluding that search's own sightings) and saved jobs then carry `seen_in_searches`, `seen_in_search_names` and `first_seen_at`, so a posting that turns up in more than one search says "seen in N searches" and names them. The tracking is read-mostly and best-effort: a failure to record or read sightings never fails a search. Deleting a saved search cascades its rows away, and storage cleanup sweeps any orphan left by an older database.

**Posting lifecycle signals (item 68).** Every search — live, scheduled or run on demand — also records a sighting of each posting it returns in `posting_lifecycle` (see schema.md), under the same key, with a hash of the requirements the parser reads from its text. A complete saved-search check (no board errors, not rate-limited, not partial, no `has_more`, and the same `keywords_used`, `work_mode_used` and `companies` as the check before) marks the postings its previous check returned and it no longer does as vanished, unless some search saw them after the check began. Nothing extra is fetched and no model is involved. Search results, the postings in a schedule's `latest_result`, and saved jobs (list and `GET /v1/jobs/{id}`, keyed from `source`/`board`/`external_id`) carry `lifecycle` when any signal applies, and omit it otherwise:

```json
"lifecycle": {
  "signals": ["reposted", "long_live", "requirements_changed", "vanished"],
  "first_seen_at": "2026-08-01T09:00:00Z", "last_seen_at": "2026-12-01T09:00:00Z", "live_days": 122,
  "reposted_at"?: "…", "repost_count"?: 1, "requirements_changed_at"?: "…", "vanished_at"?: "…"
}
```

`signals` lists, in that order, the ones that apply: `reposted` once a posting came back after vanishing or 21+ days unseen, or appeared under a new ID for a company, title and location whose earlier posting vanished or went quiet (the new one then inherits the earlier `first_seen_at`); `long_live` when `live_days` (first to last sighting) is 90 or more and it has not vanished; `requirements_changed` for 30 days after a sighting's requirements hash differed from the last one (rewording the intro or benefits does not count, and a sighting without text never does); `vanished` until any search sees it again. Like item 24's fields this is best-effort: a failure to record or read never fails a search. Storage cleanup deletes lifecycle rows no search has seen for a year.

## Personal intelligence (`intelligence.go`)

What was learned about the person, sealed in the database (see [schema](schema.md)). All routes need the bearer token.

| Route | Does |
|-------|------|
| `GET /v1/intelligence` | Learns from new jobs and applications (unless `intelligence.learning` is `off`), then returns `{learning, signals, stats, likes, dislikes, have, tracked, gaps, preferences, matches, brief, key_source, tailor, muted, drift, passes, timeline, health, digest, career, landing, leverage, wins}`. `stats` holds the totals, 12 weekly buckets, the funnel, work modes, sources, skill demand and automation counts. `matches` are untouched saved jobs ranked 0 to 100 against what was learned, each with its top reasons. |
| `GET /v1/intelligence/brief` | `{brief}`: a short plain-text description of the person, for giving a model context. |
| `PUT /v1/intelligence/learning` | `{enabled}` turns learning on or off. |
| `PUT /v1/intelligence/skills` | `{name, status, note}` adds or updates a skill being learned. `status` is `learning`, `want` or `practiced`. |
| `DELETE /v1/intelligence/skills/{id}` | Stops tracking a skill. |
| `PUT /v1/intelligence/preferences` | `{kind, value, polarity, note}`: a stated like (1) or dislike (-1). It outweighs anything inferred. |
| `DELETE /v1/intelligence/preferences/{id}` | Removes a stated preference. |
| `POST /v1/intelligence/feedback` | `{job_id, polarity, note}`: a like or dislike about one job. Answering again replaces the earlier answer. |
| `PUT /v1/intelligence/mutes` | `{kind, label}`: Intel stops learning from that trait. What was stated outright still counts. |
| `DELETE /v1/intelligence/mutes/{id}` | Lets Intel learn from the trait again. |
| `PUT /v1/intelligence/wins` | `{id?, title, impact?, occurred_on?, tags?}` logs a win at work, or replaces the win with that `id`. |
| `DELETE /v1/intelligence/wins/{id}` | Removes a win. |
| `POST /v1/intelligence/wins/{id}/use` | Adds the win's bullet (`- Title: result`) to the end of the description of the current role on the master resume: the open role at the company in the career record, else the open role that started latest. `409` when no role is open. Does nothing if already used. |
| `POST /v1/intelligence/wins/{id}/dismiss` | Marks the win's bullet as not wanted. |
| `PUT /v1/intelligence/career` | `{landed, company, title, since, pay, last_review, watch, pause_searches?}` saves where the person landed and their yearly pay. `pause_searches: true` also sets `search.schedules_paused` to `on`; nothing is paused otherwise. |
| `GET /v1/intelligence/packet` | Query `since` (a date; blank means the last review, else a year back). `{markdown}`: the wins, skills added and market pay since then. |
| `GET /v1/intelligence/explain/{job_id}` | `{text, score, engine}`: one sentence on why the job rates as it does. A running on-device model may phrase it (`engine: "local"`), seeing only the trait labels; otherwise `rules`. |
| `GET /v1/intelligence/stories/{job_id}` | `{stories}`: logged wins that share skills or title words with the job, best first. |
| `POST /v1/intelligence/export` | `{passphrase}` (8 or more characters). `{data}`: the base64 of a backup sealed under the passphrase. |
| `POST /v1/intelligence/import` | `{passphrase, data}` replaces everything Intel holds with the backup. `422` on a wrong passphrase or a file that is not a backup; nothing changes then. |
| `DELETE /v1/intelligence` | Forgets everything learned. Jobs, applications and the resume are untouched. |

Any of them can answer `409 intelligence_locked` when the stored key no longer opens the rows.

`PUT /v1/saved-searches/{id}` with `{name, query}` changes a saved search's name and criteria and keeps its schedule, rule, history and seen postings.

## Connectors (`connectors.go`)

The only routes that can reach a job site. Job search is always available; there is no setting to turn it on or off. It never searches on its own: the UI calls `fetch` only when the user presses Search, never when job search opens. Requests carry only public board tokens and job ids; keywords and the resume stay on the computer. Imports write `source = 'greenhouse'`, `external_id` (the Greenhouse job id), `listing_url`, `company_name`, `position_title`, `location`, `raw_text`, then run the parser for `description`, the skill lists, and `requirements`.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/connectors` | none | `[{ "id": "greenhouse", "name": "Greenhouse" }]` | None |
| `GET /v1/connectors/greenhouse/link` | Query: `url`, a pasted Greenhouse job link (at most 2048 characters). | One posting: `{ "external_id", "board", "company_name", "position_title", "location", "listing_url", "company_url", "updated_at", "raw_text" }`. `422` when the link is not a Greenhouse job link, or is a company careers page with only `gh_jid`. `404` when the job is closed. `502` when Greenhouse fails. | None |
| `GET /v1/connectors/greenhouse/boards/{board}/jobs/{job_id}` | none | One posting, as above. Serves reloads of a listing the app already knows. `422` for a malformed board token or job id, `404` when the job is closed, `502` when Greenhouse fails. | None |
| `POST /v1/connectors/greenhouse/fetch` | `{ "query": { "keywords": ["data analyst"], "location"?: "Charleston, SC", "locations"?: ["Boston", "NYC"], "work_mode"?: "Any", "categories"?: ["finance"], "boards"?: ["acme"], "company"?: "acme", "limit"?: 20, "offset"?: 0, "sort"?: "relevance", "level"?: "Any", "posted_within"?: 0, "exclude"?: ["sales"], "skills"?: ["rust", "kubernetes"], "skills_scope"?: "required", "pay_min"?: 0, "pay_max"?: 0, "require_pay"?: false, "min_fit"?: 0, "max_missing"?: null, "use_resume"?: true, "use_ratings"?: true, "min_pay_rating"?: "", "min_benefits"?: "", "min_living"?: "", "cached_only"?: false }, "track"?: false }`. `track: true` (the app sets it for the search on screen) lets `GET /v1/connectors/search/progress` report how far that search has got; it changes nothing about the search itself. `cached_only` searches only boards an earlier search listed (from the cache, at any age) and lists none; Home's job matches use it so showing Home never sends a request per board. Every request to Greenhouse spends from one budget shared by the whole backend: it holds 1,000 requests and refills at 8 a second, so a search after a quiet spell goes out at full speed and back-to-back searches slow to the refill rate. While the budget is below 200, a board listed before is served from the cache at any age instead of being asked again. At most 16 requests are open at once across every search, and concurrent requests for the same board or posting are shared. After a `429` the backend sends nothing more to Greenhouse for 30 seconds (or the `Retry-After` it gives, at most 2 minutes): listings come from the cache, other requests fail at once, and a scan for filters or score sorts stops early. The response then has `rate_limited: true`; if every board was limited the answer is `502` with a message saying to wait and try again. `use_ratings` (default true) rates each posting good, fair or bad for pay against the market, benefits and cost of living (see `POST /v1/cost`) and puts `ratings` `{ "pay", "benefits", "living", "benefits_found"?, "left_monthly"? }` on it; a part that cannot be judged is an empty string (benefits the posting does not spell out are never guessed). `min_pay_rating`, `min_benefits` and `min_living` are `""`, `"fair"` or `"good"` and keep only postings rated at least that; an unrated posting does not pass. They read descriptions like a pay filter, and do not apply when `use_ratings` is false. `min_fit` (0 to 100) keeps postings whose required skills the master resume covers at least that much; `max_missing` (0 to 50, or null for any) keeps postings missing at most that many required skills. `use_resume` is false when the user turns the resume off: the postings are then neither rated against it nor ranked by it, `min_fit` and `max_missing` do not apply, and no posting carries a `fit`. Both need a profile (`409` without one), read descriptions the way a pay filter does, and keep a posting that lists no required skills. `keywords` may be empty when `location`, `categories`, `boards`, `company` or `skills` narrows the search. `sort` is `relevance` (default), `newest`, or one of `fit`, `pay`, `benefits`, `living` or `overall` (best first; a posting with no value for that sort goes last). The score sorts read descriptions for at most 300 top matches by relevance and sort those, so `partial` is true when more matched. `fit` needs `use_resume` and the others need `use_ratings` (`422` otherwise). A role posted several times at one company in different places is one result; `duplicates` counts the others. `offset` is a position in the ranked list (at most 5000) and the response gives `has_more` and `next_offset`. `level` is `Intern`, `Entry`, `Mid`, `Senior`, `Lead` or `Any`, read from the title. `posted_within` is days. `exclude` drops titles with any of the words. `skills` (at most 12, each at most 40 characters) lists skills a posting must name to pass: `skills_scope` `required` (the default) keeps only postings naming every one, `any` keeps those naming at least one. Skill-dictionary synonyms count ("js" finds a posting that says "JavaScript"); a token the dictionary does not know matches literally as whole words. Postings naming more of the listed skills rank higher on a relevance search and carry `skills_named`. The filter reads descriptions the way a pay filter does. `pay_min` and `pay_max` are yearly USD and are matched against a range read from the description; postings that list no pay are kept unless `require_pay` is true. Pay listed in another currency is converted to USD with the bundled offline rate table, and a range whose currency cannot be determined is never compared against the range: any pay filter drops it. A pay filter reads descriptions for at most 300 top matches, and `partial` is true when `matched` is a lower bound. `work_mode` is `Remote`, `Hybrid`, `On-site` or `Any` (default). `location` and `locations` name the places to search: a posting passes when its location matches any one of them, and listing `Remote` keeps remote postings that have no city of their own. A comma inside `location` separates places, but a two-letter part stays with the city before it, so `Columbia, SC` is one place and `Columbia, SC, Boston` is two. At most 8 places, each at most 60 characters (`422` beyond that); the radius mode replaces them with the radius center. `limit` defaults to 20, at most 50. `boards` overrides the board set; otherwise every curated board is searched, narrowed by `categories` (a parent includes its subsets) and by `company` (a case-insensitive match on the curated company name). A company that is not curated is tried as a Greenhouse board token ("Acme Corp" gives `acmecorp` and `acme-corp`); if no such board exists the answer is `200` with no postings and an empty `companies`. When a company is named, `companies` lists the ones searched. The body is at most 64 KiB, with at most 10 keywords and 100 boards. Unknown fields are rejected. In phase 2 only request keywords are used; phase 3 adds the profile fallback. | `{ "postings": [{ "external_id", "board", "company_name", "position_title", "location", "listing_url", "company_url", "updated_at", "raw_text", "work_mode", "duplicates", "pay_min", "pay_max", "pay_currency"?, "pay_raw_min"?, "pay_raw_max"?, "pay_rate_date"?, "pay_unknown"?, "score", "title_score", "skill_score", "semantic_score"?, "semantic_why"?, "fit"?, "skills_named"?, "seen_in_searches"?, "seen_in_search_names"?, "first_seen_at"?, "lifecycle"? }], "matched", "companies", "location_matched", "has_more", "next_offset", "partial", "boards_searched", "boards_total", "postings_scanned", "errors": [{ "board", "message" }], "keywords_used", "work_mode_used", "semantic_note"? }`. `raw_text` is filled for every returned posting. `pay_min` and `pay_max` are yearly USD after currency conversion. A posting paying in another currency carries `pay_currency` (its ISO code), `pay_raw_min` and `pay_raw_max` (the figures as written, for display) and `pay_rate_date` (when the rate table was refreshed); a salary whose currency could not be placed carries `pay_unknown` and no figures. With a profile, `fit` is `{ "percent", "matched", "required", "missing": ["skill"] }` for the required skills, and absent when the posting lists none. A board that fails is listed in `errors` and the search still succeeds. With the `search.semantic_boost` setting on and an embedding model installed, each posting also carries `semantic_score` (cosine similarity between the search query and its title, 0 to 1, computed and cached locally) and `semantic_why` (the query words found in the title), and a relevance-sorted page is re-ordered by a fixed blend: 60% of the deterministic score plus 40% of the semantic score. Sorts the user chose (fit, pay, newest, ratings) stand unchanged; the semantic score is shown next to them. When the model is missing or fails, the ranking stays deterministic, the search succeeds, and `semantic_note` explains why. Discovery searches additionally recall up to 40 recently imported catalog listings through an FTS5 index (see schema.md) before ranking. `400` for malformed JSON. `422` for an unknown field, a bad `limit`, `work_mode`, category or board token, nothing to search by, or no boards matching the filters. `502` only when every board failed. | None. Listing snapshots are retained up to 7 days and refreshed daily for stale local boards; descriptions expire after 24 hours. |
| `POST /v1/connectors/greenhouse/fetch` | `{ "query": { "keywords": ["data analyst"], "location"?: "Charleston, SC", "locations"?: ["Boston", "NYC"], "work_mode"?: "Any", "categories"?: ["finance"], "boards"?: ["acme"], "company"?: "acme", "limit"?: 20, "offset"?: 0, "sort"?: "relevance", "level"?: "Any", "posted_within"?: 0, "exclude"?: ["sales"], "skills"?: ["rust", "kubernetes"], "skills_scope"?: "required", "pay_min"?: 0, "pay_max"?: 0, "require_pay"?: false, "min_fit"?: 0, "max_missing"?: null, "use_resume"?: true, "use_ratings"?: true, "min_pay_rating"?: "", "min_benefits"?: "", "min_living"?: "", "cached_only"?: false }, "track"?: false }`. `track: true` (the app sets it for the search on screen) lets `GET /v1/connectors/search/progress` report how far that search has got; it changes nothing about the search itself. `cached_only` searches only boards an earlier search listed (from the cache, at any age) and lists none; Home's job matches use it so showing Home never sends a request per board. Every request to Greenhouse spends from one budget shared by the whole backend: it holds 1,000 requests and refills at 8 a second, so a search after a quiet spell goes out at full speed and back-to-back searches slow to the refill rate. While the budget is below 200, a board listed before is served from the cache at any age instead of being asked again. At most 16 requests are open at once across every search, and concurrent requests for the same board or posting are shared. After a `429` the backend sends nothing more to Greenhouse for 30 seconds (or the `Retry-After` it gives, at most 2 minutes): listings come from the cache, other requests fail at once, and a scan for filters or score sorts stops early. The response then has `rate_limited: true`; if every board was limited the answer is `502` with a message saying to wait and try again. `use_ratings` (default true) rates each posting good, fair or bad for pay against the market, benefits and cost of living (see `POST /v1/cost`) and puts `ratings` `{ "pay", "benefits", "living", "benefits_found"?, "left_monthly"? }` on it; a part that cannot be judged is an empty string (benefits the posting does not spell out are never guessed). `min_pay_rating`, `min_benefits` and `min_living` are `""`, `"fair"` or `"good"` and keep only postings rated at least that; an unrated posting does not pass. They read descriptions like a pay filter, and do not apply when `use_ratings` is false. `min_fit` (0 to 100) keeps postings whose required skills the master resume covers at least that much; `max_missing` (0 to 50, or null for any) keeps postings missing at most that many required skills. `use_resume` is false when the user turns the resume off: the postings are then neither rated against it nor ranked by it, `min_fit` and `max_missing` do not apply, and no posting carries a `fit`. Both need a profile (`409` without one), read descriptions the way a pay filter does, and keep a posting that lists no required skills. `keywords` may be empty when `location`, `categories`, `boards`, `company` or `skills` narrows the search. `sort` is `relevance` (default), `newest`, or one of `fit`, `pay`, `benefits`, `living` or `overall` (best first; a posting with no value for that sort goes last). The score sorts read descriptions for at most 300 top matches by relevance and sort those, so `partial` is true when more matched. `fit` needs `use_resume` and the others need `use_ratings` (`422` otherwise). A role posted several times at one company in different places is one result; `duplicates` counts the others. `offset` is a position in the ranked list (at most 5000) and the response gives `has_more` and `next_offset`. `level` is `Intern`, `Entry`, `Mid`, `Senior`, `Lead` or `Any`, read from the title. `posted_within` is days. `exclude` drops titles with any of the words. `skills` (at most 12, each at most 40 characters) lists skills a posting must name to pass: `skills_scope` `required` (the default) keeps only postings naming every one, `any` keeps those naming at least one. Skill-dictionary synonyms count ("js" finds a posting that says "JavaScript"); a token the dictionary does not know matches literally as whole words. Postings naming more of the listed skills rank higher on a relevance search and carry `skills_named`. The filter reads descriptions the way a pay filter does. `pay_min` and `pay_max` are yearly USD and are matched against a range read from the description; postings that list no pay are kept unless `require_pay` is true. Pay listed in another currency is converted to USD with the bundled offline rate table, and a range whose currency cannot be determined is never compared against the range: any pay filter drops it. A pay filter reads descriptions for at most 300 top matches, and `partial` is true when `matched` is a lower bound. `work_mode` is `Remote`, `Hybrid`, `On-site` or `Any` (default). `location` and `locations` name the places to search: a posting passes when its location matches any one of them, and listing `Remote` keeps remote postings that have no city of their own. A comma inside `location` separates places, but a two-letter part stays with the city before it, so `Columbia, SC` is one place and `Columbia, SC, Boston` is two. At most 8 places, each at most 60 characters (`422` beyond that); the radius mode replaces them with the radius center. `limit` defaults to 20, at most 50. `boards` overrides the board set; otherwise every curated board is searched, narrowed by `categories` (a parent includes its subsets) and by `company` (a case-insensitive match on the curated company name). A company that is not curated is tried as a Greenhouse board token ("Acme Corp" gives `acmecorp` and `acme-corp`); if no such board exists the answer is `200` with no postings and an empty `companies`. When a company is named, `companies` lists the ones searched. The body is at most 64 KiB, with at most 10 keywords and 100 boards. Unknown fields are rejected. In phase 2 only request keywords are used; phase 3 adds the profile fallback. | `{ "postings": [{ "external_id", "board", "company_name", "position_title", "location", "listing_url", "company_url", "updated_at", "raw_text", "work_mode", "duplicates", "pay_min", "pay_max", "pay_currency"?, "pay_raw_min"?, "pay_raw_max"?, "pay_rate_date"?, "pay_unknown"?, "score", "title_score", "skill_score", "semantic_score"?, "semantic_why"?, "fit"?, "skills_named"?, "seen_in_searches"?, "seen_in_search_names"?, "first_seen_at"? }], "matched", "companies", "location_matched", "has_more", "next_offset", "partial", "boards_searched", "boards_total", "postings_scanned", "boards_cached", "offline", "from_cache", "errors": [{ "board", "message", "network"? }], "keywords_used", "work_mode_used", "semantic_note"? }`. `raw_text` is filled for every returned posting. `pay_min` and `pay_max` are yearly USD after currency conversion. A posting paying in another currency carries `pay_currency` (its ISO code), `pay_raw_min` and `pay_raw_max` (the figures as written, for display) and `pay_rate_date` (when the rate table was refreshed); a salary whose currency could not be placed carries `pay_unknown` and no figures. With a profile, `fit` is `{ "percent", "matched", "required", "missing": ["skill"] }` for the required skills, and absent when the posting lists none. A board that fails is listed in `errors` and the search still succeeds. An error carries `network: true` when the board could not be reached at all (a failed name lookup, a refused or unreachable connection, a timeout); an HTTP error answer, a missing board and a rate limit never do. **Offline mode (item 78):** the response has `offline: true` when at least one board was unreachable, every error reported is of that kind, and no board was listed live; it is decided from the errors the search already has, with no probe of its own, and is never set by a rate limit. A Greenhouse board that cannot be reached is served from its saved listing at any age (counted in `boards_cached`, with an error "could not be reached; showing the saved listing"), `from_cache` is how many postings on the page came that way, and when nothing is saved the answer is `200` with no postings and `offline: true` instead of `502`. Both fields are `false`/`0` otherwise. A scheduled saved-search check that finds the search offline keeps the last completed result and records "You appear to be offline…" as its `last_error`. With the `search.semantic_boost` setting on and an embedding model installed, each posting also carries `semantic_score` (cosine similarity between the search query and its title, 0 to 1, computed and cached locally) and `semantic_why` (the query words found in the title), and a relevance-sorted page is re-ordered by a fixed blend: 60% of the deterministic score plus 40% of the semantic score. Sorts the user chose (fit, pay, newest, ratings) stand unchanged; the semantic score is shown next to them. When the model is missing or fails, the ranking stays deterministic, the search succeeds, and `semantic_note` explains why. Discovery searches additionally recall up to 40 recently imported catalog listings through an FTS5 index (see schema.md) before ranking. `400` for malformed JSON. `422` for an unknown field, a bad `limit`, `work_mode`, category or board token, nothing to search by, or no boards matching the filters. `502` only when every board failed. | None. Listing snapshots are retained up to 7 days and refreshed daily for stale local boards; descriptions expire after 24 hours. |
| `POST /v1/connectors/greenhouse/fetch` | `{ "query": { "keywords": ["data analyst"], "location"?: "Charleston, SC", "locations"?: ["Boston", "NYC"], "work_mode"?: "Any", "categories"?: ["finance"], "boards"?: ["acme"], "company"?: "acme", "limit"?: 20, "offset"?: 0, "sort"?: "relevance", "level"?: "Any", "posted_within"?: 0, "exclude"?: ["sales"], "skills"?: ["rust", "kubernetes"], "skills_scope"?: "required", "pay_min"?: 0, "pay_max"?: 0, "require_pay"?: false, "min_fit"?: 0, "max_missing"?: null, "use_resume"?: true, "use_ratings"?: true, "min_pay_rating"?: "", "min_benefits"?: "", "min_living"?: "", "cached_only"?: false }, "track"?: false }`. `track: true` (the app sets it for the search on screen) lets `GET /v1/connectors/search/progress` report how far that search has got; it changes nothing about the search itself. `cached_only` searches only boards an earlier search listed (from the cache, at any age) and lists none; Home's job matches use it so showing Home never sends a request per board. Every request to Greenhouse spends from one budget shared by the whole backend: it holds 1,000 requests and refills at 8 a second, so a search after a quiet spell goes out at full speed and back-to-back searches slow to the refill rate. While the budget is below 200, a board listed before is served from the cache at any age instead of being asked again. At most 16 requests are open at once across every search, and concurrent requests for the same board or posting are shared. After a `429` the backend sends nothing more to Greenhouse for 30 seconds (or the `Retry-After` it gives, at most 2 minutes): listings come from the cache, other requests fail at once, and a scan for filters or score sorts stops early. The response then has `rate_limited: true`; if every board was limited the answer is `502` with a message saying to wait and try again. `use_ratings` (default true) rates each posting good, fair or bad for pay against the market, benefits and cost of living (see `POST /v1/cost`) and puts `ratings` `{ "pay", "benefits", "living", "benefits_found"?, "left_monthly"? }` on it; a part that cannot be judged is an empty string (benefits the posting does not spell out are never guessed). `min_pay_rating`, `min_benefits` and `min_living` are `""`, `"fair"` or `"good"` and keep only postings rated at least that; an unrated posting does not pass. They read descriptions like a pay filter, and do not apply when `use_ratings` is false. `min_fit` (0 to 100) keeps postings whose required skills the master resume covers at least that much; `max_missing` (0 to 50, or null for any) keeps postings missing at most that many required skills. `use_resume` is false when the user turns the resume off: the postings are then neither rated against it nor ranked by it, `min_fit` and `max_missing` do not apply, and no posting carries a `fit`. Both need a profile (`409` without one), read descriptions the way a pay filter does, and keep a posting that lists no required skills. `keywords` may be empty when `location`, `categories`, `boards`, `company` or `skills` narrows the search. `sort` is `relevance` (default), `newest`, or one of `fit`, `pay`, `benefits`, `living` or `overall` (best first; a posting with no value for that sort goes last). The score sorts read descriptions for at most 300 top matches by relevance and sort those, so `partial` is true when more matched. `fit` needs `use_resume` and the others need `use_ratings` (`422` otherwise). A role posted several times at one company in different places is one result; `duplicates` counts the others. `offset` is a position in the ranked list (at most 5000) and the response gives `has_more` and `next_offset`. `level` is `Intern`, `Entry`, `Mid`, `Senior`, `Lead` or `Any`, read from the title. `posted_within` is days. `exclude` drops titles with any of the words. `skills` (at most 12, each at most 40 characters) lists skills a posting must name to pass: `skills_scope` `required` (the default) keeps only postings naming every one, `any` keeps those naming at least one. Skill-dictionary synonyms count ("js" finds a posting that says "JavaScript"); a token the dictionary does not know matches literally as whole words. Postings naming more of the listed skills rank higher on a relevance search and carry `skills_named`. The filter reads descriptions the way a pay filter does. `pay_min` and `pay_max` are yearly USD and are matched against a range read from the description; postings that list no pay are kept unless `require_pay` is true. Pay listed in another currency is converted to USD with the bundled offline rate table, and a range whose currency cannot be determined is never compared against the range: any pay filter drops it. A pay filter reads descriptions for at most 300 top matches, and `partial` is true when `matched` is a lower bound. `work_mode` is `Remote`, `Hybrid`, `On-site` or `Any` (default). `location` and `locations` name the places to search: a posting passes when its location matches any one of them, and listing `Remote` keeps remote postings that have no city of their own. A comma inside `location` separates places, but a two-letter part stays with the city before it, so `Columbia, SC` is one place and `Columbia, SC, Boston` is two. At most 8 places, each at most 60 characters (`422` beyond that); the radius mode replaces them with the radius center. `limit` defaults to 20, at most 50. `boards` overrides the board set; otherwise every curated board is searched, narrowed by `categories` (a parent includes its subsets) and by `company` (a case-insensitive match on the curated company name). A company that is not curated is tried as a Greenhouse board token ("Acme Corp" gives `acmecorp` and `acme-corp`); if no such board exists the answer is `200` with no postings and an empty `companies`. When a company is named, `companies` lists the ones searched. The body is at most 64 KiB, with at most 10 keywords and 100 boards. Unknown fields are rejected. In phase 2 only request keywords are used; phase 3 adds the profile fallback. | `{ "postings": [{ "external_id", "board", "company_name", "position_title", "location", "listing_url", "company_url", "updated_at", "raw_text", "work_mode", "duplicates", "pay_min", "pay_max", "pay_currency"?, "pay_raw_min"?, "pay_raw_max"?, "pay_rate_date"?, "pay_unknown"?, "score", "title_score", "skill_score", "semantic_score"?, "semantic_why"?, "fit"?, "skills_named"?, "seen_in_searches"?, "seen_in_search_names"?, "first_seen_at"?, "red_flags"? }], "matched", "companies", "location_matched", "has_more", "next_offset", "partial", "boards_searched", "boards_total", "postings_scanned", "errors": [{ "board", "message" }], "keywords_used", "work_mode_used", "semantic_note"? }`. `raw_text` is filled for every returned posting. `red_flags` (item 66) lists scam or AI-training-gig signs found in the posting, each `{ "code", "kind", "label", "quote" }`; absent when there are none. `pay_min` and `pay_max` are yearly USD after currency conversion. A posting paying in another currency carries `pay_currency` (its ISO code), `pay_raw_min` and `pay_raw_max` (the figures as written, for display) and `pay_rate_date` (when the rate table was refreshed); a salary whose currency could not be placed carries `pay_unknown` and no figures. With a profile, `fit` is `{ "percent", "matched", "required", "missing": ["skill"] }` for the required skills, and absent when the posting lists none. A board that fails is listed in `errors` and the search still succeeds. With the `search.semantic_boost` setting on and an embedding model installed, each posting also carries `semantic_score` (cosine similarity between the search query and its title, 0 to 1, computed and cached locally) and `semantic_why` (the query words found in the title), and a relevance-sorted page is re-ordered by a fixed blend: 60% of the deterministic score plus 40% of the semantic score. Sorts the user chose (fit, pay, newest, ratings) stand unchanged; the semantic score is shown next to them. When the model is missing or fails, the ranking stays deterministic, the search succeeds, and `semantic_note` explains why. Discovery searches additionally recall up to 40 recently imported catalog listings through an FTS5 index (see schema.md) before ranking. `400` for malformed JSON. `422` for an unknown field, a bad `limit`, `work_mode`, category or board token, nothing to search by, or no boards matching the filters. `502` only when every board failed. | None. Listing snapshots are retained up to 7 days and refreshed daily for stale local boards; descriptions expire after 24 hours. |
| `POST /v1/connectors/greenhouse/fetch` | `{ "query": { "keywords": ["data analyst"], "location"?: "Charleston, SC", "locations"?: ["Boston", "NYC"], "work_mode"?: "Any", "categories"?: ["finance"], "boards"?: ["acme"], "company"?: "acme", "limit"?: 20, "offset"?: 0, "sort"?: "relevance", "level"?: "Any", "posted_within"?: 0, "exclude"?: ["sales"], "skills"?: ["rust", "kubernetes"], "skills_scope"?: "required", "pay_min"?: 0, "pay_max"?: 0, "require_pay"?: false, "min_fit"?: 0, "max_missing"?: null, "use_resume"?: true, "use_ratings"?: true, "min_pay_rating"?: "", "min_benefits"?: "", "min_living"?: "", "cached_only"?: false, "hide_saved"?: false, "hide_seen"?: false, "search_id"?: 0 }, "track"?: false }`. `track: true` (the app sets it for the search on screen) lets `GET /v1/connectors/search/progress` report how far that search has got; it changes nothing about the search itself. `cached_only` searches only boards an earlier search listed (from the cache, at any age) and lists none; Home's job matches use it so showing Home never sends a request per board. Every request to Greenhouse spends from one budget shared by the whole backend: it holds 1,000 requests and refills at 8 a second, so a search after a quiet spell goes out at full speed and back-to-back searches slow to the refill rate. While the budget is below 200, a board listed before is served from the cache at any age instead of being asked again. At most 16 requests are open at once across every search, and concurrent requests for the same board or posting are shared. After a `429` the backend sends nothing more to Greenhouse for 30 seconds (or the `Retry-After` it gives, at most 2 minutes): listings come from the cache, other requests fail at once, and a scan for filters or score sorts stops early. The response then has `rate_limited: true`; if every board was limited the answer is `502` with a message saying to wait and try again. `use_ratings` (default true) rates each posting good, fair or bad for pay against the market, benefits and cost of living (see `POST /v1/cost`) and puts `ratings` `{ "pay", "benefits", "living", "benefits_found"?, "left_monthly"? }` on it; a part that cannot be judged is an empty string (benefits the posting does not spell out are never guessed). `min_pay_rating`, `min_benefits` and `min_living` are `""`, `"fair"` or `"good"` and keep only postings rated at least that; an unrated posting does not pass. They read descriptions like a pay filter, and do not apply when `use_ratings` is false. `min_fit` (0 to 100) keeps postings whose required skills the master resume covers at least that much; `max_missing` (0 to 50, or null for any) keeps postings missing at most that many required skills. `use_resume` is false when the user turns the resume off: the postings are then neither rated against it nor ranked by it, `min_fit` and `max_missing` do not apply, and no posting carries a `fit`. Both need a profile (`409` without one), read descriptions the way a pay filter does, and keep a posting that lists no required skills. `keywords` may be empty when `location`, `categories`, `boards`, `company` or `skills` narrows the search. `sort` is `relevance` (default), `newest`, or one of `fit`, `pay`, `benefits`, `living` or `overall` (best first; a posting with no value for that sort goes last). The score sorts read descriptions for at most 300 top matches by relevance and sort those, so `partial` is true when more matched. `fit` needs `use_resume` and the others need `use_ratings` (`422` otherwise). A role posted several times at one company in different places is one result; `duplicates` counts the others. `offset` is a position in the ranked list (at most 5000) and the response gives `has_more` and `next_offset`. `hide_saved` and `hide_seen` (both default false, so a search changes only when the person opts in; item 82) drop postings before paging, so `matched`, `has_more`, `next_offset` and `limit` describe the list left. `hide_saved` drops a posting that matches a saved job, by `source/board/external_id` or by its canonical listing link, so pasted and manual jobs match too; a job in the Trash does not count as saved and an archived job does. `hide_seen` drops a posting any saved search has already shown (`search_seen`, item 24); `search_id` names the saved search the request belongs to, and that search's own earlier results never count against it. The response reports `hidden_saved` and `hidden_seen` (each distinct posting counted once, omitted when zero; a count includes postings a later pay or skill filter would also have dropped). One lookup of the saved jobs and one of the seen keys serves the whole request. `level` is `Intern`, `Entry`, `Mid`, `Senior`, `Lead` or `Any`, read from the title. `posted_within` is days. `exclude` drops titles with any of the words. `skills` (at most 12, each at most 40 characters) lists skills a posting must name to pass: `skills_scope` `required` (the default) keeps only postings naming every one, `any` keeps those naming at least one. Skill-dictionary synonyms count ("js" finds a posting that says "JavaScript"); a token the dictionary does not know matches literally as whole words. Postings naming more of the listed skills rank higher on a relevance search and carry `skills_named`. The filter reads descriptions the way a pay filter does. `pay_min` and `pay_max` are yearly USD and are matched against a range read from the description; postings that list no pay are kept unless `require_pay` is true. Pay listed in another currency is converted to USD with the bundled offline rate table, and a range whose currency cannot be determined is never compared against the range: any pay filter drops it. A pay filter reads descriptions for at most 300 top matches, and `partial` is true when `matched` is a lower bound. `work_mode` is `Remote`, `Hybrid`, `On-site` or `Any` (default). `location` and `locations` name the places to search: a posting passes when its location matches any one of them, and listing `Remote` keeps remote postings that have no city of their own. A comma inside `location` separates places, but a two-letter part stays with the city before it, so `Columbia, SC` is one place and `Columbia, SC, Boston` is two. At most 8 places, each at most 60 characters (`422` beyond that); the radius mode replaces them with the radius center. `limit` defaults to 20, at most 50. `boards` overrides the board set; otherwise every curated board is searched, narrowed by `categories` (a parent includes its subsets) and by `company` (a case-insensitive match on the curated company name). A company that is not curated is tried as a Greenhouse board token ("Acme Corp" gives `acmecorp` and `acme-corp`); if no such board exists the answer is `200` with no postings and an empty `companies`. When a company is named, `companies` lists the ones searched. The body is at most 64 KiB, with at most 10 keywords and 100 boards. Unknown fields are rejected. In phase 2 only request keywords are used; phase 3 adds the profile fallback. | `{ "postings": [{ "external_id", "board", "company_name", "position_title", "location", "listing_url", "company_url", "updated_at", "raw_text", "work_mode", "duplicates", "pay_min", "pay_max", "pay_currency"?, "pay_raw_min"?, "pay_raw_max"?, "pay_rate_date"?, "pay_unknown"?, "score", "title_score", "skill_score", "semantic_score"?, "semantic_why"?, "fit"?, "skills_named"?, "seen_in_searches"?, "seen_in_search_names"?, "first_seen_at"?, "saved_job_id"? }], "matched", "companies", "location_matched", "has_more", "next_offset", "partial", "boards_searched", "boards_total", "postings_scanned", "errors": [{ "board", "message" }], "keywords_used", "work_mode_used", "semantic_note"?, "hidden_saved"?, "hidden_seen"? }`. `saved_job_id` is set on a posting that matches a saved job (the same match `hide_saved` uses), so the app can mark and link it. `raw_text` is filled for every returned posting. `pay_min` and `pay_max` are yearly USD after currency conversion. A posting paying in another currency carries `pay_currency` (its ISO code), `pay_raw_min` and `pay_raw_max` (the figures as written, for display) and `pay_rate_date` (when the rate table was refreshed); a salary whose currency could not be placed carries `pay_unknown` and no figures. With a profile, `fit` is `{ "percent", "matched", "required", "missing": ["skill"] }` for the required skills, and absent when the posting lists none. A board that fails is listed in `errors` and the search still succeeds. With the `search.semantic_boost` setting on and an embedding model installed, each posting also carries `semantic_score` (cosine similarity between the search query and its title, 0 to 1, computed and cached locally) and `semantic_why` (the query words found in the title), and a relevance-sorted page is re-ordered by a fixed blend: 60% of the deterministic score plus 40% of the semantic score. Sorts the user chose (fit, pay, newest, ratings) stand unchanged; the semantic score is shown next to them. When the model is missing or fails, the ranking stays deterministic, the search succeeds, and `semantic_note` explains why. Discovery searches additionally recall up to 40 recently imported catalog listings through an FTS5 index (see schema.md) before ranking. `400` for malformed JSON. `422` for an unknown field, a bad `limit`, `work_mode`, category or board token, nothing to search by, or no boards matching the filters. `502` only when every board failed. | None. Listing snapshots are retained up to 7 days and refreshed daily for stale local boards; descriptions expire after 24 hours. |
| `GET /v1/connectors/search/progress` | None. | `{ "active", "boards_done", "boards_total", "matches" }` for the latest search sent with `track: true`; all zero and `active: false` when there is none or it has ended. `matches` counts postings that passed the filters so far, before duplicates are folded. | None. Answered from memory: it asks no job board for anything, so showing progress adds no requests to the shared Greenhouse budget. |
| `POST /v1/connectors/greenhouse/import` | `{ "postings": [{ "board": "backblaze", "external_id": "5287532008" }] }` (1 to 50; repeats are saved once). | `{ "imported": [Job], "refreshed": [Job] }`. Each posting is fetched from Greenhouse and parsed; `board` and `company_url` come from the posting. A new row goes in `imported`; a saved one gets new text, skills and `searched_at` and goes in `refreshed`. Every posting is fetched before anything is written: a closed posting fails the whole request with `404` and `details.external_id`, and a Greenhouse failure with `502`; nothing is saved. `422` for a bad board token or job id, or an empty or too long list. | Upsert `jobs` on `(source, external_id)`, in one transaction. |
| `GET /v1/connectors/greenhouse/categories` | none | `{ "categories": [{ "id": "ai_ml", "name": "AI and machine learning", "parent": "technical", "board_count": 30, "enabled": false }], "custom_boards": [], "verified_at": "", "notice": "..." }`. The notice states the lists are not exhaustive. `parent` is `null` for top-level categories. | Reads `connectors.greenhouse.categories` from `settings`. Category data comes from embedded `boards.json`. |
| `GET /v1/connectors/greenhouse/logo?url=&board=` | Query `url`: a company https website link, such as a result `company_url`; and/or `board`: its Greenhouse board token. At least one is needed. | `{ "content_type": "image/png", "data_url": "data:image/png;base64,..." }`. `422` if the link is not https. `404` if the company site has no usable icon; the app then shows the first letter of the company name. | Reads the site `apple-touch-icon`, schema.org `logo` or `<link rel="icon">`, then `/favicon.ico`, from the company own site (also trying the `www.` and parent-domain variants), then falls back to the company Greenhouse board page, which either redirects to the company site or carries a logo. Only the company site and Greenhouse are contacted, so no third party sees which companies are viewed. Refuses private and local addresses, caps pages at 512 KiB and images at 256 KiB, and checks the image bytes. Cached in `logo_cache` for a day, including misses. |
| `PUT /v1/connectors/greenhouse/categories/{category}` | `{ "enabled": true }` | The category entry. `404` for an unknown category id. | Updates `connectors.greenhouse.categories` in `settings`. `enabled` marks an industry the user is open to. The backend does not apply it to searches; the UI pre-selects these industries as the search's `categories`, which the user can change for one search. |
| `POST /v1/connectors/greenhouse/boards` | `{ "board": "acme" }` | `{ "board": "acme", "company": "Acme Inc", "open_postings": 42 }`. `422` if the board does not exist. | Appends to `connectors.greenhouse.boards` in `settings` after validating the token upstream |
| `POST /v1/connectors/discover` | `{ "company"?: "Acme Corp", "url"?: "https://acme.com/careers" }`: at least one; unknown fields are rejected. | `{ "matches": [{ "ats", "token", "company", "jobs_found", "confidence": "high"\|"medium"\|"low", "evidence": ["..."], "sample_titles": ["..."] }], "ambiguous", "probes", "truncated", "rate_limited", "unavailable", "page_name"?, "message" }`. Finds which ATS a company runs (item 88). With `url`, the backend fetches that one page and reads only its links, frames and script sources for board markers (`boards.greenhouse.io/<token>`, the Greenhouse embed `?for=<token>`, `jobs.lever.co/<token>`, `jobs.ashbyhq.com/<token>`, `apply.workable.com/<token>` or `<token>.workable.com`, `careers.smartrecruiters.com/<token>`, `<token>.recruitee.com`, `<token>.jobs.personio.de`, `<token>.bamboohr.com/careers`, `careers-<x>.icims.com`); a link that already is a board address needs no fetch. With only `company`, the name is tried as a board token (bundled company lists first, then the words joined, hyphenated, without a legal suffix, and the first word) against each family's public board endpoint, the whole name on the likeliest families before variants. Every candidate is confirmed by one list request through the same readers, cache and shared rate-limit budget a search uses, and must return at least one posting whose company name plausibly matches. `confidence` is `high` for a board linked from the page or in the bundled lists, `medium` for the whole name as a token, `low` for a shortened variant or a page board whose name does not match the company given. `ambiguous` is true when two or more non-`low` boards match: nothing is preselected. At most 12 requests are sent per call (the page fetch counts), four at a time; `truncated` says candidates were left untried. A `429` from a board stops the remaining probes (`rate_limited`). The page fetch has an 8-second timeout, reads at most 512 KiB of HTML, follows at most 5 redirects and never to a scheme other than http or https, and refuses any address that is, or resolves to, this machine, a private or link-local network, or carrier-grade NAT (checked at connect time for every hop); the request is `422` for such an address or a malformed one. `502` when the page cannot be read, or when nothing was found because every probe was rate limited or failed (offline); `200` with no `matches` and an explanatory `message` when no board exists. | None. Nothing is added: the app saves a confirmed board by appending `"<ats>:<token>"` to `connectors.custom_boards`, the same entry the Settings watchlist field writes. |
| `DELETE /v1/connectors/greenhouse/boards/{board}` | none | `204` | Removes the token from `connectors.greenhouse.boards` |

Errors: `400` for malformed JSON, `422` for a bad query, `502` with the upstream status on failure or rate limit. Requests use HTTPS with a timeout and a response size cap.

## AI (`ai.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/ai/status` | none | `{ "mode": "auto", "active_engine": "local", "local": { "model": "", "installed": true, "running": false, "available": true }, "remote": { "configured": true, "needs_key": false, "base_url": "", "model": "", "has_key": true } }`. `needs_key` is true for a hosted provider (not loopback) with no key in memory; such a provider is skipped in `auto` mode and a forced `remote` returns `503`. `local.available` is false when `llama-server` is not bundled next to the backend. `active_engine` is `""` when the mode has no engine that can run. | Reads `settings` |
| `PUT /v1/ai/mode` | `{ "mode": "auto" }`. One of `auto`, `local`, `remote`, `rules`. | Same as status | UPSERT `settings` (`ai.mode`) |
| `PUT /v1/ai/remote` | `{ "base_url": "https://api.example.com/v1", "model": "name", "api_key": "...", "provider"?: "openai" }`. `api_key` is optional (omit for keyless Ollama). `base_url` must be HTTPS unless the host is loopback. `provider` is `openai` (default), `anthropic` or `gemini`; the client then speaks that provider's native API — Anthropic Messages (`base_url` like `https://api.anthropic.com/v1`) or Gemini generateContent (`base_url` like `https://generativelanguage.googleapis.com/v1beta`). Anthropic and Gemini have no embeddings endpoint, so semantic features stay local with those providers. `422` on an unknown provider. | Same as status, including `remote.provider`. The key is never echoed back. | UPSERT `settings` (`ai.remote.base_url`, `ai.remote.model`, `ai.remote.provider`). **The key is held in memory only and never written to the DB.** |
| `DELETE /v1/ai/remote` | none | `204` | Clears the remote settings and drops the in-memory key |
| `POST /v1/ai/test` | `{ "engine": "local" }` or `"remote"` | `{ "ok": true, "latency_ms": 840, "sample": "pong", "error": null }`. Failures return `ok: false` with `error`, still `200`. | None |

At launch or after a backend restart, the Tauri host supplies a stored remote key only when its saved origin matches the configured provider. See [API keys and secrets](architecture.md#api-keys-and-secrets).

## Models (`models.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/models` | none | `[{ "id", "name", "repo", "file", "size_bytes", "min_ram_gb", "license", "installed": false, "fits_this_machine": true, "selected": false, "downloading": false, "recommended": true, "reason": "…", "reason_note": "…" }]` | Catalog from embedded `catalog.json`; `recommended` marks the one writing model that fits this computer's memory comfortably (largest model within 60% of total RAM, 1.3x file size for the cache), with `reason` and, when free memory is low, `reason_note` — advice only, a chosen model is never replaced. Installed state from disk, `selected` from `settings`: `ai.selected_model` for writing models, and for embedding models the active one (`search.embedding_model`, defaulting to the first installed in catalog order) |
| `GET /v1/models/{id}` | none | One model entry | Same |
| `POST /v1/models/{id}/download` | none | `202` `{ "download_id": "abc" }`. `409` if already installed or downloading. | None. Writes a `.part` file in the data dir. |
| `GET /v1/models/downloads/{download_id}` | none | `{ "state": "running\|verifying\|done\|failed\|cancelled", "bytes": 0, "total": 0, "error": null }` | None |
| `DELETE /v1/models/downloads/{download_id}` | none | `204`. Stops the transfer and keeps the `.part` file so a later download can resume. | None |
| `DELETE /v1/models/{id}` | none | `204`. Stops the local server first if this model is loaded. `404` if it is not downloaded, `409` while it is downloading. | Deletes the file. Clears `ai.selected_model` in `settings` if selected. |
| `PUT /v1/models/token` | `{ "token": "hf_..." }` (optional Hugging Face token for gated models) | `204` | In memory only |
| `DELETE /v1/models/token` | none | `204` | Drops the in-memory token |

Selecting a writing model is a settings change: `PUT /v1/settings` with `ai.selected_model`; the id must be in the catalog, be a writing model, and be downloaded, else `422`, and a new selection stops the local server so the next request loads it. The embedding model used for semantic search is chosen the same way with `search.embedding_model` (must be an installed embedding model); the next embed request starts the new one. Downloads use HTTP range requests to resume, verify SHA-256 against the catalog, then rename the `.part` file atomically. A hash mismatch ends in `failed` and the file is deleted.

## Event bus (`events_stream.go`)

Server-sent events push background work to the renderer as it happens, so badges and indicators stay fresh without polling. The stream is loopback-only and carries the same bearer token as every other route. Events are not persisted: a stream that reconnects receives a `state` event first and resyncs by re-fetching.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/events/stream` | none | An SSE stream (`text/event-stream`). Each frame is `event: <name>` plus one `data:` line of JSON. | none |

Events:

| Name | Payload | When |
|------|---------|------|
| `state` | `{ "resync": true }` | Once per connection, on connect. The renderer re-fetches saved searches and schedules to recover any state it missed. |
| `saved-search-run` | `{ "id", "name", "new_count", "changed_count", "partial", "error", "at" }` | When a scheduled search run finishes (scheduled or run-now). A failed run reports `error` with zero counts. `at` is the finish time, second precision, UTC. |
| `revision-progress` | `{ "revision_id", "stage": "started"\|"chunk"\|"done"\|"failed", "section", "target_id", "label", "preview", "engine" }` | A tailoring round. `chunk` carries the draft of one resume part as a model writes it, at most about five a second per part. It is a preview that has not passed the guard: show it as a draft, never as a suggestion. `done` carries the `engine`, and the checked suggestions are then read from `GET /v1/revisions/{id}`. The rules engine sends only `started` and `done`. |
| `draft-progress` | `{ "job_id", "kind", "preview" }` | A cover letter, answer or prep sheet being written by a model, while its `POST /v1/jobs/{id}/drafts` request is open. Preview only; the saved draft is that request's reply. |
| `data-changed` | `{ "origin": "agent", "kinds": [...] }` | After an agent request commits a change. `kinds` names what changed: `jobs`, `applications`, `calendar`, `resume`, `tailored`, `drafts`, `searches`, `catalog`, `sources` or `approvals`. It never carries ids, bodies or resume text. The view on screen redraws when it shows one of those kinds (it waits while a dialog is open or a field has focus). Not offered to webhooks. |

A subscriber that falls more than 32 events behind has events dropped for that connection only; it catches up from the next `state` event. Streams end when the client disconnects or the backend shuts down.

Every agent route checks the connection's mode and permissions on each call, from the stored grant: editing or revoking a connection applies to its next request. `last_used_at` is the last authenticated request, allowed or not, to the minute. The activity log keeps the route, outcome, target id and time, never a token or request content.

The Tauri host keeps one stream open per app and re-broadcasts every frame as a `backend:event` IPC event (`{ "name", "data" }`); the renderer's shared listener re-dispatches it as a `fistbump:events` DOM CustomEvent. Views subscribe to that, never to the HTTP stream themselves.

## Settings (`settings.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/settings` | none | Map of every known key to its typed value, with defaults filled in | SELECT `settings`, defaults applied in `store/settings.go` |
| `PUT /v1/settings` | A subset of known keys | Full settings map | UPSERT `settings` in one transaction. Every value is validated before any is written, so a `422` (unknown key, secret-looking key, wrong type, or below a minimum) changes nothing. |

The table stores values as text. The API converts them to JSON types.

| Key | Type | Default | Seeded by `001_init.sql` |
|-----|------|---------|--------------------------|
| `ai.mode` | string: `auto`, `local`, `remote`, `rules` | `"auto"` | Yes |
| `ai.selected_model` | string | `""` | Yes |
| `ai.idle_minutes` | integer, at least 1 | `5` | Yes |
| `ai.remote.base_url` | string | `""` | No |
| `ai.remote.model` | string | `""` | No |
| `ai.remote.provider` | string: `openai`, `anthropic`, `gemini` (empty means `openai`) | `""` | No |
| `jobs.retention_days` | integer, at least 1 | `30` | Yes |
| `jobs.trash_days` | integer, at least 1 | `7` | Yes |
| `achievements.seen` | array of strings: the ids of achievements whose toast has shown, plus `_init` once existing achievements were marked quietly. A marker only; `GET /v1/achievements` never reads it. | `[]` | No |
| `connectors.greenhouse.boards` | array of strings | `[]` | Yes |
| `connectors.greenhouse.categories` | array of strings: industries the user is open to, `[]` for all | `[]` | No |
| `search.schedules_paused` | string: `off`, `on` | `"off"` | No |
| `digest.enabled` | string: `off`, `on`. When `on`, the scheduler writes the last closed week's digest files once, the first time the app runs after the week ends (item 97). | `"off"` | No |
| `digest.language` | string: `en`, `es`, `fr`, `de`. The language of the automatically written digest files. The app sets it to the interface language. | `"en"` | No |
| `search.schedules_resume_on` | string: a local date `YYYY-MM-DD`, or `""` | `""` | No. With `search.schedules_paused` on, checks stay paused until that day, then resume on their own (the first check after the day starts, so a laptop that slept through it resumes on wake). Empty means paused until turned off. Item 56 |
| `search.schedules_away_summary` | string: JSON `{ resumed_at, total_runs, missed: [{ search_id, name, runs, due_since }] }`, or `""` | `""` | No. Written when schedules resume (by date or by hand) and some checks had come due while paused; the app shows it as "While you were away" and clears it on Dismiss or the next pause |
| `automation.run_on_launch` | string: `off`, `on`. When `on`, every due saved search runs once when the app starts (at most 20 per launch). | `"off"` | No |
| `intelligence.tailor` | string: `off`, `on`. When `on` (and learning is on), the on-device model reads a short profile of the person when it tailors. A remote provider never does, whatever this says. | `"on"` | No |
| `intelligence.learning` | string: `off`, `on`. When `on`, the Intelligence page and startup learn from new jobs and applications. | `"on"` | No |
| `automation.auto_tailor` | string: `off`, `on`. When `on`, jobs a saved-search auto-save rule intake queue themselves for tailoring above `automation.auto_tailor_min_fit` (at most 10 rounds per check). Nothing is ever accepted or exported by the queue. | `"off"` | No |
| `followup.applied_days` | integer, at least 1. Days after applying before an Applied job with no next step is nudged for a follow-up (Home, and notifications when enabled). | `7` | No |
| `followup.nudge_notifications` | string: `off`, `on`. When `on` (and follow-up notifications are on in Automations), a nudge also raises a desktop notification, once per job per day. | `"off"` | No |
| `automation.auto_tailor_min_fit` | integer, 0–100. The fit floor for the auto-tailor queue. | `70` | No |
| `goal.weekly_applications` | integer, 0–100. The weekly application goal; `0` means off. | `0` | No |
| `automation.auto_tailor_engine` | string: `auto`, `local`, `remote`, `rules`. The engine the queued rounds run through; an engine that is not ready falls back to the next ready one, `rules` last. | `"auto"` | No |
| `notifications.routing` | string: `""` or one JSON document, at most 4096 bytes: `{"digest_at":"HH:MM","kinds":{"<kind>":{"mode":"immediate\|digest\|off","sound":true}}}`. Kind names are short lowercase slugs (at most 40 kinds); unknown fields, bad modes and a malformed time are `422`. Only rows that differ from the defaults are stored. `""` means every kind is immediate with no sound, as before routing. Held digests live in the renderer's local storage, not here. | `""` | No |
| `automation.webhook_url` | string. An http(s) webhook address. Loopback addresses (localhost, 127.x, ::1) are accepted alone; a remote address is `422` unless `automation.webhook_allow_remote` is `on` in the same or a previous request. | `""` | No |
| `automation.webhook_events` | array of strings from the whitelist (`saved-search-run`, `application-status`, `follow-up-due`, `revision-done`, `model-download-done`); an unknown name is `422`. An empty list means every event fires. | `[]` | No |
| `automation.webhook_allow_remote` | string: `off`, `on`. The explicit acknowledgement that a remote address sends event data off this computer. | `"off"` | No |
| `automation.webhook_last_error` | string. Written by the hook dispatcher after a failed delivery (truncated to 300 characters) and cleared on the next success; shown in the Automations view. | `""` | No |

Settings never hold secrets.

## Automation hooks (`webhook.go`)

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `POST /v1/automation/webhook/test` | none; uses the stored `automation.webhook_url` | `{ "ok": true }`, or `{ "ok": false, "error": "..." }` when the hook does not answer. `422` when no address is set or a remote address lacks the acknowledgement. | Reads settings only; the delivery is synchronous so the caller gets the result. |

The dispatcher listens on the event bus (item 14) and POSTs one JSON object per whitelisted event to the configured address:

```json
{ "event": "application-status", "at": "2026-12-15T09:30:00Z", "data": { "id": 3, "job_id": 7, "status": "Applied" } }
```

Delivery is fire-and-forget from a 16-slot queue: the publisher never blocks, and a full queue drops the event. Each attempt has a 5-second timeout, with one retry 250 ms later; a non-2xx answer is a failure. Failures are recorded in `automation.webhook_last_error` and cleared on the next success — the app keeps running either way. Payloads carry event names and ids only: never resume text, job text, or pay figures.

The whitelist and its publishers:

| Event | Fires when | Payload `data` |
|-------|-----------|----------------|
| `saved-search-run` | a scheduled search finishes | `id`, `name`, `new_count`, `changed_count`, `partial`, `error`, `at` |
| `application-status` | an application's stage changes | `id`, `job_id`, `status` |
| `revision-done` | a suggestion round completes | `id`, `job_id`, `engine`, `suggestions` (count) |
| `model-download-done` | a model download finishes | `model_id` |
| `follow-up-due` | reserved — no backend publisher yet | — |

A loopback address needs nothing; a remote address is refused quietly by the dispatcher unless `automation.webhook_allow_remote` is `on`. Nothing is signed in v1 — keep the address local.

## Weekly digest (`digest.go`, `digest_render.go`)

Item 97. A deterministic card per Monday-start (UTC) week, built from data already on this computer. Weeks are ISO labels (`2026-W51`, Monday to Sunday). Nothing calls a model or the network.

| Route | Request | Response |
|-------|---------|----------|
| `GET /v1/digest` | none | `{ "enabled": false, "current": "2026-W52", "last_closed": "2026-W51", "weeks": [{ "week", "start", "end" }] }`: the weeks that have stored files, newest first |
| `GET /v1/digest?week=2026-W51[&include=files][&lang=fr]` | `week` is required for the card; `include=files` adds the HTML and CSV text in `lang` (`en`, `es`, `fr`, `de`; default `digest.language`) | The card (below). `422` for a malformed week or one that has not started |
| `POST /v1/digest/generate` | `{ "week"?: "2026-W51", "lang"?: "de" }`. The default week is the last closed one. | `201` with the card, `stored: true`. Writes `digests/<week>.html` and `.csv` in the data folder and keeps the newest 26 weeks. Works whether or not `digest.enabled` is on: asking is the opt-in. |

The card: `{ week, start, end, closed, current, previous, average_4_weeks, change, momentum, applied_to, stored, files?, generated_at? }`. `current` and `previous` hold `applied`, `responses`, `interviews`, `offers`, `new_matches`, `tailored_resumes`, `follow_ups`; `average_4_weeks` is the mean of the four weeks before this one (one decimal); `change` is `current - previous` (never a percentage, so a zero previous week is not a division).

- `applied`: applications (archived included) whose `date_applied` is in the week. `responses`: those that reached Interviewing or Offered, the same definition as the stats timeline. `interviews` and `offers`: applications that moved into that stage during the week, from the activity log.
- `new_matches`: the sum of `new_count` over error-free saved-search runs finished in the week (run history is capped per search, so old weeks can undercount). `tailored_resumes`: created that week. `follow_ups`: follow-up email drafts written that week.
- `momentum` is one of `fresh`, `quiet`, `lighter`, `steady`, `up`, from this week's effort (everything except new matches) against the previous week and the four-week average. The wording is fixed and gentle; there is no failure state.
- The HTML is one self-contained page: inline CSS, no scripts, no remote assets, every value escaped, printable. The CSV guards every text cell against spreadsheet formulas (a leading `=`, `+`, `-`, `@` or whitespace control gets a `'` prefix); counts are plain numbers.
- Automatic writing: the existing saved-search scheduler checks at most once an hour, and only when `digest.enabled` is `on`, whether the last closed week has files; if not it writes them. It never backfills older weeks. A newly written digest publishes the content-free event `weekly_digest` (`{ "week": "2026-W51" }`) on the event bus.

## Storage (`storage.go`)

Both routes are built. The cleanup route knows every target: `cache`, `partial_downloads`, `old_jobs`, `trash` and `unused_models`. Any other target is a `422`.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/storage` | none | `{ "data_dir", "db_bytes", "models_bytes", "cache_bytes", "partial_downloads_bytes", "job_count", "total_bytes", "categories": [{ "id", "label", "bytes", "cleanup", "note" }] }` | `COUNT` on `jobs`, file sizes from disk. `categories` (item 59) splits the space into `models`, `embedding_cache`, `listing_index`, `search_cache`, `tailored_resumes` and `records`; database sizes are the pages each table and its indexes use (SQLite `dbstat`), `cleanup` names the target that clears it and is empty for your own data |
| `POST /v1/storage/cleanup` | `{ "targets": ["cache", "partial_downloads", "old_jobs", "trash", "unused_models", "embedding_cache", "listing_index"], "older_than_days"?: 30, "dry_run": false }`. `older_than_days` must be at least 1 when it is given. | `{ "freed_bytes": 0, "removed": { "files": 3, "old_jobs": 12, "trash": 2 }, "dry_run": false }` | `old_jobs`: DELETE from `jobs` where `searched_at` is older than the cutoff, the job is neither archived nor trashed, and no `applications` row references it. `trash`: DELETE trashed jobs whose `trashed_at` is older than the cutoff and that no `applications` row references. `unused_models`: DELETE the model files in `models/` that belong to a catalog entry other than `ai.selected_model`. `embedding_cache` / `listing_index`: empty that derived table alone; both rebuild on demand. Cascades to `revisions`, `suggestions`, `tailored_resumes`. Then `VACUUM`. |

The targets:

- `cache`: the Greenhouse and logo caches. Their size is the size of the cache tables, and every cache is emptied.
- `partial_downloads`: the `.part` files under `models/` that no download is running.
- `old_jobs`: jobs with no application, neither archived nor trashed, whose `searched_at` is older than the cutoff.
- `trash`: trashed jobs with no application whose `trashed_at` is older than the cutoff.
- `unused_models`: the model files in `models/` that belong to a catalog entry other than `ai.selected_model`. The selected model is never removed, and a model that is not downloaded is not reported.

The cutoff is `older_than_days` when the request sends one. Otherwise `old_jobs` uses the `jobs.retention_days` setting and `trash` uses `jobs.trash_days`.

`removed` counts what went: `old_jobs` and `trash` are the jobs removed for those targets, and `files` is the number of files removed (partial downloads and model files). `files` is always there, `0` when nothing was removed. `freed_bytes` is the space that was freed: the cache bytes for `cache`, the partial download bytes for `partial_downloads`, and the size of the removed model files for `unused_models`. The job targets report `0`, because the database file only shrinks once the `VACUUM` after a real cleanup has run.

Deleting a job takes its revisions, suggestions and tailored resumes with it. A job an application points at is never removed. After a real cleanup that removed anything, `VACUUM` runs outside a transaction, so the database file shrinks.

`422` with `validation_failed`: no targets, an unknown target, `older_than_days` below 1, or an unknown field in the body.

The UI calls with `dry_run: true` first to preview removals.

The app also cleans up on its own, without the route: at every start it removes the old jobs (older than `jobs.retention_days`) and the jobs that have been in the Trash for longer than `jobs.trash_days`, so the Trash never grows without end. It writes how many jobs it removed to stderr. The check runs at startup only, so a job waits for the next launch rather than for a background timer.

## What left my machine (`outbound_log.go`)

Item 69. Every HTTP request the backend sends off this computer is recorded by one wrapping transport (`internal/outbound`, installed on `http.DefaultTransport` at startup). The desktop shell reports its own (community relay, calendar feeds, update checks) with `POST`. Requests to loopback are not recorded: they never leave the machine.

An entry holds the host name, a path class, the purpose, the method, the HTTP status, body bytes sent and received, whether it failed, and the time. It never holds a query string, a body, a header, a key or a token. The path class keeps at most three segments, each only if it is a plain lower-case word or an API version like `v1` and `:id` otherwise, with `/…` for deeper paths: `/v1/chat/completions`, `/services/:id/:id/…`. The log keeps the newest 2000 entries (table `outbound_log`, migration 043).

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/outbound-log` | none | `{ "groups": [{ "host", "purposes": ["AI provider"], "count", "sent", "received", "failed", "last_at", "entries": [{ "id", "at", "host", "path", "purpose", "method", "status", "sent", "received", "failed" }] }], "total", "limit": 2000 }`. Groups are ordered by the most recent request; each carries its latest 50 entries. `sent`/`received` of `-1` mean not known and are left out of the group sums. | SELECT `outbound_log` |
| `DELETE /v1/outbound-log` | none | `{ "cleared": 12 }` | DELETE `outbound_log` |
| `POST /v1/outbound-log` | `{ "url", "purpose", "method", "status", "sent"?, "received"?, "failed" }` from the desktop shell. The backend reduces `url` itself. `purpose` must be `Community relay`, `Calendar feed` or `App updates` (anything else is stored as `Other`); a calendar feed keeps the host only. | `{ "recorded": true }`, or `false` for a loopback URL. `422` for a URL that is not http(s). | INSERT `outbound_log` |

Purposes the backend sets: `Job search: Greenhouse` / `Lever` / `Ashby` / `<ats source>`, `Job feeds`, `Job board list`, `Cost-of-living data`, `Community relay`, `Web search`, `Webhook`, `Plugin catalog`, `Company logos`, `AI provider`, `Model download`, and `Other` for an unrecognized host.
## Database integrity (`integrity.go`)

Item 70. A check of the database file and of the rows the schema's own rules should have kept consistent, with a repair for each safe class of problem. Checking only reads. A repair names one problem, needs `confirm: true`, and runs only after a full copy of the database has been written to `backups/` in the data folder with `VACUUM INTO` (the newest three are kept). The backend runs the quick check at startup and then hourly looks again, so a check runs at most once a day; the last result is kept in `integrity/last-check.json` in the data folder, outside the database it describes.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/integrity` | none | `{ "report": <report> \| null, "next_check_at"?: "...", "backups": ["<path>", ...] }`: the last recorded check, when the automatic one is next due, and the safety backups, newest first | none; reads the files above |
| `POST /v1/integrity/check` | optional `{ "full"?: true }`; `full: false` runs `quick_check` in place of `integrity_check` | the report, also recorded as the last check | `PRAGMA integrity_check(100)` or `quick_check(100)`, `PRAGMA foreign_key_check`, SELECTs below; FTS5 `'integrity-check'` on `listing_index` |
| `POST /v1/integrity/repair` | `{ "problem_id": "...", "confirm": true }` | `{ "repair": { "problem_id", "repair", "changed" }, "backup": "<path>", "report": <report> }`: the report is a full check run after the repair | as below, after `VACUUM INTO` |

A report is `{ "checked_at", "mode": "quick" \| "full", "ok", "duration_ms", "problems": [...] }`, errors first. Each problem is `{ "id", "kind", "severity": "error" \| "warning" \| "info", "count", "title", "explanation", "table"?, "repair"?, "details"? }`; `title` and `explanation` are plain English the renderer translates, `details` holds up to five raw lines (SQLite's own messages, unknown setting keys).

| Problem `id` | Kind | Severity | Repair |
|--------------|------|----------|--------|
| `sqlite_integrity` | the file's pages or indexes are damaged | error | none: export, then restore or start over |
| `fk:applications.job_id>jobs` | `missing_job`: an application whose job is gone (RESTRICT) | error | none: the application is the person's own record |
| `fk:<table>.<column>><parent>` on a nullable `SET NULL` key | `dangling_reference` | warning | `null_reference`: `UPDATE ... SET column = NULL` where the parent is missing |
| `fk:<table>.<column>><parent>` on a `CASCADE` key | `dangling_reference` | warning | `drop_orphans`: `DELETE` the rows whose parent is missing; their own children cascade |
| `fk:...` under any other rule | `dangling_reference` | error | none |
| `orphan_drafts` | `orphan_rows`: `application_drafts` of a deleted job (the table declares no foreign key) | warning | `drop_orphans` |
| `listing_index` | `index_drift`: index rows for listings no longer in `catalog_listings`, or FTS5 reports damage | info | `rebuild_index`: FTS5 `'rebuild'`, then a fresh rebuild from `catalog_listings` |
| `unknown_settings` | `settings` rows outside the allow-list | info | `drop_settings`: `DELETE` those keys |

`422` with `validation_failed`: no `problem_id`, or `confirm` missing or false. `404`: the id names no problem the check finds now, or one without a repair; nothing is written then, not even a backup. `503`: no data folder for the backup, or the backup could not be written; nothing is repaired.

## Full export & import (`export_import.go`)

One readable JSON document with everything Fistbump knows, and an import that restores it. API keys never appear: they live in the OS keychain, and any settings row whose name looks like a secret is skipped even if a future migration adds one.

| Route | Request | Response | DB |
|-------|---------|----------|----|
| `GET /v1/export/full` | none | `{ "schema_version": 1, "exported_at": "...", "data": { ... } }` — `data` holds `profile`, `experiences`, `bullet_bank`, `education`, `resumes`, `jobs`, `revisions`, `suggestions`, `tailored_resumes`, `applications`, `application_drafts`, `saved_searches`, `search_shortlist`, `search_profiles` as row arrays, and `settings` as one object. `413` past a 512 MB cap — use the ZIP backup in Settings instead. Read-only; the document is computed, never stored. | SELECT every table above |
| `POST /v1/import/full` | the export document plus `{ "dry_run": true }` or `{ "dry_run": false }`; `dry_run` is required and `schema_version` must be `1` (`422` otherwise). Unknown `data` sections are `422`. | `{ "dry_run", "schema_version", "tables": { name: { "rows", "conflicts", "invalid": [{ "index", "reason" }] } }, "settings": {...} }`; dry run adds `importable` and `conflicts`, commit adds `imported` and `skipped_conflicts`. Rows missing a NOT NULL column or carrying an unknown column are invalid and skipped; rows whose id already exists are conflicts and skipped. Commit inserts valid rows in dependency order in one transaction: any failure rolls the whole import back, so invalid input changes nothing. | INSERT per table, `INSERT OR REPLACE` on `settings` |
| `POST /v1/import/linkedin/preview` | `{ "files": [{ "name", "data_base64" }] }` (a zip, or loose CSVs), or `{ "filename"?, "data_base64" }` for one file; not both. Zip at most 25 MiB, 1,000 entries, 8 MiB per CSV, 40 MiB of CSV in all, 5,000 rows a file; a path with `..`, a leading `/`, a backslash or a NUL, or an entry that inflates past its declared size, refuses the whole archive (`422`). | `{ files: [{ name, kind, rows, note? }], warnings, needs_profile, applications, positions, education, skills, notice }`; each section is `{ found, new, duplicate, skipped, items: [{ index, label, detail, state, reason? }], truncated? }` with at most 300 items listed (counts are exact). Read in memory and never stored; writes nothing. Contact email and phone are never read into the response. | none |
| `POST /v1/import/linkedin/apply` | the same file fields plus `sections`: any of `applications`, `positions`, `education`, `skills` (at least one). The archive is parsed again, so only what the preview showed is written. | `{ <section>: { imported, duplicates_skipped, skipped } }` for each chosen section, in one transaction. Applications become jobs (source `manual`) with an `Applied` application and its date; positions, education and skills are added to the master resume only when no saved entry matches; no existing row is changed. `409` `no_profile` without a master resume; `422` for an unreadable or hostile archive or an empty or unknown `sections`. | INSERT `jobs`, `applications`, `experiences`, `education`; UPDATE `profile.skills` (adds only) |
| `POST /v1/backup/drill` | `{ "document"?: <full export>, "document_text"?: "<file text>" }`; with neither, the live data is exported and drilled | `{ "ok", "source": "file"\|"live", "schema_version", "exported_at", "tables": { "jobs": { "expected", "restored", "missing_ids", "changed", "ok" } }, "problems": [], "rows_checked", "duration_ms" }` | Restores the export into a scratch SQLite file in a temporary folder (deleted afterwards) using the same insert path as `/v1/import/full`, then compares every table by row count, id and content. A bad file answers 200 with `ok: false` and the reasons in `problems`. The live database is only read. |

Settings values keep the table's own storage shape: string settings are stored as bare text, lists and numbers as JSON text, so an export re-imports byte-identical.

## Route summary

| Group | Routes |
|-------|--------|
| Health | 1 |
| Event bus | 1 |
| Resume | 10 |
| Resume import and generation | 5 |
| Saved resumes | 5 |
| Jobs | 11 |
| Revisions | 9 |
| Master bullet bank | 7 |
| Tailored resumes | 6 |
| Applications | 9 |
| Saved searches | 14 |
| Connectors | 8 |
| AI | 5 |
| Models | 8 |
| Settings | 2 |
| Automation hooks | 1 |
| Weekly digest | 2 |
| Storage | 2 |
| What left my machine | 3 |
| Database integrity | 3 |
| Full export & import | 2 |


## Job sources and the tailored library

- `GET /v1/connectors/sources` lists the job sources: `{id, label, kind: "ats"|"feed", needs_key, has_key, signup_url, note, boards}`, plus `adzuna_country` and `usajobs_email`. It never returns a key.
- `PUT /v1/connectors/sources/keys` sets the person's own keys, held in memory only: `usajobs_key`, `usajobs_email`, `adzuna_id`, `adzuna_key`, `adzuna_country`. A missing field is left as it was; an empty string clears it. The desktop app keeps them in the OS keychain and sends them again at launch.
- `POST /v1/connectors/sources/test` with `{"source"}` makes one real request to check a feed and its key; it answers `{ok, postings}` or an error that says what to fix.
- `source` in a search may also be `smartrecruiters`, `recruitee`, `workable`, `personio`, `bamboohr`, `icims`, `remotive`, `arbeitnow`, `himalayas`, `usajobs` or `adzuna`. A keyed feed with no key answers 409.
- `GET /v1/connectors/greenhouse/link` also opens SmartRecruiters, Workable, Recruitee, Personio, BambooHR and iCIMS links. LinkedIn "Apply" redirects are followed to the employer's page; other LinkedIn, Indeed, Handshake, Glassdoor and ZipRecruiter links answer 422 with the way to get the employer's own link.
- `GET /v1/tailored-library?q=&track=N` (item 52: `track` keeps tailored resumes whose base resume is in that career track, and those built from the master belong to track 1) lists every tailored resume, newest first, with the job, company, stage, word count and an excerpt. `q` matches the job's title and company and the resume's text.
- `source` in a search may also be `smartrecruiters`, `recruitee`, `workable`, `personio`, `bamboohr`, `icims`, `teamtailor`, `pinpoint`, `remotive`, `arbeitnow`, `himalayas`, `usajobs` or `adzuna`. A keyed feed with no key answers 409.
- `GET /v1/connectors/greenhouse/link` also opens SmartRecruiters, Workable, Recruitee, Personio, BambooHR, iCIMS, Teamtailor (`company.teamtailor.com/jobs/<id>-…`) and Pinpoint (`company.pinpointhq.com/…/postings/<id>`) links. LinkedIn "Apply" redirects are followed to the employer's page; other LinkedIn, Indeed, Handshake, Glassdoor and ZipRecruiter links answer 422 with the way to get the employer's own link.
- The EU boards read one public feed per company: Teamtailor's `https://<token>.teamtailor.com/jobs.rss` (RSS; up to three pages of 100) and Pinpoint's `https://<token>.pinpointhq.com/postings.json`. Watch one as `teamtailor:<token>` or `pinpoint:<token>` (pasting the careers-site address also works); an "all sources" search reads only watched boards, as with the other ATS sources. Neither lists seed boards. Teamtailor entries carry no pay or employment type; Pinpoint entries carry both when the company shows them (pay is annualised and converted with the shared rate table). Descriptions are plain text capped at 60,000 characters. Homerun is not offered: see `docs/plans/93-eu-connector-family.md`.
- `GET /v1/tailored-library?q=` lists every tailored resume, newest first, with the job, company, stage, word count and an excerpt. `q` matches the job's title and company and the resume's text.
