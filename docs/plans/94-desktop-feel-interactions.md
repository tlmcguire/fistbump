# 94. Desktop-feel interactions

**Wave:** unsequenced (from the native-feel audit) · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/desktop-feel`
**Depends on:** nothing.

## Goal
Finish the three "desktop feel" audit bullets: context menus beyond links, a file-drop affordance, and double-click to open.

## Current state (verified 2026-12-21)
Most of this already landed on main in `c5ad5f5` (`feat(ui): context menus, drop veil and double-click to open`), so the backlog wording ("zero `dblclick` handlers") was stale:
- `app/renderer/js/context-menu.js`: one shared menu (role `menu`/`menuitem`, arrow/Home/End, Escape returns focus, click-out/blur/scroll close, Menu key and Shift+F10, native menu kept on inputs/textareas/selects/contenteditable, plugin items via `Fistbump.contextMenu`). Resolvers for links, Tracker rows, job cards/rows and selections.
- `app/renderer/js/desktop.js`: drop veil keyed to the dragged file's MIME type, drop routing, and a `dblclick` handler that opens Tracker rows and Jobs rows/cards while ignoring buttons, links, inputs and selects.
- E2E: `e2e/context-menu.spec.js`, `e2e/desktop-feel.spec.js`.

## Scope (this item: the remaining gaps)
- Menu: optional `icon` glyph on items; Tracker rows gain **Copy Company**; job cards/rows gain **Open Posting in Browser** and **Copy Link** when the job has an address (`data-url`, set from `apply_url`/`listing_url` in the Jobs list builders).
- Drop veil: now `aria-hidden` decoration with a separate polite live region (`#drop-live`); **Escape** dismisses it; types nothing can import (images, archives, …) show "Can’t import this kind of file" and a calm toast on drop; the destination (Resume nav, Find tab, Paste tab) is outlined through `body[data-drop-dest]`. The veil still never takes the pointer.
- Strings in es/fr/de with identical keys; user-guide section; e2e for the veil, text-drag exclusion, Escape, unsupported type and the job-card menu.
Out:
- Titlebar maximize toggling (item 43).
- A `dblclick` on saved-search chips: a single click already runs the search, so a second click would run it twice.
- Find-tab result cards (in `job-parser.js`, which has open uncommitted work); they keep their link menus and the generic selection menu. Adopting the shared menu for Kanban cards (#135) only needs their `data-job`/`tr[data-id]` markers or a new resolver.

## Merge notes
Migration: none. Renderer-only. Shared files edited: `app/renderer/js/context-menu.js`, `app/renderer/js/desktop.js`, `app/renderer/styles/v3.css`, `app/renderer/views/jobs-list/jobs-list.js` (two attributes), locale files es/fr/de (appended near "Copy Title and Company"), `docs/user-guide.md`, `docs/planned-features.md` (backlog notes only). `tracker.js` and `job-parser.js` are untouched.
