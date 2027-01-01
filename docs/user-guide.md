# Fistbump user guide

Fistbump is a job application assistant that runs on your own computer. You keep one master resume, and for each job you apply to, Fistbump tells you which skills the posting asks for that your resume does not mention yet, suggests rewrites of the parts that matter, and lets you build a tailored resume you export as a PDF.

Everything stays on your computer. Nothing is uploaded unless you turn on a remote AI provider yourself.

## What Fistbump does

- **One master resume.** Fill in the form, or import a `.pdf`, `.docx`, `.odt`, `.md`, or `.txt` resume you already have.
- **Find a job.** Search Greenhouse, Lever, and Ashby boards (plus custom watchlist boards), paste a job link into the search bar, or paste a posting from any site.
- **See the skill gap.** For every posting, a percentage of the required skills your resume covers, the ones you are missing, and pay/cost-of-living analysis.
- **Tailor the resume.** Fistbump writes suggested changes for that job. You accept, reject, or edit each one before anything changes.
- **Export PDF or DOCX.** Save the tailored resume in 5 PDF styles or as a `.docx` file.
- **Track the application.** Keep every application in one list, compare offers side by side, export CSV or `.ics` reminders, and bulk-manage entries.
- **Make it yours.** Pick from 23 style and seasonal themes (including automatic monthly themes) with full accessibility support.

## Install

The installers are on the releases page: [github.com/tlmcguire/fistbump/releases](https://github.com/tlmcguire/fistbump/releases).

The builds are not signed or notarized, so your computer will warn you the first time. That warning is expected for this release.

### Windows

1. Download the `.exe` installer from the releases page.
2. Open it. Windows SmartScreen shows a blue window saying the app is from an unknown publisher.
3. Click **More info**, then **Run anyway**.
4. Follow the installer. The app installs for your user account, under `AppData\Local\Programs\FistBump`.

### macOS

There are two files. Download the **arm64** one if you have an Apple silicon Mac (M1 or newer, 2020 or later). Download the **x64** one if you have an Intel Mac. You can check by clicking the Apple menu, then **About This Mac**.

1. Open the `.dmg` file.
2. Drag **FistBump** into your **Applications** folder.
3. Open it from **Applications**. The first launch is blocked: macOS says the app cannot be opened because it is from an unidentified developer.
4. Close the message. In **Finder**, right-click (or Control-click) **FistBump** in Applications and choose **Open**.
5. Click **Open** in the dialog that appears. The app opens. You only do this the first time.

### Linux

1. Download the `.AppImage` file from the releases page.
2. Make it executable: right-click it, choose **Properties**, then tick **Allow executing file as program**.
3. Double-click it to run it. If your system opens it with a text editor instead, choose **Run as a Program** from the right-click menu.

If your Linux is missing the libraries the app needs, the message will say which one. Installing `libwebkit2gtk-4.1` (Ubuntu 22.04+, Fedora 36+) usually fixes it.

## First run

Fistbump opens on **Home**. Everything is reached from the bar at the top of the window: **Home**, **Jobs**, **Resume**, the search box, and the gear for **Settings**. Press **⌘K** (or **Ctrl+K**) to jump to the search box from anywhere.

The first time you open Fistbump, Pico walks you through a short setup: bring in your resume, say what kind of work you are looking for, and run a first search. Every step can be skipped — Esc leaves, and the tour shows only once; Settings and the command palette can replay it.

Home shows what needs you today, your next seven days (follow-ups, interviews and closing dates), every job by stage, and new postings that match your target roles. Start with your resume.

**Make Home your own.** Press **Edit layout** at the top right of Home. Every card is listed with **Move up**, **Move down**, **Pin to top** and **Hide**, all plain buttons you can reach with Tab, and each change is announced ("Moved Next 7 days to position 2 of 6"). You can also drag a card by its grip, but dragging is only a shortcut: nothing needs it. Hidden cards wait under **Hidden cards**, each with a **Restore** button, and **Reset to default** puts Home back exactly as it first looked. The greeting card holds the page's heading, so it can move but not hide. Press **Done** or Esc to leave. Nothing changes until you edit, the layout is saved on this computer as you go, and a card added in a later version appears in its usual place instead of being lost.

### 1. Build your master resume

1. Click **Resume** in the navigation bar. The **Ready to tailor?** panel lists what is still missing; click **Add** beside an item to go straight to its field.
2. Fill in your details: name, email, phone, where you live, the kind of work you are looking for.
3. Add each job you have had, with what you did and what came of it.
4. Add your education. Under **Degree layout**, choose **One line per group** (the default) or **Separate lines**. Only degrees from the same known institution with compatible graduation dates and GPAs can share a line.
5. Click **Save as version** if you want a copy to come back to. You can also start from a resume you already have: click **Import file** and choose a `.pdf`, `.docx`, `.odt`, `.md`, or `.txt` file, or click **Paste text** and paste the text of a resume. Saved versions can be compared: choose **Compare** beside a version, pick another saved version, and the word-level changes show side by side — “what changed between the version I sent to Acme and my current master?”. Only saved versions are compared; unsaved edits in the editor are not included, and identical versions say so.

Your master resume is the starting point for every tailored version. Education follows work experience by default. If you previously changed the order, choose **Restore default order** under **Custom sections & section order**.

### 2. Find a job, or paste one

Everything starts in the search box at the bottom of the window:

- **Type a search** to look through Greenhouse, Lever, and Ashby job boards (plus any company boards on your watchlist in **Settings**). The results open with the full search form, where you can add a location and filters.
- **Paste a job link** from Greenhouse, Lever, or Ashby to open and analyze it.
- **Paste or drop the text of a posting** from any site, and it opens in **Paste a job**, ready to preview and save.

In the search results, The **Filters** button opens company, ATS source, industry, work mode, date posted, pay, required skills, fit with your resume, and skills you are missing. Untick **Match with my resume** to search without your resume. Click a result to open the full listing. The **Pay and cost of living** section carries a small **Visual**/**Numeric** toggle: the tables of pay and cost-of-living figures, or a diagram of the monthly pay flow — pay, taxes, take-home, living costs and what is left over — drawn from the same numbers as the tables, so the two views always agree.

Optional semantic ranking: in **Settings → Job search**, turn on **Semantic search (match by meaning)**. The toggle stays greyed out until one of the embedding models above is downloaded, and the setting links you to the download. Fistbump then compares each result with your search on this computer: a "% similar" signal shows next to the fit, the same posting listed on more than one source is folded into one result with both provenances, saved jobs get a **More like this** section, and the job page shows **Related experience** from your resume. Everything is computed locally, results with a semantic score always say which words matched, and with the setting off the ranking is exactly the deterministic one.

Searches you have run before show their last results immediately. When Fistbump has been open a while, it also quietly refreshes your most recent search in the background, so it is up to date when you open it.
Saved jobs are listed under **Jobs**. The list shows up to 25 jobs per page and puts jobs that need your attention first. The tabs filter by stage (Saved, Tailored, Applied, Interview, Offer, and Closed for archived, trashed and rejected jobs). Select jobs in the list or board view to act on them together. In the list, a selection can span pages. Archive keeps the job and its Tracker application. **Remove from active** moves untracked jobs to Trash and archives jobs with applications.

Moving jobs to the Trash, archiving them and moving them between stages happen at once, with an **Undo** notice for a few seconds, including when you select several jobs. To delete jobs permanently, review the confirmation, which lists any linked Tracker applications that will also be deleted.

In Find jobs, **J** and **K** move to the next and previous result, **S** saves the open listing and **T** tailors a resume to it. Rows you have opened say **Viewed**, and **Group by company** gathers a company's openings under its name.

Use **Filters → Location & timing → Distance radius** to find postings within a chosen number of miles. The **Location** field sets the center. Leave it blank to use the location in your resume profile. Enter a U.S. city and state, such as Charleston, SC. Distance is straight-line between Census place points. Postings with no recognized location are excluded while the filter is on.

You can search several places at once. Separate them with commas in the **Location** field — `Boston, NYC` finds postings in either city, and a posting does not have to match every place. Add `Remote` to keep remote postings that have no city of their own. A two-letter part stays with the city before it, so `Columbia, SC` is one place and `Columbia, SC, Boston` is two. Saved searches keep the places exactly as you typed them and re-run the same way. The distance-radius filter replaces the list with a single center.

You can also search by what a job requires. List skills under **Filters → Require skills**, separated by commas — `rust, kubernetes` — and choose **All of them** or **Any of them**. Only postings that name the skills pass, and each result says how many of them it names; postings naming more rank higher. Synonyms count, so `js` finds postings that say JavaScript, and skills the dictionary does not know are matched literally. A skills-only search works: with no keywords, every posting naming your skills is a result.

Pay listed in another currency is understood, not ignored. A result shows the pay as posted with its US-dollar conversion — `€90,000 ≈ $97k` — and hovering the pay says the date of the exchange rates behind the conversion, which ship with the app and are refreshed monthly, never fetched while you search. Pay filters compare in US dollars, so a euro or pound salary is converted before it is checked against your range. When a posting's currency genuinely cannot be worked out — a bare `$` on a listing that is plainly not in the US, say — its pay is shown as listed and left out of pay filters rather than guessed.

Searching again shows what the last search found straight away, with a note saying how old it is, while Fistbump asks the boards again behind it. Your place in the list, the open listing, and the rows you can see do not move when the answer arrives. If there is something new, a **Show** button says how many new matches are waiting. When a search finds only a few postings, Fistbump tries taking off each filter and offers the one that would bring back the most.

Every listing opens the same way, whether it came from a search, a pasted link, or your saved jobs: the place, work mode, pay, and the skills it asks for at the top, then the pay and cost-of-living figures and the full posting. A long posting opens in place with **Read the full posting**, and **Data sources** shows where the pay and cost-of-living figures come from. **Save job** turns into **Tailor resume** on the same button once the job is saved. Tailor's **Back** button returns you to the same listing, results, and scroll position.

After a successful search, use the small bookmark inside the keyword field to save it. Select any entry in **Saved searches** under the search bar to run it again. The bar shows five saved searches by default. Use **Show all** to see the rest. **History** shows recent searches.

Choose the schedule beside a saved search to check it while Fistbump is open. **Home → Search activity** shows the latest check. Open it for results, **Run now**, and recent check history. A posting other saved searches have also seen carries a **Seen in N searches** note that names them and the day it was first spotted, in both the search results and saved jobs. Under **Shortlist**, preview a rule against the latest results or choose to collect future matches by minimum listed pay, resume fit, work arrangement, or explicit clearance status. Remove or restore shortlist entries there.

**Profiles** in Find saves named sets of filters that you can load before searching. A saved search keeps its own filter snapshot. To search several feeds together, choose **Native and imported jobs** and select feeds under **Also search feeds**. The results show the coverage of each selected source.

Enable **Keep scheduled searches running after closing the window** under **Settings → Desktop and shortcuts** to send Fistbump to the system tray on close. Use **Pause scheduled search checks** to suspend checks and keep the schedules. **Quit Fistbump** stops the app and its checks.

Use **Import alert** in Find, or drop a saved LinkedIn, Indeed, or Handshake `.eml` file on the app. Select the job links to keep, fill in any missing title and employer, and choose the private catalog or a collection. Duplicate links preserve the existing catalog record.

Open a result and choose **Dismiss** or press **D** to hide it with a reason. Use **Undo** or **Show dismissed jobs on this page** to restore it. A result appears again if details such as pay or location change. Use **Add to comparison** on up to four results to compare pay, location, work arrangement, deadlines, and resume fit. Click a company name — in search results, saved jobs, or tracker rows — to open the company panel: its site and sources, the boards Fistbump knows for it, your own jobs and applications there with their stages, and a button that searches its open roles with your fit settings.


**Paste a job** can fetch a direct Greenhouse, Lever, or Ashby job link. You can also paste your own copy of the posting text alongside the link. For other sites, paste the posting text and review or enter the job title, company, location, work mode, employment type, deadline, pay, and company website. Preview before saving or sharing. Use **Back to Search** or **Esc** to leave and return to your draft later.

### 3. Read the skill gap

Open a saved job from **Jobs** and its page shows where it stands, the one next step, and how well your resume covers it: a percentage with a word such as **Strong fit**, **Partial fit** or **Weak fit**, and the list of required skills you are missing. Below that it lists the technical and soft skills the posting asks for, marking each as matched or missing.

Next to the percentage, **Why this score** names your strongest evidence and your biggest gap. Each matched skill shows the resume bullet that proves it, with **Open in resume** to jump to it. If Fistbump got something wrong, fix it on the spot: **I have this** counts a skill your resume does not show, **Not a requirement** takes a line the posting did not really ask for out of the score, and **Reset** undoes your corrections. They are kept on your computer for that listing, and the score follows everywhere you see it.

This analysis is done with plain rules on your computer. It never uses AI, so it is instant and it never invents anything.

The comparison is deliberately forgiving, because a resume is not a list of every skill you have. A skill you have under another name still counts: a resume that shows REST also covers API, and a resume that shows Google Analytics covers Analytics. A soft skill your resume does not name ("attention to detail" is the usual one) is listed as **Not mentioned** instead of missing, because resumes rarely list them and they are no evidence against you. The percentage counts the technical skills only.

### 4. Tailor the resume

1. Open the saved job and click **Tailor resume**.
2. Pick the base resume if you want one other than your master resume, and click **Generate suggestions**. Before you generate, the page tells you how many required skills are already on your resume and which gap matters most.
3. Your resume appears as a page with each suggestion in place: added words highlighted, removed words struck through, and a note in the margin saying why. **Accept** it, **Reject** it, or **Edit** it to write your own wording. The whole loop is on the keyboard: **J** and **K** (or the arrow keys) move between changes, **A** accepts, **R** rejects, **E** or **Enter** edits the focused change, **Esc** cancels, and **?** shows or hides the key list. While editing, **Esc** cancels and **⌘/Ctrl + Enter** saves. Nothing changes in your resume until you accept a suggestion.
   - **With a screen reader:** each change is a named group that ends with its state (for example "Experience · Analyst: suggested change, Accepted"), and its buttons are named "Accept change 3", "Reject change 3" and "Edit change 3". While a model writes, the finished sentences of its draft are read out a few seconds apart, never word by word, and the wait screen says what it is doing once. Every decision is announced with the count ("Accepted. 3 of 12 decided"); the last one moves focus to **Build tailored resume**. Saving or cancelling an edit puts focus back on the change, and **Keyboard shortcuts** opens the key list and returns focus when it closes. Screen readers in browse mode keep single letters for themselves: press **Tab** to reach Accept, Reject and Edit on each change, or switch to focus mode to use the letters.
4. When you have decided on all of them, click **Build tailored resume**.
5. The **Changes** tab shows the differences against your base resume, and the **PDF preview** tab shows the PDF exactly as it will be saved.

The **Cover letter & Q&A** panel writes application materials grounded in your master resume: a cover letter, an interview prep sheet, and answers to likely questions. It also drafts three short emails — a post-interview thank-you, a follow-up after silence, and a withdrawal note — with a tone choice (brief, warm, or formal). A follow-up only mentions elapsed time when the job is tracked in the Tracker, and then only from the real application date. Every draft can be edited, snapshotted as a new version, copied, and exported as `.txt` or `.md`.

### 5. Export the PDF

Click **Export PDF**. The file is saved to your Documents folder, and a link appears to show you where it went. If the PDF cannot be made, Fistbump offers to save Markdown instead.

### 6. Track the application

On the job's page, change its **Stage** (Applied, Interviewing, and so on), set a follow-up date, and keep notes; it then appears in Home's next seven days. The full **Tracker** table, with CSV export and offer comparison, is linked from the bottom of **Jobs** and from each job's page. The **Compare offers** button opens the side-by-side dialog: enter a base salary (if it is not listed), a bonus, and equity, and add your own deduction estimates — tax rate, retirement rate, insurance — and Fistbump draws each offer's salary breakdown as a Sankey diagram, its components flowing through deductions to estimated net, all offers at a shared scale. Everything is computed on this machine from the figures you enter and the pay the posting lists; the figures are estimates, not quotes, and **View as table** lists the same numbers. The deduction estimates from the last comparison are the starting point of the next one. **Import CSV** brings an existing list in: pick the file and every row is previewed as ready, duplicate or invalid with the reason before anything is written, and duplicates are skipped unless you tick "import duplicates anyway". Every application is a row with the company, the position, a status, the date you applied, and the next step. Change a status from the dropdown and it saves straight away. You can archive an application to hide it while keeping it, or move a job to the Trash. The clock button on a row opens its activity history — when it was created, how the stage moved, notes as they were added, and which resume was attached — each with a relative time; changes made in bulk are marked as such. Above the table, small charts show how the search is performing: applications per week, response rate per week (applications that reached Interviewing or Offered), a breakdown by role type, and the average days from applying to a first response; **View as table** lists the same numbers.

## Automations

**Automations** in the navigation bar is the control room for everything Fistbump does on its own. The page says it plainly: Fistbump tells you when something needs attention; you decide what happens next. Nothing is ever accepted, tracked, or exported automatically.

### Scheduled searches

Give a saved search a schedule and it checks on its own while Fistbump is open — and in the tray when you keep it running. Set the frequency beside each search, press **Run now** to check on demand, and open a search to see its recent run history. **Pause all scheduled checks** suspends every schedule without deleting it, and **Run due searches when Fistbump starts** catches up on checks that came due while Fistbump was closed. Home's **Search activity** shows the latest checks plus a running total over the trailing seven days — "N new roles across M searches this week" — with a link to manage schedules here.

### Auto-save rules

A rule turns a scheduled check into silent intake. On a search, open its **Auto-save rule**, turn on **Save matching jobs automatically**, and set a minimum resume fit and a maximum number of missing skills. New postings that clear both save themselves into your jobs, badged **Saved automatically**. Intake reuses the connector's dedupe so a job is never saved twice, and at most 20 jobs intake per check. You still decide what to tailor or track.

### Auto-tailor queue

The queue pre-runs tailoring for new high-fit jobs in bulk, so drafts are waiting when you are. Turn on **Queue tailoring for new jobs automatically**, set a minimum fit, and choose an engine. Only jobs a rule intake above the fit threshold queue — at most 10 rounds per check — and an engine falls back to rules when a model is not ready. Every suggestion still needs your decision in the review loop.

### Notifications

Notifications are off until you turn each kind on: **Follow-ups due and interviews coming up**, **New roles found by scheduled searches**, and **Model downloads finishing**. They are delivered by your system, and nothing leaves this computer.

### Webhook (script hooks)

Under **Webhook (script hooks)**, you can wire Fistbump into your own scripts. When a whitelisted event happens — a scheduled search ran, an application changed stage, a suggestion round finished, a model download finished — Fistbump POSTs one small JSON object, `{event, at, data}`, to the address you set, so a menu-bar script, a notes app, or a filter pipeline can react without polling. The payload carries event names and ids only: no resume text, no pay figures. Leave the address empty to keep hooks off. Addresses on this computer need nothing; an address anywhere else needs the acknowledgement ticked, and the last delivery error shows there when a hook fails. **Send test hook** delivers a test event right away so you can check the connection.

### Start at login

Under **Settings → Desktop and shortcuts**, **Open Fistbump at login** keeps scheduled checks running before you arrive. It is off by default, and the registration lives in the system — a Launch Agent on macOS, the equivalent elsewhere — not in this app, so turning it off or removing Fistbump leaves nothing behind.

## AI suggestions

### By default: built-in rules only

Out of the box, suggestions are written by Fistbump's own rules, on your computer, with no model downloaded and nothing sent anywhere. The rules reword and reorder what is already true in your resume. They never add a claim you did not make, and they never write a skill you have not used.

In **Settings**, under **AI suggestions**, **Who writes suggestions** shows which engine is in use. Choose **Built-in rules only** to keep it that way.

### Downloading a local model

You can download a small model that runs on your own computer. In **Settings**, under **AI suggestions** and **Local model**, pick one and download it. Fistbump marks the model that fits your computer's memory with a recommendation and says why — advice only; a model you have chosen is never replaced. While a model writes, suggestions and drafts stream in as they are generated, so you watch progress instead of waiting for the whole thing. The download comes from Hugging Face, so it needs a connection once.

| Model | Download size | Memory it needs |
|-------|---------------|-----------------|
| Qwen2.5 1.5B Instruct (Q4_K_M) | about 1.1 GB | 4 GB of RAM |
| Llama 3.2 3B Instruct (Q4_K_M) | about 2.0 GB | 8 GB of RAM |
| nomic-embed-text-v1.5 (Q8_0) | about 146 MB | 2 GB of RAM |
| nomic-embed-text-v1.5 (Q4_K_M) | about 84 MB | 2 GB of RAM |

The first two write suggestions. The embedding models are different: they are used only for semantic search and never write anything. Q8_0 is the higher-quality default; Q4_K_M is the smaller, faster download. When more than one model of a kind is downloaded, each row has a **Use this model** button — the writing model and the embedding model are chosen independently, and Fistbump uses the one you pick (Q8_0 until you choose otherwise).

The larger model usually writes better suggestions, but it needs a computer with more memory. Fistbump marks a model as too big for your computer if you do not have the memory it needs.

The model is not downloaded with the app, so it does not count towards the installed size. It is stored in the data folder and can be removed from **Settings**.

Once a model is installed, choose **Local model only**, or leave it on **Automatic** to use the model when it is there and the rules when it is not. The model starts the first time you ask for suggestions and stops again after a few minutes of no use.

### Adding a remote provider

This is optional and off until you set it up. In **Settings**, under **Remote provider (optional)**, choose the provider — an OpenAI-compatible API (OpenAI itself, or Ollama or llama.cpp on this computer), Anthropic (Claude), or Google (Gemini) — then enter the address, the model name, and the key, and click **Save provider**. Anthropic and Gemini are spoken natively: no translation proxy is needed, and their hints name the address and model shapes to use. Nothing is sent anywhere until a provider is saved.

What it sends: when you ask for suggestions, Fistbump sends the text of your resume and the text of the job posting to that address, so the provider can write the suggestions. Nothing else is sent, and nothing is sent until you ask for suggestions.

The app saves the key in your system keychain, bound to the provider’s scheme, host, and port. When upgrading from 0.5.x, re-enter your remote key once under **Settings → Remote provider**. Fistbump never reads it back for display. If your computer cannot store the key safely, it is kept for the session only and you enter it again after a restart. Ollama or another provider running on your own computer needs no key at all.

Fistbump contacts public job boards for searches and background refreshes of previously searched boards. Model downloads, remote AI requests, private calendar lookups, bug reports, and community submissions also make network requests when you use those features. The [network call inventory](periodic-external-calls.md) covers scheduled checks.

## Where your data lives

Fistbump keeps everything in one folder:

| Platform | Folder |
|----------|--------|
| macOS | `~/Library/Application Support/fistbump` |
| Windows | `%APPDATA%\fistbump` |
| Linux | `~/.config/fistbump` |

In the app, **Settings**, then **Storage**, shows the folder path and a button to open it. The same section shows how much space the database, the downloaded models, the job search cache and the whole of Fistbump use. Under **Clean up** you can choose what to remove, look at what a preview says would go, and then clear it.

### Backing up

1. Quit Fistbump, so nothing is written while you copy.
2. Copy the whole data folder somewhere safe, such as an external drive or a cloud folder.

Copy the folder back into the same place to restore your resume, saved jobs, applications, and settings. Remote AI keys and private calendar addresses live separately in the system keychain. For a single portable file, Settings → **Full JSON export & import** writes one readable JSON document with everything Fistbump knows — profile, resumes, jobs, revisions, suggestions, tailored resumes, applications, drafts, saved searches, and settings — and **Import JSON…** previews a dry run (counts, conflicts, invalid rows) before restoring atomically. Rows that already exist are skipped, and API keys are never part of the file.

### Uninstalling completely

1. Delete the app:
   - Windows: **Settings**, **Apps**, **Installed apps**, **Fistbump**, **Uninstall**.
   - macOS: drag **FistBump** from **Applications** to the **Trash**.
   - Linux: delete the `.AppImage` file.
2. Delete the data folder listed above, if you want the computer to keep nothing of Fistbump.

## Themes & accessibility

In **Settings**, under **Appearance & accessibility**, you can choose from 12 style themes, 12 monthly seasonal themes with custom offline SVG artwork, or **Auto (Current Month)** so the app automatically matches the current month. The rest mixes with any theme:

- **Day or night**: every theme comes in Night, Darker (the panels turn to dark paper with light ink, for dark rooms) and Day. **Match system** follows your computer's light and dark appearance as it changes.
- **Theme schedule**: switch between a **day theme** and a **night theme** on its own. **Set times** picks when day and night start (night can start after midnight, and a "day" can run overnight if you work nights); **Match system** uses the day theme while your computer is light and the night theme while it is dark. **Also switch Day and Night** turns the page to Day in the day part and to Night (or Darker, if you chose it) in the night part; turn it off to change only the theme. The switch happens on its own at the time you set, with a slow fade (none under Reduce motion), and catches up as soon as you come back to the window after the computer slept. A line under the choice says which theme is on now and until when. Picking a theme by hand from the swatches turns the schedule off, and Settings says so; choose Set times or Match system to turn it on again.
- **Accent color**: the theme's own, or one of six for every theme.
- **Paper**: cream, white, or tinted with the accent.
- **Ink marks**: the hand-drawn underlines, circles and stars, or off.
- **Navigation bar**: at the top of the window (the default) or at the bottom.
- **Motion** offers Full, Gentle (short fades), None, and Match system. Match system responds when your computer’s reduced-motion preference changes. With reduced motion enabled, Windows and Linux use Gentle and macOS uses None.

**Text size** (Small 90%, Default 100%, Large 115% or Larger 130%) scales the whole window together, so type, spacing and layout keep their proportions. A sample line under the setting shows the size and its percentage, the choice is remembered, and it is in place from the first moment the app opens. **Increase contrast** and **Underline links** apply across every theme. The **View** menu has Day or Night, the navigation bar and text size too.

## The menu bar

On a Mac the menu bar follows the usual layout. **File** starts a new search (⌘N), pastes a job posting (⇧⌘N), imports a resume (⌘O) and exports your applications as a spreadsheet (⇧⌘E). **Edit** has Find (⌘F) for the search box on the page you are on. **View** has day or night, the navigation bar, text size and full screen. **Go** moves Back and Forward (⌘[ and ⌘]), to each place (⌘1 to ⌘6) and to the search box (⌘K). **Help** opens this guide, the keyboard shortcuts, and **Report an Issue**. On Windows and Linux the same menus are in the window, with Settings and Quit under File. Those windows are frameless: the titlebar carries the menus and the window buttons, and double-clicking the titlebar maximizes or restores the window.

Use **Cmd+P** on macOS or **Ctrl+P** on Windows and Linux to open the command palette. It includes saved searches, agent approvals, and direct links to Settings.


## Right-click, drag and double-click
Right-click a Tracker row, a job card or row, a link, or selected text for a menu of what you can do there; the same menu opens from the keyboard with **Shift+F10** or the **Menu** key on a focused row. Arrow keys move, **Enter** chooses, **Escape** closes and returns you to the row. Each item runs the same control as the row's own button. Text fields keep your system's cut, copy and paste menu.

Drag a file over the window and a veil names what dropping it will do: a resume (PDF, DOCX, ODT) opens in Resume, an `.eml` job alert in Find, and a text, Markdown or HTML posting in Paste a job. Other files get a calm "can't import this" note. **Escape** dismisses the veil. Double-click a Tracker row or a job in the Jobs list to open it; buttons and menus inside the row still behave as they do on a single click.

## Calendar

**Calendar** in the bar (⌘6) shows your interviews, calls, and follow-ups by week or month. Click an empty hour or choose **Plan an interview** to add one. Set the date and time under **Starts** and **Ends**. New plans start with a one-hour span, and you can set an end up to one week later. The form flags overlaps with other plans or your connected calendar before you save.

Everything stays in Fistbump until you choose otherwise, in **Settings → Calendar**:

- **Add plans to**: the calendar app on this computer (Apple Calendar or Outlook, through an .ics file), Google Calendar, Outlook.com, or ask each time. Open any plan to add it there, or turn on **Add new plans to my calendar**.
- **Check for clashes with my calendar**: paste your calendar's private iCal address (Google Calendar: your calendar's settings, "Secret address in iCal format"; Outlook: Publish calendar; iCloud: Public calendar). Fistbump downloads the feed and uses its event times to detect clashes. It stores the address in your system keychain and checks again about every 15 minutes while the calendar is open. Feed URLs must use HTTPS or webcal, and redirects must stay on the same origin. **Forget my calendars** removes it.
- **Export .ics** on the calendar saves every plan from today on as one file to import anywhere.

## Report an issue

**Help → Report an Issue…** (or **Settings → About**) sends a problem, an idea or a question to the people who make Fistbump. You do not need an account. As you type, reports that look the same are shown; **That's mine** adds your note to one instead of filing another. **What will be sent** shows exactly what goes: no name, email, resume or jobs, and email addresses and phone numbers are removed. If the service cannot be reached, you can copy the report or open it on GitHub.

Search by company to include the expanded public Greenhouse catalog. Broad Greenhouse searches use the curated boards and your watchlist, plus shared boards if enabled.

## Shared job boards and listings

Two switches in **Settings → Job search**, both off until you turn them on:

- **Use boards other people found** adds job boards other Fistbump users shared, and that were checked, to your searches. The list is fetched about once a day.
- **Share the boards I add** sends the name of each board you add to your watchlist (like `lever:netflix`), nothing else. Each one is checked and reviewed before it reaches everyone.

To contribute a posting, open **Paste a job**, preview it, and select **Share with the Fistbump community**. You can also save it to Your jobs. Sharing is optional for each posting.

## Known limits

- **Built-in job search covers Greenhouse, Lever, and Ashby.** You can also add custom Greenhouse, Lever, or Ashby boards in **Settings → Company watchlist**. For employers using a different applicant tracking system, copy the posting text and use **Paste a job**.
- **Skill matching is strongest for technical roles.** The matching looks for skills and keywords in the posting's requirements. For roles that are described mostly in prose, the percentage and the missing list are less precise.
- **The builds are unsigned.** macOS and Windows both warn you the first time you open the app. Updates install themselves: when Fistbump opens it looks for a newer version and, if there is one, asks whether to **Update and restart**. Fistbump then downloads the installer for your computer, closes, puts the new version in place of the old one and opens again; your data is kept. **Not now** asks again next time, and **Don't remind me about this version** skips that version until a newer one comes out. **Settings**, then **Updates**, has the same **Update and restart** button and a switch to stop the question at startup. On a Mac the app must be in Applications (not run from the disk image) to replace itself; otherwise **Open installer** opens the downloaded disk image.


## More job sources

**Source** in Find jobs also offers SmartRecruiters, Recruitee, Workable, Personio, BambooHR and iCIMS (company boards), and the feeds Remotive, Arbeitnow, Himalayas, USAJOBS and Adzuna. They are searched only when you pick them. To search a company on one of those boards, add its board name (for example `recruitee:bunq`) or paste its careers page address under **Settings → Search → Company watchlist**. iCIMS boards are named by their career-site address (`careers-company.icims.com`), so a watchlist entry looks like `icims:careers-company`.

USAJOBS and Adzuna need a free key that you get for yourself. **Settings → Job sources** lists the steps and checks the key when you save it. Keys are kept in your computer's keychain and are sent only to that source. Remotive shows each job a day late, and Adzuna gives only a short part of each description; open the listing for the rest.

LinkedIn, Indeed, Handshake, Glassdoor and ZipRecruiter do not let other apps read their postings, so Fistbump does not open those links. On the posting, choose Apply or View on the company site and paste that address instead, or copy the posting's text and use **Paste**.

## Combined discovery and advanced filters

Choose **Combined discovery** under Source to search supported employer boards and your private catalog together. Add optional feeds, or raise the depth to consider up to 300 or 600 candidates per source. The coverage row shows partial or unavailable sources. Deeper searches can take longer.

For public-web discovery, select **Public web** in Combined discovery. No key is needed. Fistbump sends the query to DuckDuckGo and opens supported employer-board links to check the posting. Coverage reports how many links were verified.

Use **Advanced title query** for expressions like `"security engineer" OR analyst -senior`. Within each alternative, all positive terms must match the title. A minus sign excludes a word or quoted phrase from that alternative. Existing comma-separated keywords keep their usual behavior.

The **Eligibility** filters cover remote hiring region, visa sponsorship, and stated years of experience. Choose how to handle unclear wording. The open listing shows the excerpts used for these filters when available.

To clip a listing from your browser, copy the bookmark address under **Settings → Search → Browser job clipper**. Create a browser bookmark and paste the copied address as its URL. Select the bookmark while viewing a posting to open the link in Fistbump. The desktop app must be installed and registered to open Fistbump links.

## Plugins

Open **Settings → Plugins** or choose **Manage plugins** from **⌘P** or **Ctrl+P**. Fistbump includes Quick navigation, Remote search presets, and Security search presets. Installed plugins add commands to the palette. Search presets fill out Find for your review. Plugins can also offer optional Home widgets, which you add from **Settings → Home layout**.

Use **Check catalog for updates** to refresh the catalog. Use the installed plugin's controls to update, disable, or remove it. You can also import a local JSON manifest. A catalog PR approves the exact manifest for one version, and installed plugins keep their current version until you update them. To make your own, see [Building a plugin](plugin-sdk.md).

## Tailored resumes

**Jobs → Tailored resumes** is every resume you have tailored. Search by job, company or any words in the resume, filter by Applied or Not applied yet, and pick one to see the PDF it would export.

Open a reviewed tailored resume and choose **Export packet** to save a ZIP with the PDF, DOCX, listing snapshot, latest drafts, and a manifest linking the files to their Fistbump records. After you apply, choose **Attach packet** on the Tracker row to store the ZIP you used. **Packet ZIP** downloads the same bytes from your local data.

## Command line

For scripts, the `fistbump` command line searches, saves and exports through the running app, using a token from **Settings → Connected agents**. It never fetches a posting's page and never opens your data on its own. See [cli.md](cli.md).

## Small helpers

- **Commands in the search bar.** Press **⌘K** (**Ctrl K** on Windows and Linux) and type a place, such as "settings" or "tailored", to jump there. With nothing typed, the bar also suggests searches drawn from your resume.
- **Old and changed listings.** A result that has not been touched in two months is tagged **Old listing**, since it may already be filled. A saved listing whose title, place or pay differs from what you saved is tagged **Changed**; hover the tag to see what is different.
- **Follow-up reminders.** Home lists applications that went out a week or more ago and have no next step, so you can follow up.
- **A message for each stage.** On a job's page, **Copy a message for this stage** copies a short note you can paste into an email once the job is Applied, Interviewing or Offered.
- **Fit over time.** A job's fit note says how its score has moved as your resume changed.
- **Sound cues.** Off unless you turn on **Settings → Look and accessibility → Sound cues**. They play a soft tone for milestones only, and never when Motion is set to None.
