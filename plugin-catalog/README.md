# Fistbump plugin catalog

This repository supplies the reviewed catalog for Fistbump's Plugins settings. A plugin is a JSON manifest containing commands for supported app views or presets that fill the Find form.

## Submit a plugin or update

1. Add an entry to `catalog.json` with a unique lowercase ID, name, publisher, description, and version.
2. Add one to twelve commands. Use `view` for a built-in destination or `preset` for search filters.
3. Open a pull request. Include what the commands do, how to try them, and a link to your project if you maintain one.
4. Increase the version for every update. The app offers each reviewed version as an explicit update and preserves your enabled or disabled setting.

Use `schema.json` to validate the catalog. A single plugin entry can also be saved as a JSON file and opened using **Settings → Plugins → Import plugin JSON**.

## Review and release

A merge approves that version's exact manifest. The catalog carries the manifest inline, so the app never needs to follow a maintainer's branch or repository. Maintainers who publish elsewhere can use `node stage-release.mjs path/to/plugin.json` in a catalog checkout and open a PR from the resulting diff. A release workflow can run the same command and open its PR using the maintainer's fork. The workflow needs write access to that fork and permission to open a PR. Reviewers see the full JSON diff and the user-facing command labels in one place.

Require the Validate plugin catalog check and maintainer review on `main`. Merged releases become available when Fistbump refreshes the catalog. Installed plugins stay on their current version until the user selects Update.

Catalog commands have access to the app's built-in intent types. Presets fill the Find form. Users submit searches themselves.

The entries published by Fistbump are bundled with the app so an offline installation still offers starter plugins.
