# Planned Features Roadmap
This document plans the next wave of Fistbump improvements, aligned with [PRODUCT.md](../PRODUCT.md): **local-first by default**, **human-approved AI edits**, **fast deterministic analysis**, and **zero cloud lock-in**.
Semantic search shipped in v0.9.1 as an opt-in embedding layer on top of the deterministic funnel, never a replacement; its design is recorded in [vector-search-plan.md](vector-search-plan.md).

**Shipped since this roadmap was drafted** (verified against `main` at v0.9.2): Wave 1 items 1–13 — Lever & Ashby connectors, saved searches, company watchlists, consecutive resume imports, custom resume sections, PDF fit audit, DOCX export, cover-letter/Q&A drafts, CSV export + backup/restore, interview prep sheets, `.ics` export, funnel/skill-gap stats, and side-by-side offer comparison — shipped across v0.6–v0.7; see the release notes. Four Wave 2 items also shipped: **22 local semantic search** (v0.9.1), **27 command palette** (⌘P/⌘K, navigation + plugin commands), **14's saved-search scheduler** (v0.8.0 — interval runs, schedule UI, "N new/updated" indicators, run history, background checks in the tray), and **15's follow-up-due notifications** (v0.5.0 desktop integration — tray, global shortcut, native notifications). Item numbers are kept stable so plan files and cross-references stay valid; shipped items are dropped from the tables below.

## Wave 2 — Automation, Scope, Insight & UX
**Shared foundation:** the saved-search scheduler is in the app (interval runs, schedule CRUD, run history in `saved_search_runs`, tray background checks). What is missing is the push channel: an SSE event bus so the renderer learns about runs and other background work without polling. Item 14 now covers exactly that bus; items 15, 16, 17, 26 and 30 consume it. Item 40 gives all of it a single home: an Automations page where scheduled searches, auto-save rules, auto-tailor queues and notification toggles live.

### Phase E — Automation & Freshness
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 14 | SSE event bus: push scheduler runs to the renderer (foundation for 15/16/17/26/30) | S | [plans/14-saved-search-auto-refresh.md](plans/14-saved-search-auto-refresh.md) |
| 15 | Notifications for new matches and finished downloads (follow-up-due + tray shipped) | S | [plans/15-os-notifications.md](plans/15-os-notifications.md) |
| 16 | Auto-tailor queue: bulk local drafts above a fit threshold | M | [plans/16-auto-tailor-queue.md](plans/16-auto-tailor-queue.md) |
| 17 | Auto-save rules: jobs matching X above fit Y save themselves | S | [plans/17-auto-save-rules.md](plans/17-auto-save-rules.md) |
| 18 | Start at login (background refresh ships with the scheduler + tray) | S | [plans/18-startup-and-background-refresh.md](plans/18-startup-and-background-refresh.md) |
| 40 | Automations page: hub for scheduled searches, auto-save rules, auto-tailor queue, notifications | M | [plans/40-automations-page.md](plans/40-automations-page.md) |

### Phase F — Search Scope
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 19 | More ATS connectors: SmartRecruiters, iCIMS, Workable, Recruitee (hard tier later) | L | [plans/19-multi-ats-connectors.md](plans/19-multi-ats-connectors.md) |
| 20 | Multi-location search ("Boston or NYC or Remote") | S | [plans/20-multi-location-search.md](plans/20-multi-location-search.md) |
| 21 | Posting currency handling (non-USD pay) | M | [plans/21-posting-currency-handling.md](plans/21-posting-currency-handling.md) |
| 23 | Skill-first search ("jobs that require Rust") | M | [plans/23-skill-first-search.md](plans/23-skill-first-search.md) |

### Phase G — Job Discovery & Insight
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 24 | Cross-search dedupe awareness ("seen in another search") | S | [plans/24-cross-search-dedupe.md](plans/24-cross-search-dedupe.md) |
| 25 | Company view: every opening at one company across boards | M | [plans/25-company-view.md](plans/25-company-view.md) |
| 26 | Saved-search history UI & trends (runs table + history endpoint shipped) | S | [plans/26-search-run-history.md](plans/26-search-run-history.md) |

### Phase H — UI/UX
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 28 | Tailor keyboard review loop (J/K/A/R/E) | S | [plans/28-tailor-keyboard-loop.md](plans/28-tailor-keyboard-loop.md) |
| 29 | First-run setup wizard | M | [plans/29-first-run-wizard.md](plans/29-first-run-wizard.md) |
| 30 | Streaming AI output | M | [plans/30-streaming-ai.md](plans/30-streaming-ai.md) |
| 31 | Resume version-to-version diff | S | [plans/31-resume-version-diff.md](plans/31-resume-version-diff.md) |
| 32 | Native Anthropic & Gemini providers | M | [plans/32-anthropic-gemini-providers.md](plans/32-anthropic-gemini-providers.md) |
| 33 | Hardware-aware model advice | S | [plans/33-hardware-model-advice.md](plans/33-hardware-model-advice.md) |

### Phase I — Tracker & Applications
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 34 | Application activity log | M | [plans/34-application-activity-log.md](plans/34-application-activity-log.md) |
| 35 | Follow-up & thank-you draft templates | S | [plans/35-follow-up-drafts.md](plans/35-follow-up-drafts.md) |
| 36 | Tracker CSV import | M | [plans/36-tracker-csv-import.md](plans/36-tracker-csv-import.md) |
| 37 | Response-rate analytics (time series) | S | [plans/37-response-rate-analytics.md](plans/37-response-rate-analytics.md) |

### Phase J — Data & Resilience
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 38 | Full JSON export | S | [plans/38-json-export.md](plans/38-json-export.md) |
| 39 | Webhook / script hooks | S | [plans/39-webhook-hooks.md](plans/39-webhook-hooks.md) |

### Phase K — Market Intelligence (for later)
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 41 | Market intelligence pack & signals: seasonality ("industries hire in May–Aug"), demand trends, compensation trends (BLS OEWS/JOLTS, Indeed CC-BY index, H-1B disclosures, O*NET mapping) | L | [plans/41-market-intelligence-signals.md](plans/41-market-intelligence-signals.md) |
| 42 | Adjacent-demand recommendations: fit-gated "you searched X, but Y is in demand and matches your resume" nudges, with frequency caps, mute, and evidence disclosure | M | [plans/42-adjacent-demand-recommendations.md](plans/42-adjacent-demand-recommendations.md) |

## Wave 2 Implementation Order
1. **Item 14 (SSE event bus)** — the scheduler it pushes from is already in the app, so the bus is small; 15, 16, 17, 26 and 30 consume it.
2. **Item 40 (Automations page)** — the shell needs no new backend (the schedule API is shipped), so it can start alongside 14; rules and queue sections fold in as 16/17 land.
3. **Items 15 + 18 (new-match notifications, start at login)** — the freshness loop becomes visible and hands-off; small on top of 14.
4. **Item 19 (SmartRecruiters first, then iCIMS, Workable, Recruitee)** — biggest search-scope win; each connector is independent once the pattern lands.
5. **Items 20 + 21 + 23 (multi-location, currency, skill-first)** — cheap query upgrades that widen who the search works for.
6. **Items 28 + 29 (keyboard loop, wizard)** — the highest-rated UX gaps from `ui-critique-notes.md` that are still unbuilt (the palette itself shipped).
7. **Item 30 (streaming) + 32 + 33 (providers, model advice)** — perceived speed and AI reach.
8. **Items 34–37 (tracker CRM)** — turn the tracker from a list into a workflow; 37 wants 34's event log.
9. **Items 24, 25, 26, 31, 38, 39** — fill in as capacity allows.
10. **Items 41 + 42 (market intelligence, adjacent-demand nudges)** — for later; 41's pack and occupation mapping gate 42. Personal demand trends can ship earlier through 26/37 without waiting for the pack.