# 86. Customizable Home layout

**Wave:** unsequenced (backlog "Brainstorm round 4") · **Phase:** — · **Effort:** S–M · **Status:** Built on branch `feat/home-layout`
**Depends on:** nothing. Renderer-only; no migration, no API change.

## Goal
Let the person pin, reorder or hide Home cards so the dashboard matches how they work. Defaults are unchanged: until someone edits the layout, Home is drawn exactly as before.

## Current state (verified 2026-12-20)
- `app/renderer/views/home/home.js` builds six sections into one 12-column grid (`.home3-grid`): greeting and next step (`hero`), Pico (`scene`), search activity (`activity`), next 7 days (`week`), the pipeline (`pipe`) and new matches (`matches`). Their order is fixed in `render()`. First run (no profile) shows the greeting, Pico, activity and "How Fistbump works" instead.
- Preferences live in `app/renderer/js/prefs.js` (local storage, one object, validated per key against `DEFAULTS`/`ALLOWED`). They are not synced to the backend.
- `js/sortable.js` reorders lists by drag, buttons or Alt+arrows, but has no per-row pin or hide, so Home does not use it.
- There was no widget customization and no registry of Home cards.

## Scope
In:
- A registry of Home cards with stable ids (`js/home-layout.js`), the default order equal to today's layout.
- An **Edit layout** mode on Home: a panel listing the cards with Move up, Move down, Pin to top and Hide, keyboard operable, announced through a polite live region; drag by grip as an enhancement; a Hidden cards list with Restore; Reset to default.
- One validated pref, `homeLayout` = `{order, hidden, pinned}`: lists of ids.
Out:
- Resizing cards, multi-column placement choices, per-card settings.
- Syncing the layout between computers (prefs are local).
- Hiding the greeting card, which holds the page's `h1`.

## Design
- **Registry.** `HomeLayout.register({id, label, after, build?, hide?})`. Built-in cards need no `build`; Home draws them. A card from elsewhere passes `build({state, refresh})` returning its element and `after: "<id>"` for its default position, and Home draws it with no change to the registry's core. Registering an id twice updates it.
- **Merge rule (`HomeLayout.resolve(saved, known)`).** Unknown ids are dropped, duplicates collapse, and a card missing from the saved order is inserted after the nearest card that precedes it in the default order (at the top if none does). Pinned cards lead, in their saved relative order. An empty or invalid value resolves to the default order, nothing hidden. Hidden and pinned sets are intersected with known ids. A newer version's new card therefore appears at its default position and is never lost or duplicated.
- **Pref.** `homeLayout` defaults to `{order: [], hidden: [], pinned: []}` and is stored empty whenever the layout equals the default, so Reset leaves no trace. `prefs.js` gained a small `CLEAN` table: each entry reduces a saved value to a valid one or refuses it (arrays of unique strings, at most 60 ids of at most 64 characters).
- **Edit panel, not per-card overlays.** The panel (`views/home/layout-editor.js`) is an ordered list above the grid. Overlays on the cards would collide with their contents, and some cards (search activity) are empty and hidden by design on most days, so a list is the one place every card can be reached. It stays out of the first-run screen.
- **Keyboard and announcements.** Plain buttons with labels like "Move up, Next 7 days". After a move the focus stays on the same control, or on its counterpart when the card reaches an end. Messages: "Moved {0} to position {1} of {2}", "Pinned {0} to the top", "Unpinned {0}", "Hid {0}", "Restored {0}", "Home layout reset to default". Esc or Done leaves the mode and returns the focus to Edit layout.
- **Drag.** Pointer events on a grip, the row follows the pointer and lands where it is let go; Esc cancels. It calls the same move code as the buttons. It is not focusable and never the only way.
- **Pinned.** Pinned cards form a block at the top; moves cannot cross its boundary, and Unpin returns a card to the top of the free cards.
- **CSS/themes.** Colors come from the existing tokens (`--paper`, `--ink`, `--rule`, `--mark`), so all 23 themes work. The only motion is a dragged row following the pointer, which is direct manipulation, so reduced motion needs no override.
- **i18n.** English text is the key; es, fr and de carry the same 29 new keys, including the `{0}` announcements.

## Phases & tasks
- [x] Registry and merge logic with unit tests (`app/tests/home-layout.test.js`: unknown ids, new cards, duplicates, empty, pinned, pref validation).
- [x] Home registers its six cards and draws them in the resolved order; first run is unchanged.
- [x] Edit panel: move, pin, hide, restore, reset, live region, drag.
- [x] CSS in `v3.css`; es/fr/de strings.
- [x] e2e (`e2e/home-layout.spec.js`): hide, reorder by keyboard, reload keeps it, reset restores the default, a card the layout has never seen, drag.
- [x] User guide paragraph; backlog note.

## API / schema changes
None. No migration. One new local pref, `homeLayout`.

## Acceptance criteria
- [x] With no saved layout Home looks and orders exactly as before.
- [x] Every control works from the keyboard and each change is announced; dragging is optional.
- [x] The layout survives a reload; Reset to default restores the original and stores nothing.
- [x] A card absent from the saved layout appears at its default position; unknown ids are ignored; nothing is duplicated.
- [x] A card registered by other code appears in the editor and on Home without editing the registry.

## Merge notes
- **Migrations used:** none.
- **Shared files edited:** `app/renderer/views/home/home.js` (a `registerCards()` function, a `placeCards()` function, and a few lines in `mount()`/`render()`), `app/renderer/js/prefs.js` (the `homeLayout` default and a `CLEAN` table), `app/renderer/index.html` (two script tags before `home.js`), `app/renderer/styles/v3.css` (one block before the first-run rules), the three locale files, `docs/user-guide.md` and the backlog bullet in `docs/planned-features.md`.
- **Open PRs that add Home cards** (the goal and streak card #133, the daily agenda #119, and any other that appends a section to the grid in `render()`) will not be part of the layout until each registers after both merge: `window.HomeLayout.register({id, label, after, build})`, with `build` returning the card's element. A card appended by hand into the grid would still show, but outside the editor and out of order. Until then those PRs merge cleanly with this one apart from the neighbouring lines in `render()`.

## Risks & notes
- Home's `render()` is touched by several open PRs; the change here is a few lines plus new functions to keep conflicts small.
- A card whose `build` throws is skipped rather than breaking Home.
