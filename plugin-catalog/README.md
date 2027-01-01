# Fistbump plugin catalog

This repository supplies the reviewed catalog for Fistbump's Plugins settings. A plugin is a JSON manifest containing commands for supported app views or presets that fill the Find form, and optionally bounded Home widgets.

Start with the [plugin guide](../docs/plugin-sdk.md) and the [working examples](../plugins-example/README.md). Check a manifest with `node plugin-catalog/check-manifest.mjs plugin.json`.

## Submit a plugin or update

1. Add an entry to `catalog.json` with a unique lowercase ID, name, publisher, description, version, `homepage` (a GitHub repository link) and `min_app_version` (the oldest Fistbump release it works with). Optionally add `max_app_version`.
2. Optionally add a preview image under `previews/` (PNG, JPEG, WebP or plain SVG, up to 128 KiB, about 16:9) and point `image` at it.
3. Add one to twelve commands and/or up to twelve declarative Home widgets. Use `view` for a built-in destination, `preset` for search filters, or `links`, `note`, and `stats` for widgets.
4. Open a pull request. Include what the commands do, how to try them, and a link to your project if you maintain one.
5. Increase the version for every update. The app offers each reviewed version as an explicit update and preserves your enabled or disabled setting.

Use `schema.json` to validate the catalog. A single plugin entry can also be saved as a JSON file and opened using **Settings → Plugins → Import plugin JSON**.

## Review and release

A merge approves that version's exact manifest. The catalog carries the manifest inline, so the app never needs to follow a maintainer's branch or repository. Maintainers who publish elsewhere can use `node stage-release.mjs path/to/plugin.json` in a catalog checkout and open a PR from the resulting diff. A release workflow can run the same command and open its PR using the maintainer's fork. The workflow needs write access to that fork and permission to open a PR. Reviewers see the full JSON diff and the user-facing command labels in one place.

Require the Validate plugin catalog check and maintainer review on `main`. Merged releases become available when Fistbump refreshes the catalog. Installed plugins stay on their current version until the user selects Update.

Catalog commands have access to the app's built-in intent types. Presets fill the Find form. Widgets contain only bounded text, links to built-in views, or static statistics. Users enable widgets themselves and submit searches themselves.

The entries published by Fistbump are bundled with the app so an offline installation still offers starter plugins.

## Stats, tags and sorting

The app labels a plugin **Official** only when it is bundled with Fistbump and published by Fistbump. Every other plugin is **Community**: not officially supported by Fistbump, with support handled by its author. Reviewers check each manifest but can't test every combination of plugins.

`stats.json` lives on the `stats` branch and is rebuilt daily by `.github/workflows/stats.yml`, so it never needs a pull request. It holds GitHub stars per plugin repository. Install counts come from an opt-in, anonymous tally: only people who turn on **Count my plugin installs** send a plugin ID and version, and nothing identifies them. The workflow reads the tally from the Fistbump community relay. The app hides a number that is missing. Each plugin needs a `released` date (YYYY-MM-DD) for the newest and oldest sort.
