# Building a Fistbump plugin

A plugin adds commands to Fistbump's command palette (**Ctrl/⌘ P**) and can add optional, declarative widgets to Home. It is a single JSON file. It contains no code, so installing one cannot run anything, read your files or reach the network. Each command does one of two things the app already knows how to do:

- **Go to a view.** A shortcut to Home, Find, Saved jobs, Tracker, Calendar, the resume Library or the agent inbox.
- **Load a search preset.** Fill the Find form with filters. The person still presses Search.
- **Add a Home widget.** Provide bounded links, a note, or static statistics. The person chooses whether to add it in **Settings → Home layout**.

Two working examples live in [`plugins-example/`](../plugins-example/README.md), with a blank `template/`. You can build, test and submit a plugin from this page alone.

## Quick start

1. Copy `plugins-example/template/plugin.json` to a new folder and edit it.
2. Check it:
   ```bash
   node plugin-catalog/check-manifest.mjs path/to/plugin.json
   ```
   The checker applies the same rules as the importer and names every problem.
3. In Fistbump, open **Settings → Plugins → Import plugin JSON** and choose the file. It appears under **Installed** as **Local import**.
4. Press **Ctrl/⌘ P** and type a command's label or one of its keywords. For a widget, open **Settings → Home layout → Home widgets** and choose **Add**.
5. Change the file and import it again. Re-importing the same `id` needs a higher `version`; remove the old copy first to reuse a version while you iterate.
6. When it works, [submit it to the catalog](#publishing).

## The manifest

```json
{
  "id": "daily-review",
  "name": "Daily review shortcuts",
  "description": "Jump to the places you check every morning.",
  "publisher": "Your name",
  "version": "1.0.0",
  "released": "2026-12-19",
  "homepage": "https://github.com/your-name/your-plugin",
  "min_app_version": "0.8.0",
  "commands": [
    {"id": "tracker", "label": "Check the application tracker", "keywords": ["standup"], "view": "tracker"}
  ],
  "widgets": [
    {"id": "daily-links", "label": "Daily links", "type": "links",
     "items": [{"label": "Open the tracker", "view": "tracker"}]}
  ]
}
```

| Field | Required | Rule |
| --- | --- | --- |
| `id` | yes | Lowercase words joined by hyphens, up to 64 characters. Unique in the catalog. |
| `name` | yes | 1 to 80 characters. |
| `description` | yes | 1 to 350 characters. Say what the commands do for the person installing it. |
| `publisher` | yes | 1 to 80 characters. |
| `version` | yes | `MAJOR.MINOR.PATCH`, numbers only. |
| `released` | yes for the catalog | `YYYY-MM-DD`. |
| `homepage` | yes for the catalog | A GitHub repository link (`https://github.com/owner/repo`, optional path), up to 200 characters. |
| `min_app_version` | yes for the catalog | The oldest Fistbump release it works with. |
| `max_app_version` | no | The newest release it works with. Must not be below the minimum. |
| `image` | no | `previews/<name>.png`, `.jpg`, `.webp` or `.svg` in the catalog repository. Up to 128 KiB, about 16:9. |
| `commands` | no | Zero to twelve commands; if present, it needs at least one. |
| `widgets` | no | Zero to twelve Home widgets; if present, it needs at least one. A manifest needs at least one command or widget. |

The whole file must stay under 16 KiB. Unknown fields are rejected.

### Commands

| Field | Required | Rule |
| --- | --- | --- |
| `id` | yes | Same format as the plugin `id`. Unique within the plugin. |
| `label` | yes | 1 to 80 characters. This is what the palette shows. |
| `keywords` | no | Up to ten words or phrases of up to 80 characters, no commas. The palette matches what someone types against the label and these. |
| `view` | one of | `home`, `find`, `list`, `tracker`, `calendar`, `library` or `approvals`. |
| `preset` | one of | A search preset, below. |

A command has exactly one of `view` or `preset`.

### Home widgets

A widget is an optional card on Home. It is not enabled merely by installing a plugin: the person adds
it from **Settings → Home layout → Home widgets**, then can drag, hide, pin, or resize it like any other card.
Widget ids are unique within the plugin. The optional `after` field names a card id for its default position.

| Field | Required | Rule |
| --- | --- | --- |
| `id` | yes | Same format as the plugin `id`, unique within the plugin. |
| `label` | yes | 1 to 80 characters. |
| `description` | no | Up to 160 characters shown beside the widget heading. |
| `type` | yes | `links`, `note`, or `stats`. |
| `after` | no | A card id for the default position; otherwise the widget goes at the end. |
| `text` | for `note` | 1 to 500 characters of plain text. |
| `items` | for `links` and `stats` | One to six bounded items. |

A `links` item has a `label` and a `view` (`home`, `find`, `list`, `tracker`, `calendar`, `library`, or
`approvals`). A `stats` item has a `label` and a string `value`. Widgets never execute code, fetch a URL,
or read application data; `stats` values are the plugin author's static text, not a live data feed.

### Search presets

All fields are optional. Anything you leave out is left as the person has it.

| Field | Values |
| --- | --- |
| `keywords` | Up to ten terms to search for. |
| `exclude` | Up to ten terms that remove a job. |
| `location` | Free text, up to 120 characters. |
| `work_mode` | `""`, `Any`, `Remote`, `Hybrid`, `On-site` |
| `employment_type` | `""`, `full_time`, `part_time`, `internship`, `contract`, `unknown` |
| `clearance` | `""`, `none`, `unknown`, `no_stated`, `required`, `unspecified`, `public_trust`, `confidential`, `secret`, `top_secret`, `ts_sci`, `polygraph` |
| `source` | `""`, `greenhouse`, `lever`, `ashby`, `discovery`, `catalog`, `community` |
| `require_pay` | `true` to keep only postings that state pay. |
| `radius_miles` | Whole number, 0 to 5000. |

`plugin-catalog/schema.json` is the machine-readable form of these tables.

## What a plugin cannot do

This is deliberate. Plugins are reviewed data, so that people can install community plugins without trusting their author with their resume, job list or machine.

- No scripts, shell commands, webhooks or file access. A hook that runs a program when something happens is not something a plugin can ask for.
- No network requests. Samples carry no addresses except their GitHub page, and a test enforces it.
- No reading or writing your data. A command opens a screen or fills a form; the person acts.

If you need something more, build it in the app: see [the in-app extension surface](#the-in-app-extension-surface).

## How installs, updates and removal behave

- A **catalog** plugin is installed at an exact version. A new version is offered as an update; installed plugins stay put until the person chooses Update. Their enabled or disabled setting carries over. Disabling a plugin also removes its Home widgets; enabling it makes them available to add again.
- A **local import** is marked as such and was not reviewed. A local import cannot silently replace a catalog plugin with the same `id`, and the reverse is refused too.
- A plugin can be disabled (its commands leave the palette and its widgets are removed) or removed (the manifest is deleted) from **Settings → Plugins → Installed**. Both take effect at once.
- A plugin whose `min_app_version` or `max_app_version` excludes the running release will not install.

## Publishing

1. Add your entry to `plugin-catalog/catalog.json` (see `plugin-catalog/README.md` for review and release). Give it a `released` date and a `homepage`.
2. Run `node plugin-catalog/validate.mjs`. It checks for duplicate ids, missing previews and a version that did not increase when the entry changed.
3. Open a pull request saying what the commands do and how to try them.

A merge approves that exact manifest. Bump `version` for every later change.

## The in-app extension surface

Contributors to Fistbump itself, and anyone customizing a build, can reach a small registry at `window.Fistbump` ([`app/renderer/js/extensions.js`](../app/renderer/js/extensions.js)). Catalog plugins do not use it, and nothing loads third-party scripts into the app, so this is not a way to ship a plugin. The widget registry is in-app only too; catalog plugins use the declarative widget format above.

Every `add` returns a function that removes the item. Each change fires a `fistbump:extensions` event on `window`.

```js
// Design tokens: a colour, a length or a curve. Not a rule, a url() or an @import. Kept across launches.
Fistbump.tokens.set({ "--radius-sm": "10px" });   // returns the names it accepted
Fistbump.tokens.get();
Fistbump.tokens.reset();                          // back to the theme's own values

// A command in the palette and the search box. `go` receives the app.
const off = Fistbump.commands.add({
  id: "ext:open-tracker", label: "Open the tracker", words: "applications pipeline",
  go: app => app.go("tracker"),
});
off();                                            // removes it

// An item at the end of a menu in the Windows/Linux menu strip: file, edit, view, window or help.
Fistbump.menu.add("help", { id: "ext:status", label: "Project status", accel: "", run: () => {} });

// An item in the right-click menu. `when` decides, per target element, whether to show it.
Fistbump.contextMenu.add({
  id: "ext:copy-title", label: "Copy job title",
  when: target => !!target.closest("[data-job]"),
  run: target => navigator.clipboard.writeText(target.closest("[data-job]").textContent.trim()),
});

// A trusted Home widget. `build` receives {state, refresh} and returns an element.
// Home adds the card id and widget class; the person can still arrange and resize it.
const offWidget = Fistbump.widgets.add({
  id: "ext:custom-note", label: "Custom note",
  build: () => {
    const section = document.createElement("section");
    section.className = "paper";
    section.textContent = "A custom Home widget";
    return section;
  },
});
offWidget();                                     // removes it and cleans up its layout entry
```

Token names must look like `--name` (lowercase letters, digits, hyphens, up to 48 characters) and values are limited to 120 characters. Names are listed in `app/renderer/styles/tokens.css`. An item needs a string `id`; adding the same `id` again replaces it. A Home widget id uses lowercase words joined by hyphens, and its `build` callback is required.

To try these, open the app's developer console and paste a snippet. They last until you remove them or reload.
