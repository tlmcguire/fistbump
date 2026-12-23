# Fistbump command line

`fistbump` searches, saves and exports from a terminal or a script. It is a thin client of the **running desktop app**: it talks to the same local backend the app and the MCP server use, with a token you create yourself. It never opens the database and never contacts a job site on its own.

## Set up

1. Build it (not bundled with the app):

   ```bash
   cd backend && go build -o fistbump ./cmd/fistbump-cli
   ```

2. In Fistbump, open **Settings → Connected agents** and create a connection. Pick the permissions the script needs (see [Permissions](#permissions)). Copy the token once; it is shown only at creation.
3. Give the token to the CLI through the environment, never an argument (arguments show up in `ps` and shell history):

   ```bash
   export FISTBUMP_AGENT_TOKEN=fb_...
   ```

4. Keep the desktop app open. The CLI finds it through the connection file the app writes in its data folder (`.agent-endpoint.json`). The folder defaults to the app's own (`~/Library/Application Support/com.fistbump.desktop/fistbump` on macOS, `$XDG_DATA_HOME/com.fistbump.desktop/fistbump` on Linux, `%APPDATA%\com.fistbump.desktop\fistbump` on Windows). Override it with `--data-dir` or `FISTBUMP_USER_DATA`.

## Commands

Every command takes `--format json|table|csv` (default `json`) and `--data-dir`. Flags may come before or after the arguments. Output goes to stdout; messages go to stderr.

| Command | What it does |
| --- | --- |
| `fistbump status` | Checks the app is reachable and shows the connection's name, mode and permissions. |
| `fistbump search "<keywords>"` | Searches with the app's agent search. `--location L`, `--remote`, `--source S` (a connector, `catalog`, `community`, `discovery`), `--limit N` (1–20, default 10), `--hide-saved`. |
| `fistbump save <url>` | Saves a job. See below. |
| `fistbump jobs list` | Lists saved jobs. `--query Q`, `--limit N` (default 50). With `--stage STAGE` (Saved, Applied, Interviewing, Offered, Rejected) it lists Tracker records at that stage instead. |
| `fistbump export` | Exports `--kind jobs`, `applications` or `all` (default `all`). `--out PATH` writes a file (mode 0600, refuses to overwrite unless `--force`). |
| `fistbump help`, `fistbump version` | |

### Saving

`fistbump save` never fetches the posting's page: nothing leaves your computer by surprise. Give it the facts, or the text:

```bash
# Facts you already have
fistbump save https://boards.example.com/acme/123 --company "Acme" --title "Go Engineer" --location Remote

# The posting text, from the clipboard or a file; the app's parser fills in company, title, skills and pay
pbpaste | fistbump save https://boards.example.com/acme/123 --stdin
fistbump save --stdin < posting.txt
```

`save` prints the new job (without the posting text). It is the only command that writes.

### Examples

```bash
fistbump search "platform engineer" --remote --limit 20 --format table
fistbump search "data engineer" --location Boston
fistbump search "go" --source catalog --hide-saved --format csv > fresh.csv
fistbump jobs list --stage Interviewing --format table
fistbump jobs list --query acme | jq '.[].id'
fistbump export --kind applications --format csv --out applications.csv
fistbump export --out backup.json
```

`--hide-saved` drops results whose link matches a saved job (it compares host and path, ignoring query strings and a trailing slash), so it needs the **Jobs** permission. The JSON result reports how many it hid as `hidden_saved`.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | The command ran and failed: a refused permission, a rejected token, a validation error, a file that cannot be written |
| 2 | Usage: unknown command, bad flag, missing token variable, missing arguments |
| 3 | The app is not running or restarted, or it is locked and cannot be unlocked from here |
| 4 | Authentication failed: wrong or missing app password, a lockout, or no way to ask for the password |

A stale connection file from a crashed session is detected and reported as exit 3, not a hang.

## App password (app lock)

If you turned on the app lock (Settings), a locked app answers nothing until the password is given, and the CLI asks for it. It needs a Fistbump that has the agent unlock route; an older one is reported as exit 3.

- **At a terminal** the CLI prompts for the password with echo off, up to three tries, then continues. It talks to the terminal itself (`/dev/tty`), so a piped standard input does not stop the prompt. The prompt is available on macOS and Linux.
- **`--password-stdin`** reads the password from the first line of standard input: `pass show fistbump | fistbump search "go" --password-stdin`. It cannot be combined with `save --stdin`, which also reads standard input.
- **`FISTBUMP_APP_PASSWORD`** is for scripts and CI. It is **less safe**: environment variables are visible to the same user's other processes on some systems and are inherited by child processes. Prefer the prompt or `--password-stdin`.
- With no terminal and neither of the two, the command exits **4** with a message; it never waits.
- A script gets **one** try per run, so a wrong password costs one of the app's free misses, not three.

Where the password is checked: by the app, through the same check the window uses. Its wrong-password wait and lockout apply to the CLI and to the window together (after five misses each further one waits 1 s, doubling to 32 s); a lockout is exit 4 with the app's own message, and the CLI does not retry it.

When the lock is off, nothing changes: no prompt, no extra request. When the lock is on but the window is already open, the app answers normally and the CLI does not ask, as for any connected agent.

What the password gets you: a short session for **this run only**. The app returns a token that is held in memory, tied to your connection token, valid for the app's idle-lock time (15 minutes when that is off), and ended when the command finishes. It never opens the app window, and it is never written to disk or printed. The password is never an argument (so it is not in `ps` or shell history), never printed, never written, and never sent anywhere but the local app.

## Permissions

Permissions are the app's own agent permissions, enforced by the backend, not the CLI. Every attempt is logged in **Settings → Connected agents**, and the app's change feed refreshes open views after a write.

| Command | Needs |
| --- | --- |
| `status`, `search` | any connection (search the private catalog or enabled connectors) |
| `search --hide-saved`, `jobs list`, `save`, `export --kind jobs` | **Jobs** |
| `jobs list --stage`, `export --kind applications` | **Tracker** |
| `export --kind all` | **Jobs** and **Tracker** |

A connection without the permission gets exit 1 and "This connection needs additional permissions". For a read-only script, grant read permissions only; there is no way to widen them from the CLI.

## Privacy

- The connection token is read from the environment, held in memory, never printed, logged or written to disk. Error messages never include it.
- All traffic is to `127.0.0.1` on the app's own port, with the per-launch instance check the MCP server uses, and bypasses any proxy.
- Export files are created with owner-only permissions. They hold your job search, so keep them somewhere private.
- Search by a connector or `discovery` makes the same outbound requests the app's own search makes; `--source catalog` stays on this computer.
- The export is the jobs and Tracker data an agent connection can read. It does not include your resume or settings; use the backup in **Settings** for a full one.

See also [api.md](api.md) and the [user guide](user-guide.md#command-line).
