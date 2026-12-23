# 93. EU connector family

**Wave:** unsequenced · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/eu-connectors`
**Depends on:** [19](19-multi-ats-connectors.md) (the `ats` package, board watchlist, `ats:token` form) and item 21's currency table (`backend/internal/fx`). Personio already ships under item 19.

## Goal
Cover European employers whose careers sites run on Teamtailor or Pinpoint, so a watched board shows up in search, the watchlist and link import like the other ATS sources. Only documented, keyless, public job feeds; no HTML listing pages are read.

## What was verified (2026-12-21)
| ATS | Endpoint | Documentation | Verified |
|---|---|---|---|
| Teamtailor | `https://<subdomain>.teamtailor.com/jobs.rss`, `?per_page=` and `?offset=` | https://support.teamtailor.com/en/articles/11171756-rss-feed-how-to-guide (lists title, description, date, URL, remote status, id, locations, department, role, division; default 100 jobs) | One polite request to Teamtailor's own board, `career.teamtailor.com/jobs.rss`: 200, `application/rss+xml`, 12 items; `<tt:locations>` carried city and country, `<remoteStatus>` was `hybrid`, `<pubDate>` RFC 1123. No pay, no employment type. |
| Pinpoint | `https://<subdomain>.pinpointhq.com/postings.json` | https://developers.pinpointhq.com/docs/jobs-json-endpoint and https://developers.pinpointhq.com/docs/job-feeds-overview (documented as public, no key, CORS-open; `compensation_*`, `employment_type_text`, `workplace_type`) | One request to Pinpoint's own board, `workwithus.pinpointhq.com/postings.json`: 200 JSON, two postings. The live shape differs from the docs' example: `job` nested (department, requisition), `workplace_type` present, no posting date. |

## Not built: Homerun
Homerun's Public API (https://developers.homerun.co/) needs a Bearer key issued to a company inside its own account, so Fistbump cannot read another company's board with it. Its XML feed (https://help.homerun.co/en/articles/5013627-how-do-i-generate-an-xml-feed) is a link each company copies from its own settings; the URL cannot be derived from a company name. Neither fits the keyless, board-token model. Reconsider if Homerun documents a per-company public endpoint.
Also not verified: custom-domain Teamtailor careers sites (the token is the `teamtailor.com` subdomain only) and Teamtailor's pagination beyond what the support article states.

## Design
- `ats/teamtailor.go`, `ats/pinpoint.go`: one file each, listed through the shared `Client` (`get`, `getJSON`, six-hour cache, 30-minute negative cache, `ErrNotFound`/`ErrRateLimited`/`ErrUpstream` wrapped with `%w`). They use a plain `http.Client`, so the outbound log wrapper (#132) sees them.
- Teamtailor: up to three pages of 100 while a page comes back full. Locations are joined `City, Country; City, Country` (repeats dropped), so multi-country jobs read whole. `remoteStatus` maps to remote/hybrid/on-site. Links off the board's own host are replaced by `https://<token>.teamtailor.com/jobs/<id>`. `ExternalID` is the numeric id in the job link (the feed guid is a fallback), so `ParseLink` and `FetchJob` agree.
- Pinpoint: location is city and province, `employment_type_text` becomes `EmploymentType`, `deadline_at` becomes `CloseDate`, `workplace_type` maps to work mode. Compensation, only when `compensation_visible`, is annualised (hour 2080, day 260, week 52, two weeks 26, month 12) and converted through `fx`; the figures as written go in `PayRawMin/Max` with the currency, and an unknown currency sets `PayUnknown`. `ExternalID` is the posting UUID from the link.
- Descriptions go through the shared `htmlText` (scripts and styles dropped) and are capped at 60,000 characters on a rune boundary. Neither source needs the detail-page enrichment path (`NeedsEnrich` is false); descriptions are in the list.
- Registered in `ats.Sources`, labels, `connectors.Query` validation and the sources note. Search, the watchlist (`teamtailor:<token>`, `pinpoint:<token>`), the link importer and the "all sources" fan-out are generic over `ats.Is`, so they needed no further edits. No seed boards; `public_boards.json` is Greenhouse/Lever/Ashby only and is untouched.
- Renderer (smallest change): two `<option>`s in the source select, careers-address patterns in the watchlist parser, labels in the job parser. No new text, so no locale keys.

## Discovery marker patterns (for item 88, PR #153)
- Teamtailor: link or script host `*.teamtailor.com`, `<link rel="alternate" type="application/rss+xml" href=".../jobs.rss">`, page text "Teamtailor".
- Pinpoint: host `*.pinpointhq.com`, the jobs widget `data-pinpoint-subdomain="<token>"`, `/postings.json` or `/jobs.xml` feed links.
Board token = the subdomain in both cases.

## Tests
`ats/eu_test.go`, `httptest` only: Teamtailor multi-location and remote/hybrid, empty feed, malformed XML, missing fields and off-site link, 429 wrapped through `%w`, huge description capped, paging, `ParseLink`; Pinpoint with GBP/SEK/unknown-currency/hidden pay, missing id, empty, malformed, huge, `FetchJob`. Replay fixtures from PR #123 are not used.

## Merge notes
No migration. Shared files edited: `backend/internal/connectors/ats/ats.go`, `connector.go` (source validation list), `backend/internal/api/sources.go`, `app/renderer/index.html`, `settings.js`, `job-parser.js`, `docs/api.md`, `docs/planned-features.md` (backlog bullet only; the Merge order section is untouched). Relates to #123 (replay fixtures; this PR does not depend on it) and #153 (discovery; markers above, no dependency). A merge conflict is most likely in the `Sources`/label lines of `ats.go` or the `source` validation list if another PR adds a source.
