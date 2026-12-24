# Handoff: broken End-to-end run on main, and problems in the open PRs

Written 2026-12-23. `main` was at `302e6ef`.

## The failure

- The End-to-end workflow failed on `main` after #163 (item 41) merged: `e2e/market.spec.js` never found `.job3-market-line`. The other 259 tests passed.
- The `e2e` check had already failed on #163 before it was merged.
- Cause: `e2e/harness.js` builds its own `window.api`, separate from `app/renderer/js/tauri-bridge.js`. #163 added `market` to the Tauri bridge and `src-tauri/src/routes.rs`, but not to the harness.
- `window.api.market` was undefined in tests, and the empty `catch` in `loadMarket` (`app/renderer/views/job/job.js`) hid the error, so it looked like a timeout.

## The fix

[PR 203](https://github.com/tlmcguire/fistbump/pull/203), branch `fix/e2e-harness-market`: adds the four `market:*` routes and the `market` group to the harness, and records the merge order. Not merged; CI was still pending when this was written.

Local full run on macOS: 259 passed, 1 failed. The failure, `smoke.spec.js` "the search box suggests before anything is typed", is intermittent and also happens without the fix. It is an app bug (the search panel could reopen after Escape), fixed separately in [PR 204](https://github.com/tlmcguire/fistbump/pull/204), which was not merged and had CI pending when this was added. That session also reported `smoke.spec.js:207` and `currency-search.spec.js:52` as sometimes taking 40–55 s of the 60 s timeout.

## Rule for new bridge channels

A new `window.api` group needs all of: `tauri-bridge.js`, `api.js`, `routes.rs`, the Go route, and **both** places in `e2e/harness.js` (the route map and the client shim). Add an e2e test that exercises it through the UI.

## Your task: merge the open PRs

State checked 2026-12-23 with `main` at `302e6ef`. #164–#202 all conflict with `main`. #203 and #204 do not.

### Order

1. **#203** (harness fix). CI was green before the merge-order commit; needs a review.
2. **#204** (omnibox fix). Update from `main` first; its only `e2e` failure was the market test.
3. **#164** (migration 047)
4. **#165** (plan doc only)
5. Migration PRs, **in exactly this order**: **#175** (048), **#200** (049), **#177** (050), **#191** (051), **#193** (052), **#194** (053)
6. The rest, one at a time: #166, #168, #169, #170, #171, #172, #173, #174, #176, #178, #179, #180, #181, #182, #183, #184, #185, #186, #187, #188, #189, #190, #192, #195, #196, #197, #198, #199, #201, #202

Why the migration order matters: `backend/internal/db/db.go` skips every migration numbered at or below the database's `user_version`. If 050 ships before 048, existing databases never get 048, with no error.

### For each PR

1. Merge current `main` into the branch.
2. Resolve conflicts by **keeping both sides**, usually in `index.html`, `api.js`, `tauri-bridge.js`, `server.go` and `routes.rs`. Check that each block keeps its own closing braces and commas (#163 needed three follow-up commits for this).
3. Add the PR's entries to `e2e/harness.js` (table below), in both the route map and the client shim.
4. Run `node --check app/renderer/js/tauri-bridge.js`, `(cd src-tauri && cargo test)`, `(cd backend && go test ./...)`, `npm test`, `npm run build:go && npm run test:e2e`. The e2e tests do not load `tauri-bridge.js` or `routes.rs`, so they cannot catch errors there.
5. Push, wait for CI to pass, then merge. If a review is required, ask the owner; do not bypass it.
6. Wait for the End-to-end run on `main` to pass before the next merge. A newer push cancels the run in progress.
7. Keep the "Merge order" section of `docs/planned-features.md` current.

No Claude attribution lines in commits or PR descriptions.

### Known breakage to fix

- **#164, `tauri-bridge.js`:** the `item99` object is missing its closing `},` before `adjacent` (fails `node --check`).
- **#164, `routes.rs`:** the `adjacent:mute` match has no `None` arm, so it should not compile. Add one like its neighbours'.
- **#165:** it ticks the Windows/Linux hardware checks although its PR body says they are still to be done. Leave those unticked when resolving the conflict.
- **`item99` (already on `main`):** also has no harness entry. Add it with the first item PR.

### Harness entries

For #164:

```js
// route map
'adjacent:list': () => ['GET', '/v1/suggestions/adjacent'],
'adjacent:mute': () => ['POST', '/v1/suggestions/adjacent/mute', a0],
// client shim
adjacent: group('adjacent', { list: 0, mute: 0 }),
```

For each item PR, with `N` and `slug` from the table:

```js
// route map
'itemN:run': () => ['POST', '/v1/items/slug', a0],
// client shim
itemN: group('itemN', { run: 0 }),
```

| PR | N | slug |
|---|---|---|
| #166 | 98 | keyboard-depth-audit |
| #168 | 100 | sound-cues |
| #169 | 102 | ai-trainer-gig-detection |
| #170 | 103 | scam-posting-heuristics |
| #171 | 104 | more-like-this |
| #172 | 105 | stalled-application-alerts |
| #173 | 106 | skill-gap-trend |
| #174 | 107 | draft-learning-loop |
| #175 | 108 | pipeline-templates |
| #176 | 109 | quiet-company-watchdog |
| #177 | 112 | offer-decision-tracker |
| #178 | 113 | bullet-quantifier |
| #179 | 114 | i18n-expansion |
| #180 | 115 | mascot-states |
| #181 | 116 | commute-hybrid-fit |
| #182 | 117 | per-task-model-routing |
| #183 | 118 | role-family-grouping |
| #184 | 119 | cover-letter-blocks |
| #185 | 120 | tracker-sheets-import |
| #186 | 121 | interview-scheduling |
| #187 | 122 | search-query-optimizer |
| #188 | 124 | culture-red-flag-chips |
| #189 | 125 | demo-mode |
| #190 | 126 | batch-queue |
| #191 | 127 | deadline-portal-notes |
| #192 | 128 | backup-folder-sync |
| #193 | 129 | interview-journal |
| #194 | 130 | multi-track-searches |
| #195 | 131 | search-operators |
| #196 | 132 | resume-layout-templates |
| #197 | 133 | custom-keyboard-shortcuts |
| #198 | 134 | pico-tone-verbosity |
| #199 | 110 | salary-negotiation-prep |
| #200 | 111 | reference-manager |
| #201 | 123 | estimated-pay-band |
| #202 | 101 | theme-hover-focus-audit |
| on `main` | 99 | motion-coverage |

### What these PRs contain

#166 and #168–#202 look like placeholders rather than finished features: a few lines of logic, a one-assertion test and no UI or e2e test, with the plan marked **Shipped** and every box ticked (read in full: #166, #170, #189, #201; the others have the same shape and size). Item 99 on `main` is the same. Merging them does not deliver those features. Their migrations create tables with only `id` and `created_at`, so building the real feature later needs a new, higher-numbered migration; do not edit a merged one.

## Also noticed, not changed

- `pct` in `backend/internal/market/pack.go` rounds negative values toward zero, and the salary line would read "up -3%" if pay fell.
