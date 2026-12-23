# 74. Text-scaling control

**Wave:** unsequenced (backlog, "Brainstorm round 3") · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/text-scaling`
**Depends on:** nothing. Renderer-only; no migration, no backend or Tauri change.

## Goal
A user font-size scale that is independent of the 23 themes and keeps layout intact, for comfortable reading: Small 90%, Default 100%, Large 115%, Larger 130%. It applies before first paint, so nothing flashes, and it works the same in the desktop shell and a browser preview.

## Current state (verified 2026-12-20)
- A `textSize` pref (`small | default | large | larger`) and a Settings > Appearance select already existed, plus the View menu items (bigger, smaller, actual size) in `js/desktop.js`.
- It was applied only through `window.api.setZoom`, the Tauri webview zoom: nothing happened in a browser preview or the e2e harness, and it ran after the bridge loaded, not at first paint.
- Every size in the stylesheets is in `px` (about 3,000 lines of `v3.css` plus `base.css`, `views.css`, themes). Converting them to `rem` would touch nearly every rule and risk every theme.

## Scope
In: apply the scale in CSS from `prefs.js`; a preview line in Settings; zoom-aware room-saving rules for the navigation bar; unit and e2e tests; es/fr/de strings; user guide.
Out: a free-form percentage slider (four steps match the menu items and the saved preference values); per-view scales; changing the OS accessibility font settings.

## Design
- `prefs.js` writes `--text-scale` (0.9, 1, 1.15, 1.3) on `<html>` and `data-text-size` (absent at default). `base.css` has `html[data-text-size] { zoom: var(--text-scale, 1) }` (so Default adds no zoom at all). CSS `zoom` scales type, spacing, borders and fixed `px` sizes together, so no layout rule needs a second set of values and no px spot is left behind.
- `prefs.js` is loaded in `<head>` before the stylesheets finish painting, and the apply step runs immediately, so the scale is in place at first paint. Saved values outside the four allowed ones fall back to Default.
- The `setZoom` call is removed: using both would scale twice. The native window frame (macOS titlebar, window controls) is not part of the page and is untouched; the Windows/Linux HTML titlebar scales with the page as it did under webview zoom.
- Media queries measure the real window, not the zoomed page. A 1200px window at 130% lays out like 923px, so `v3.css` repeats the "narrow" room-saving choices of the bar (hide the wordmark and the shortcut hint, tighter items, minimum omnibox width) under `[data-text-size]`.
- Settings > Appearance: the select, plus a sample sentence and the chosen percentage (`#text-size-pct`). The page itself resizes as the choice changes, so the sample is a live preview.

## Phases & tasks
- [x] `prefs.js` scale, `base.css` zoom, remove `setZoom`.
- [x] Settings preview line; es/fr/de string; bar rules at the larger sizes.
- [x] Unit test (`app/tests/improvements.test.js`) for validation, root scale and fallback.
- [x] e2e (`e2e/text-scaling.spec.js`): each scale sets the root zoom and persists; Settings control; no horizontal overflow on Home, Find, Tracker and Settings at Larger.
- [x] User guide and backlog note.

## Acceptance criteria
- [x] Each of the four sizes sets the root scale; an invalid stored value falls back to Default.
- [x] The choice persists and is applied before first paint.
- [x] Home, Find, Tracker and Settings have no horizontal overflow at 130% in a 1200px window.
- [x] The preview line shows the percentage and the same keys exist in es, fr and de.

## Risks & notes
- CSS `zoom` is supported by WebKit and Chromium (the Tauri webviews) and by current Firefox; where it is not, the control does nothing and the layout stays at 100%.
- Zoom does not change media-query widths; any new breakpoint-driven layout should consider `[data-text-size]` as above.
- Fixed-height containers sized in `vh` scale with the zoom; checked on the four views above, not exhaustively on every dialog.
