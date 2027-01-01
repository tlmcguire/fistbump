![Fistbump](https://raw.githubusercontent.com/tlmcguire/fistbump/main/docs/images/github-banner.png)
# Fistbump v0.12.0
## Search and tracking
- **Find anything you have saved, instantly.** Local full-text search now covers saved jobs and applications, so “that posting from last month” is a keystroke away and works offline.
- **Interview prep, ready when you need it.** Moving an application to Interviewing builds a prep pack from the posting, the tailored resume, company notes and a question bank.
- **Saved searches that survive a dropout.** A saved search started without a connection queues up and runs when you are back, showing a Queued badge until it does.
- **Link checks in every posting.** Link shorteners, free-mail application portals and lookalike company domains are flagged alongside the existing red flags.
## Privacy and data
- **Your written documents are encrypted at rest.** Profile text, experience and education entries, application notes, resumes, tailored resumes and reference notes are sealed with AES-256-GCM under your keychain-held key. Existing clear-text data is sealed once on first start.
- **Backups are sealed too.** Local backups are encrypted under a passphrase you choose, and older unencrypted backups still restore with a note. Exports from another machine cannot read documents sealed under your key.
- **A lock you cannot lock yourself out of.** App lock now hands out a one-time recovery code when you enable or change it, and rotates it after recovery.
## Home, calendar and layout
- **Make Home yours.** Cards and widgets can be dragged and resized, the layout editor is reworked, and optional plugin widgets can be added from Settings → Home layout.
- **Plan time by dragging.** Drag down a calendar day column to set a plan’s start and end, snapped to quarter hours; a click still plans the hour it lands on.
## Motion, themes and accessibility
- **Pure Glass.** An optional theme that lets the macOS window show the system’s Liquid Glass material behind the page (macOS 26 and later; native vibrancy on earlier macOS, a translucent fallback elsewhere). Turn it off in Settings → Appearance, or choose another theme for the solid navigation bar.
- **Motion that moves as one.** View transitions with a morphing navigation marker, animated icons, drag FLIP and count-ups, on a settled spring curve with complete Gentle, None and system reduced-motion support.
- **Calmer and easier to read.** Contrast, focus rings, scrollbars, dialog sizes, toast placement and layout jitter were audited across themes; placeholders, singular and plural labels, and localized money and dates were fixed.
## Under the hood
- **Less waiting.** Home’s gap check asks once per refresh instead of once per job, and background polls pause while the window is hidden.
- **More checks, fewer surprises.** Parser golden-corpus and fuzz tests, an API contract test, gap-latency and installer-size budgets, four-shard end-to-end CI plus a Windows leg, and a CSS audit that reports zero dead rules.
- **A tidier contract.** Unbuilt superseded API routes were struck, resume summary and model-token endpoints were built, and link-shape helpers moved out of the job parser.

[User guide](https://github.com/tlmcguire/fistbump/blob/v0.12.0/docs/user-guide.md) · [Previous releases](https://github.com/tlmcguire/fistbump/releases)
