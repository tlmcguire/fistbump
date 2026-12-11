![Fistbump](https://raw.githubusercontent.com/tlmcguire/fistbump/main/docs/images/github-banner.png)

# Fistbump v0.7.2

## Start fresh

- **Reset Fistbump from Settings.** Open **Settings → Your data → Storage → Reset app and data** and type `RESET` to confirm. Fistbump removes the local data it stores, including resumes, saved jobs, applications, search history, preferences, connected calendars, saved API credentials, and downloaded models. It then restarts with default settings. Files you exported outside the app are kept.
- **Reset from the startup error screen.** If Fistbump cannot open its database, you can start over without opening Settings.

## Fixes

- Saving or removing a USAJOBS or Adzuna key keeps the other provider’s saved credentials.
- Backup export reports failed reads, and restoring a master resume brings back its skills. Settings now spells out what the JSON import can restore.
- You can clear remembered search suggestions even when the recent search list is empty.

[User guide](https://github.com/tlmcguire/fistbump/blob/v0.7.2/docs/user-guide.md) · [Previous releases](https://github.com/tlmcguire/fistbump/releases)

---

# Fistbump v0.7.1

A small fix release.

- **Theme names no longer overlap.** In **Settings → Appearance and accessibility**, long theme names such as the seasonal palettes now wrap under their swatch instead of running into each other.

- **JavaScript no longer counts as TypeScript.** A posting that requires TypeScript now shows it as *Not listed, but you list JavaScript* (half credit) instead of a skill you have. Listing TypeScript still covers JavaScript.

---

# Fistbump v0.7.0

This release makes searching faster and calmer, adds many more places to find jobs, and gives you one place for every resume you have tailored.

## Find jobs

- **Search answers sooner.** A search you have run before shows its last results at once while fresh ones load, and new matches wait behind a **Show** button instead of shifting the list.
- **More places to look.** Search SmartRecruiters, Recruitee, Workable, Personio and BambooHR, plus the remote and European job feeds Remotive, Arbeitnow and Himalayas. USAJOBS and Adzuna work with a free key of your own, set up in **Settings → Job sources**. These are searched only when you pick them.
- **Links from LinkedIn, Indeed and Handshake.** Fistbump does not read those sites. It follows a LinkedIn Apply link to the company's own page, and otherwise tells you how to get there.
- **Easier to scan.** Results you have opened are tagged **Viewed**, new arrivals are tagged **New**, and **Group by company** gathers a company's openings together. Old listings and saved listings whose pay, title or place has changed are tagged too.
- **Keyboard shortcuts.** **J** and **K** move through results, **S** saves one and **T** tailors a resume to it.
- **Progress while you wait.** The loading screen counts boards read and matches found so far.
- **Better matching.** Capital letters and spacing no longer matter, and more spellings of common titles are recognised.

## Your resumes

- **Tailored resumes library.** **Jobs → Tailored resumes** lists every resume you have tailored. Search by job, company or any word in the resume, filter by stage, and preview the PDF before you export, copy or delete it.
- **Why this score.** Fit now names your strongest evidence and biggest gap, links each match to the bullet behind it, and lets you correct a skill it missed. Missing skills can be added to your resume in one step.
- **Fit over time.** A job's page says how its fit has moved as your resume improved.
- **A clearer Tailor sidebar.** The score is shown once, with more room around each part.

## Staying on top of things

- **Undo instead of asking.** Trashing, archiving and moving jobs happens at once, and an **Undo** notice follows. Deleting for good still asks first.
- **Follow-up reminders.** Home lists applications that went out a week ago with nothing planned.
- **A message for each stage.** Copy a short follow-up, thank-you or offer reply from a job's page.
- **Commands in the search bar.** Press **⌘K** and type "settings" or "tailored" to jump straight there.

## Look and feel

- **Smoother motion.** Screens, lists, dialogs and notices move more consistently, rows fade out when they leave, and nothing moves when you choose Motion: None.
- **Sound cues.** Optional soft tones for milestones. Off until you turn them on in Settings.
- **Fixes for Windows.** No console window stays open after launch.
- **Plainer wording** in many messages and labels.

[User guide](https://github.com/tlmcguire/fistbump/blob/v0.7.0/docs/user-guide.md) · [Security policy](https://github.com/tlmcguire/fistbump/blob/v0.7.0/docs/security-policy.md) · [Previous releases](https://github.com/tlmcguire/fistbump/releases)
