# 87. Headless CLI

**Wave:** unsequenced (backlog "Platform & power users") · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/headless-cli`
**Depends on:** the shipped agent connection (MCP server, `backend/internal/agent`, `/v1/agent/*`); for the app-password flow, [#113 app lock] and the agent-unlock PR (#150, stacked on #113). Reads [#125 agent access (item 64)]; see Merge notes.

## Goal
`fistbump search / save / export` for scripting, over the same backend the app uses, with no new way to reach the data: a script gets exactly what a connected agent gets, under the permissions the person granted, and nothing leaves the machine by surprise.

## Current state (verified 2026-12-20)
- `fistbump-core` binds `127.0.0.1:0`, authenticates the host with `FISTBUMP_TOKEN` (removed from the environment at start), and publishes `{port, instance}` to `<data-dir>/.agent-endpoint.json` (`agent.Publish`), removing it on clean exit.
- `/v1/agent/*` is a second, scoped front end. A request needs `X-Fistbump-Instance` (OS-private discovery value, no `Origin`) plus `Authorization: Bearer fb_…`, a connection token created in Settings → Connected agents. `agentAccess` checks the token hash, the connection's mode and scopes, and records an activity row.
- `internal/agent/mcp.go` is the existing non-UI client: reads the descriptor, probes `/v1/agent/instance`, sends the token from `FISTBUMP_AGENT_TOKEN`.
- Agent routes already cover everything the CLI needs: `POST /v1/agent/search`, `GET|POST /v1/agent/jobs` (scope `jobs`), `GET /v1/agent/applications` (scope `tracker`).
- The database is opened by `fistbump-core` alone (`db.Open`); there is no multi-process lock. The app-lock PR (#113) answers `423` on every route while locked, agent routes included.

## Architecture decision
**Thin client of the running app, over the agent connection.** `backend/cmd/fistbump-cli` is a separate `package main` that depends on nothing in `backend/internal` except by copying the descriptor format (a four-line struct). It reads `.agent-endpoint.json`, probes the instance, and calls `/v1/agent/*` with the token from `FISTBUMP_AGENT_TOKEN`.

| | Thin client (chosen) | Self-contained (opens SQLite directly) |
| --- | --- | --- |
| Data safety | The app stays the single writer; no second process touches the file | Two processes on one SQLite file; no lock exists, WAL tolerates readers but background jobs (saved-search schedules, maintenance) write at any time |
| Auth and permissions | Reuses scopes, modes, activity log, revocation, and the app lock (423 → exit 3) | Would bypass all of them; needs the data key from the OS keychain, so a script could read everything the person never granted |
| Secrets | Token in env only; the data key never leaves the app | Must read the data key and decrypt sealed fields |
| Behavior when the app is closed | Fails clearly (exit 3) | Works, but then it re-implements search, parse and dedupe, or links the whole backend |
| Cost | Small, mostly argument handling | Large, and drifts from the app's rules |

The self-contained mode is **not built**: no lock makes it safe, so it does not "fall out cheaply". If it is wanted later it needs a single-writer lock in `db.Open` first, which is its own item.

**Writes.** `save` is the only write and it requires the connection's **Jobs** permission, enforced by the backend (`403 permission_denied` → exit 1). The CLI adds nothing that could widen a grant. A token is never a flag (arguments leak into `ps` and shell history).

**`save <url>` and the network.** The existing import path does not fetch pages (`catalog` import says so; `POST /v1/agent/jobs` parses text). A fetch from the CLI would be an outbound request to a site the person never asked the app to contact, so `save <url>` takes the facts from `--company/--title` or the text from `--stdin` (parsed by the app's parser), and says so when neither is given.

**`export`.** The full JSON export (`GET /v1/export/full`, item 38) is a host route; it also carries the resume and settings, so it is deliberately not exposed to agent connections. `export` therefore pages `GET /v1/agent/jobs` and `GET /v1/agent/applications` (archived included) and writes JSON, or CSV for one kind. `--kind all` is `{exported_at, jobs, applications}`. Agent-readable data only; a full backup stays in Settings.

**`--hide-saved`.** The search endpoint has no saved-state flag on this base (the Find hide-seen work is in flight elsewhere). The CLI fetches saved jobs and drops results with the same normalized link (host + path). It needs the Jobs permission. When the server learns the flag, this can move server-side without changing the CLI's contract.

## App lock (added)
The app lock (#113) gates every route with `423` while closed, agent routes included, and its unlock is one process-wide flag behind the host token (`/v1/lock/*`). The CLI holds neither, and a CLI unlock through that flag would open the window for everyone. So the CLI uses **agent unlock** (#150): `POST /v1/agent/lock/unlock {password}` runs the same `verify` (wrong-password wait and lockout shared with the window) and returns a per-run session token, in memory, bound to the connection token, expiring at the idle-lock time (15 minutes when off), revoked by the Lock button, a password change, or `POST /v1/agent/lock/lock`. It never flips the global flag.

CLI flow: on a `423`, `GET /v1/agent/lock`; if the lock is on and closed, read the password (`--password-stdin`, then `FISTBUMP_APP_PASSWORD`, then a no-echo prompt on `/dev/tty`), unlock, retry the request with `X-Fistbump-Unlock`, and end the session on exit. Lock off or window open: no prompt, no extra request.
- Exit **4** (authentication): wrong password, lockout (`429`, not retried), no password source and no terminal (fails at once, never waits), a session that ended.
- Exit **3** stays "not running", plus "locked" when the app cannot unlock from the CLI (an app without #150).
- A script gets one try; a terminal gets three.
- The prompt uses `syscall` termios on macOS and Linux: no new dependency (`golang.org/x/term` is not in `go.mod`). Windows has no hidden prompt: `--password-stdin` or the environment variable.
- Never an argument; never printed, logged or written; the environment variable is documented as the less safe option.

## Scope
In: the CLI binary, tests, `docs/cli.md`, links from the user guide and API doc.
Out: any UI, migration, or new endpoint; the self-contained mode; fetching posting pages; shell completion; a `--token-file` option (a file is a place for a secret to sit; the environment is enough for scripts and CI secrets).

## Design
- `main.go` (entry), `client.go` (discovery, probe, requests, error mapping), `cli.go` (argument parsing, commands), `output.go` (json/table/csv). `run(args, stdin, stdout, stderr, getenv) int` holds all behavior so tests call it directly.
- Exit codes: 0 ok, 1 error, 2 usage (including a missing token variable), 3 app not running, stale or restarted descriptor, or locked and not unlockable from the CLI, 4 authentication failed (see App lock). Usage errors are raised before any connection attempt.
- Flags may follow positional arguments (`search "go" --limit 5`); Go's `flag` package is wrapped to allow it.
- CSV neutralizes leading `= + - @` like the app's CSV exports. Table collapses whitespace.
- The data folder defaults to the Tauri `app_data_dir` for the identifier `com.fistbump.desktop`, then `fistbump`; `FISTBUMP_USER_DATA` and `--data-dir` override.
- Build: `go build ./cmd/fistbump-cli`. `scripts/build-go.js` stages `fistbump-core` for the installers and is not changed; shipping the CLI inside the app bundle is a separate decision.

## Phases & tasks
- [x] Client: descriptor read, instance probe, stale/restarted/locked handling, error mapping.
- [x] Commands: `status`, `search`, `save`, `jobs list`, `export`; `--format`.
- [x] Go tests: argument parsing and exit codes, output formats, behavior against an `httptest` server with a real descriptor file, app not running, locked, rejected token, permission denied, paging, `--out` safety.
- [x] Checked by hand against a real `fistbump-core` in a scratch data folder (status, save from text and facts, list, export, search with `--hide-saved`, a read-only connection refused, a stale descriptor after the app was killed).
- [x] `docs/cli.md`, user-guide and API links, backlog note.

## API / schema changes
None. No migration, no new route, no renderer or Tauri change (so the four channel files are untouched).

## Acceptance criteria
- [x] `status`, `search`, `save`, `jobs list`, `export` work against a running app and print JSON, table or CSV.
- [x] With the app closed or a stale descriptor, every command exits 3 with a clear message and prints nothing to stdout.
- [x] With the app lock on and closed, the CLI asks for the password (no echo, `--password-stdin`, or `FISTBUMP_APP_PASSWORD`), exits 4 on a wrong password, a lockout or no way to ask, and never opens the app window.
- [x] A connection without the needed permission is refused by the backend; the CLI never prints or stores the token.
- [x] `save` makes no request except to the local backend.
- [x] `gofmt`, `go vet`, `go test ./...`, `npm test` pass.

## Merge notes
- Migrations used: **none**.
- Shared files edited: `docs/api.md` (one paragraph under Conventions), `docs/user-guide.md` (a "Command line" section before "Small helpers"), `docs/planned-features.md` (the backlog bullet only, not the Merge order section). New: `backend/cmd/fistbump-cli/`, `docs/cli.md`, this file.
- **Depends on #113 (app lock) and on the agent-unlock PR (#150, stacked on #113).** Without them the CLI still works against an unlocked app; against a locked app it exits 3. It does not touch `backend/internal`, the renderer, `src-tauri` or `e2e`. It calls agent routes that exist on `main`, plus `/v1/agent/lock*` from #150 for the password flow.
- Interacts with: #113 (app lock): a locked app answers `423`, which the CLI maps to exit 3 and the test `TestLockedAppExitsThree` covers; #125 (item 64, agent access): changes agent route registration and the scope audit, not the paths or payloads the CLI uses. If #125 narrows which routes a scope opens, `docs/cli.md`'s permission table is the one thing to recheck.

## Risks & notes
- The permission table in `cli.md` mirrors scopes on `main`; it is documentation, the backend is the authority.
- A script holding a Jobs token can write; revoke it in Settings → Connected agents like any agent.
