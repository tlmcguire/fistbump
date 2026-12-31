# Handoff: release v0.11.0

Written 2026-12-25, updated the same day.

## State of main

#230, #231, #232 and #233 are merged; `main` is at `f2d893b7`. Nothing else needs to merge before the release. #233's checks were all green, and `main` has the same files as the commit they ran on. Confirm the workflows on `f2d893b7` itself are green before tagging.

The release notes should cover two bugs fixed here: folder backup wrote an empty database and called it verified, and the desktop app mixed up career tracks and search tracks.

## Your job

1. Open a release PR with the version bump, release notes and README update.
2. Get it merged, then tag `v0.11.0`.
3. Watch CI build the **draft** release, check its assets, and report to the user.

**Do not publish the release.** The user reviews the draft and publishes it. Publishing also offers the update to people who already have the app.

## Rules

- No attribution lines in commits, PR bodies, the tag message or release notes: no `Co-Authored-By`, no "Generated with Claude Code".
- Ask before admin merging anything, the release PR included.
- PR body sections: Summary, Related Issue, Changes, Testing, Screenshots or Example Output, Risks and Follow-Up Work, Checklist.
- Leave the modified files under `.opencode/` out of every commit.
- Do not commit this handoff file.

## 1. Release PR (branch `release/v0.11.0`)

Set 0.11.0 in:

- `package.json`
- `package-lock.json` (two places; `npm version 0.11.0 --no-git-tag-version` does both this and `package.json`)
- `src-tauri/tauri.conf.json`
- `src-tauri/Cargo.toml`
- `src-tauri/Cargo.lock` (the `fistbump` package)

Leave the backend default version as `"dev"`.

**`docs/release-notes.md`** (replace it; CI uses the whole file as the release body)

- Keep it concise: a few themed headings with short bullets, not one line per PR.
- Keep the shape of the current file: banner image, `# Fistbump v0.11.0`, sections, then the user guide and previous releases links. Point the user guide link at `v0.11.0`.
- Source: `git log v0.10.0..main`. It is large (about 590 files). Candidate themes: search (operators, more-like-this, commute and hybrid fit, red flags, pay, search tracks), tracking (Kanban board, deadlines, interviews, offers, journal, references), resume (bullet bank, health score, saved section layouts, cover-letter blocks, Markdown/HTML export), privacy and data (app lock, outbound request log, storage, integrity check, backup drill), and desktop and accessibility (shortcuts, text size, theme scheduling, quiet hours, new languages: Japanese, Portuguese, Polish).
- Check each claim against the code or the user guide before including it. Some items are partial or internal.
- Do not claim per-task model routing has been tried with real models; it is covered by tests only.
- The mascot is **Pico**; use the name.

**`README.md`**: replace the "What's new in v0.10.0" section (near line 9) with a shorter v0.11.0 one that matches the notes. Keep the link to the release notes.

**`docs/planned-features.md`**

- "Current release: v0.10.0" becomes v0.11.0.
- Trim the "Merge order" section once everything in it is merged, keeping the item 43 hardware note.
- "The next migration is 048" looks stale. Check `backend/internal/db/migrations/` and correct it.

## 2. Before tagging

- `npm test`, `(cd backend && go test ./...)`, `cargo test --manifest-path src-tauri/Cargo.toml`
- `node scripts/audit.js` must end with "Audit passed". On a tag, a failed audit blocks the draft.
- All CI workflows green on the merge commit (App, Go, Build, End-to-end).
- The tag build does not wait for End-to-end, so check it yourself.

## 3. Tag

After the release PR merges:

```bash
git switch main && git pull --ff-only
git tag -a v0.11.0 -m "v0.11.0"
git push origin v0.11.0
```

CI (`.github/workflows/build.yml`) fails the draft if the tag does not match `package.json`, `tauri.conf.json` and `Cargo.toml`.

## 4. Check the draft

- Draft exists, titled `v0.11.0`, with the new notes.
- Assets: Windows installer, macOS arm64 and x64 `.dmg`, Linux `.AppImage`, updater signatures and `latest.json`, `fistbump-sbom.cdx.json`.
- Give the user the draft link and point them to `docs/release-checklist.md`. The per-platform manual checks and the installer size numbers are still to do.

## Still open (tell the user; none blocks the tag)

- Item 43 has not been checked on real Windows or Linux hardware.
- Demo data (item 125) is offered in Settings only, not during first-run setup.
- `e2e/tailor-keys.spec.js` has failed once in a full local run, then passed on reruns.
- Not tested: the installed desktop app, the local model, every theme and dialog.
