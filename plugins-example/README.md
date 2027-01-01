# Example plugins

Working Fistbump plugins to copy from. Each folder holds one `plugin.json`.

| Folder | Shows | Command kinds |
| --- | --- | --- |
| [`daily-review`](daily-review/plugin.json) | Navigation shortcuts and a declarative Home links widget | `view`, `links` |
| [`contract-presets`](contract-presets/plugin.json) | Search presets that fill the Find form | `preset` |
| [`template`](template/plugin.json) | A blank starting point with one of each command kind | `view`, `preset` |

## Try one

1. Open **Settings → Plugins → Import plugin JSON** and choose a `plugin.json`.
2. Press **Ctrl/⌘ P** and type a command's label or keyword.
3. Disable or remove it from **Installed** in the same screen.

Imported plugins are marked **Local import**. They run nothing: a plugin is data that points at
commands the app already has or bounded Home widget content, so these samples make no network requests
and read no files. Enable a plugin-provided widget from **Settings → Home layout → Home widgets**.

Check a manifest before importing it:

```bash
node plugin-catalog/check-manifest.mjs plugins-example/daily-review/plugin.json
```

The full guide, including every field, the allowed views and presets, and how to submit to the
catalog, is in [docs/plugin-sdk.md](../docs/plugin-sdk.md).
