# 89. Pay-transparency chip

**Wave:** unsequenced · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/pay-transparency`
**Depends on:** nothing hard. Lives in item 41's reference-data pack (`backend/internal/cost`) and shows beside the pay section of the job page and the Find detail pane. Promoted from the "Discovery signal quality" backlog bullet.

## Goal
Tell a job seeker, in plain words, when the place a posting is in (or, for a remote role, where they live) has a law requiring pay ranges in postings, and gently flag a posting that lists no pay. Static reference data, deterministic, offline, no model, no migration. Information, never legal advice.

## Scope
In: a bundled, dated table of US state and local laws, each with a citation and a link to an official page; a lookup by place; `pay_transparency` on the `POST /v1/cost` response; a chip, a gentle note and an in-place details block in the job page's pay section and the Find detail pane; es/fr/de strings.
Out: whether a given employer is covered (headcount, contractors, third-party postings); remote-role edge cases beyond what an official page states; enforcement or penalties; laws that only require disclosure on request or at interview; international laws (EU Pay Transparency Directive etc.).

## Design
- `backend/internal/cost/paylaws.json` (embedded) holds `as_of` and the laws. Each law: `jurisdiction`, `state`, optional `city` (a metro name from the places table), `citation`, `effective` (ISO date, empty when not confirmed), `employees_min` (0 when not confirmed), `disclosure` (`range` or `range_benefits`), `remote` (`covered` only where the official page says so, else `check`), `source_name`, `source_url`.
- Anything not confirmed from an official page is left empty/0/`check` and the app says "check the official source". Nothing is guessed.
- `PayTransparencyFor(input, payListed)` reuses the cost package's place resolver. A hybrid or on-site job is judged by its own location; a remote role (work mode, or the word "remote" in the location with no mode) by the profile's home location, and by nothing when no home is set. A city law (New York City) applies only when the place resolves to that city; its state's law comes along in `also`. Unknown places and non-US places give nothing.
- Renderer: `window.Listing.payTransparency(c, safeURL)` sits beside the other helpers and is called from one new line in `job.js` and in `job-parser.js`, so it merges cleanly beside PR #136's pay-vs-market chip. Text is English with `{0}` patterns, so the DOM-level i18n translates it; es/fr/de keys are identical.
- Wording: "Colorado requires pay ranges in postings", or "may require … for remote roles" when the home location decided it. With no pay listed: "This posting lists no pay, though the law may require it. You can ask the employer." The details (law, effective date, employer size, what must be disclosed, remote coverage, source link, data date, "not legal advice") open in place under "About this law" rather than in a hover tooltip, so every line is translatable and reachable by keyboard.

## Laws covered
Read on 2026-12-21 from the official pages linked. "Check" means the official page I could read did not settle it.

| Jurisdiction | Law | Effective | Employers | Remote | Official source |
|---|---|---|---|---|---|
| New York City | NYC Human Rights Law pay transparency (Local Law 32 of 2022) | 2022-11-01 | check | check | https://www.nyc.gov/site/cchr/media/pay-transparency.page |
| New York | Labor Law 194-b | 2023-09-17 | 4+ | covered (performed at least in part in NY, or reports to NY) | https://dol.ny.gov/pay-transparency-act-frequently-asked-questions |
| Colorado | Equal Pay for Equal Work Act (SB 19-085, amended by SB 23-105) | 2021-01-01 (amendments 2024-01-01) | check | check | https://leg.colorado.gov/bills/sb23-105 |
| California | Labor Code 432.3 | check | 15+ (one located in CA) | covered (position may be filled in CA, in person or remotely) | https://www.dir.ca.gov/dlse/california_equal_pay_act.htm |
| Washington | RCW 49.58.110 | 2023-01-01 | 15+ | check | https://app.leg.wa.gov/rcw/default.aspx?cite=49.58.110 |
| Illinois | Equal Pay Act, 820 ILCS 112/10(b-25) | 2025-01-01 | 15+ | covered (performed in part in IL, or reports to IL) | https://labor.illinois.gov/laws-rules/conmed/equal-pay-act-salary-transparency.html |
| Minnesota | Minn. Stat. 181.173 | check | 30+ at sites in MN | check | https://www.revisor.mn.gov/statutes/cite/181.173 |
| New Jersey | N.J.S.A. 34:6B-23 (P.L.2024 c.91) | 2025-06-01 | 10+ over 20+ weeks | covered | https://www.nj.gov/labor/myworkrights/wages/pay-transparency/ |
| Maryland | Equal Pay for All Act (2024 Ch. 272) | 2024-10-01 | check | covered (performed in part in MD) | https://www.labor.maryland.gov/labor/wages/esswagerangefaq.shtml |
| Washington, DC | D.C. Code 32-1453.01 | check | 1+ employee in DC | check | https://code.dccouncil.gov/us/dc/council/code/sections/32-1453.01 |

Not included because no official page could be read to confirm them: Vermont, Massachusetts, Hawaii (their official sites refused automated fetches). Connecticut, Nevada and Rhode Island are on-request or at-interview rules, not posting rules, and were not researched. The table is a starting point: adding a law is one JSON entry plus a citation.

## Phases & tasks
- [x] Data file, lookup and tests (known state, NYC city law, upstate NY, remote with home, no home, unknown/non-US place, pay listed, data date and citation integrity).
- [x] `pay_transparency` on `POST /v1/cost` (`docs/api.md`); no new channel, so none of the four bridge files change.
- [x] Chip in the job page pay section and the Find detail pane; es/fr/de strings; e2e spec `e2e/pay-transparency.spec.js`.

## Acceptance criteria
- [x] A covered place shows the chip; with no pay listed, also the note; details cite the law, date and official link.
- [x] No law, unknown place, remote role with no home location, non-US place: nothing shown.
- [x] No network, model or migration; data carries `as_of`.

## Merge notes
No migration. Shared files edited: `backend/internal/cost/analyze.go` (one field and one line in `Analyze`), `app/renderer/js/listing.js` (new function beside the helpers and its export), `app/renderer/views/job/job.js` (one line in the pay section), `app/renderer/views/job-parser/job-parser.js` (three lines before the sources), `app/renderer/styles/v3.css` and `views.css` (appended), `app/renderer/js/locales/{es,fr,de}.js` (keys inserted after "Estimates from average figures, not live prices."), `docs/api.md`. Relates to #136 (pay-vs-market chip shares the pay section and `job.js`/`listing.js`): expect trivial textual conflicts near the `fill(parts.pay, …)` call and the exports line; keep both.
