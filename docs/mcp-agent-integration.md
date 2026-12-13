# MCP for Fistbump

## Recommendation

Ship Fistbump as a local MCP server for desktop agents. Give an agent permission to search the same catalogs as the app, add jobs it discovers elsewhere to a private catalog, and promote selected results to Saved Jobs. Start with OpenCode and Codex on the same computer as Fistbump. Let the agent use its own web-search or approved provider tools for external discovery. A job seeker can also hand the agent a link or text they are allowed to use. Fistbump handles normalization, matching, deduplication, saving, and optional community submission. [OpenCode MCP setup](https://opencode.ai/docs/mcp-servers) · [Codex MCP setup](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)

A typical request is “Find entry-level security roles within 40 miles of Charleston. Check Fistbump and public employer career pages. Keep the results in my catalog, save the best five, and ask before sharing a board.” By the end of the run, the user can search all imported results again, find the shortlist in Saved Jobs, and see the exact community submission in the approval inbox.

## What the app already has

| Need | Current path | Proposed change |
| --- | --- | --- |
| Search built-in and user-added boards | The Go core searches native connectors and reads the custom ATS watchlist. Community listings are separately fetched and filtered in the renderer. | Provide one shared Go search service that can include native results, community results when enabled, and the private imported catalog. Use the same filters and source labels in the app and MCP. |
| Save an outside listing | The renderer passes supported links through ATS import or parses pasted text and creates a saved job. The saved-job identity index covers source and external ID when present. | Use the same parser and save service for agent imports. Extend external identity across source aliases and keep the private catalog entry linked to the saved job. |
| Share with the community | The desktop UI calls the relay, which validates and rate-limits submissions, queues them in KV, and publishes through a maintainer-reviewed PR. Pending listings are tracked in the renderer. | Reuse review and expiry, make the status visible to the app and agent, and add a link-and-facts submission format for sources without redistribution permission. |
| Keep the app in sync | Several views use renderer events after in-app edits. | Emit a committed-change event from the core and forward it through Tauri so Saved Jobs, Home, Tracker, and search indexes refresh after agent writes. |

Code entry points are [core routes](../backend/internal/api/server.go), [connector search](../backend/internal/api/connectors.go), [job creation](../backend/internal/api/jobs.go), [desktop search and paste](../app/renderer/views/job-parser/job-parser.js), [community UI](../app/renderer/js/community.js), and [community relay](../relay/src/index.js).

## Connection and permissions

Add **Settings → Connected agents** with a connection name, role, optional scope overrides, recent activity, pause, and revoke. Fistbump starts with agent access off. Generate a separate local credential for each connection and show the install command or config for that client's secret handling. The credential identifies a configured client, including all models the client runs with that credential.

| Preset | Runs without a prompt | Needs user approval or a separate grant |
| --- | --- | --- |
| **Search only** | Search enabled catalogs, inspect postings, and list available sources. | Catalog import, saved-job access, personal data, and writes. |
| **Review first** | Search and prepare proposed imports, saves, or edits. | Approve a batch in the Fistbump inbox before executing its writes. Resume and calendar access are separate. |
| **Automate my search** | Import to the private catalog, save jobs, maintain saved searches, and use user-approved boards within per-agent limits. | Community sharing, private resume access, resume export, and any external action need their own grants. |
| **Custom** | Explicit grants for saved jobs, resume drafts, Tracker, private calendar planning, or scheduled runs. | Confirm the exact payload for public sharing, external messages or applications, and other disclosure. Allow preapproved community rules later only if the rules name the source, data fields, and batch limit. |

An agent can drive the ordinary workflow from search through shortlist, tailored draft, follow-up reminders, and tracking. Sending an application or message leaves the device and belongs to a later integration with an approved provider. It needs a dedicated tool and approval for the exact recipient, listing, text, and attachment. App reset, account credentials, arbitrary network requests, and arbitrary file access belong outside the MCP surface.

## Transport and boundary

- Bundle a `fistbump-mcp` stdio helper using the official Go SDK. The agent client launches it and the helper forwards typed calls to the running core over the existing loopback architecture. Keep one core process in charge of each data directory. The helper starts no database, writes only protocol messages to stdout, and returns a clear “Open Fistbump” error when the desktop backend is down. [Go SDK transports](https://github.com/modelcontextprotocol/go-sdk/blob/main/docs/protocol.md)
- Add a dedicated agent route group with separate credential validation. The main desktop protocol uses an ephemeral bearer and includes settings, credentials, storage cleanup, and other broad operations. Keep that bearer in the host. A scoped agent token can call only registered operations, even if it reaches other addresses on the same listener. Use loopback-only binding, request-size and rate limits, current grants checked on each call, and revocation that also invalidates pending approvals. [Core startup](../backend/cmd/fistbump-core/main.go) · [MCP tool guidance](https://modelcontextprotocol.io/specification/2025-11-25/server/tools)
- Use typed JSON inputs and outputs. Treat listing HTML, text, and metadata as untrusted job data. They can contribute facts to a result and cannot grant permissions or determine the destination of a write. Any review ticket binds an immutable payload to the connection, expires, and is approved from the app. A caller cannot approve its own request. Log operation, connection, effect, and affected IDs while omitting tokens, private posting URLs, and resume contents. Add job-data reset and retention coverage for credentials, approvals, catalogs, and audit records.
- Defer off-device operation until local behavior is established. ChatGPT web requires a reachable HTTPS server or supported Secure MCP Tunnel. A later remote profile should get its own OAuth-scoped endpoint, explicit enrollment, and the same permission and approval checks. The local backend stays on the machine. For scheduled runs when the app is closed, first introduce a single-owner background service and use the same grants, job limits, activity feed, and pause control. [ChatGPT connection options](https://developers.openai.com/plugins/deploy/connect-chatgpt)

## The private catalog and community sharing

Keep three independent choices for each discovery. **Add to catalog** makes it searchable. **Save job** adds it to the user's shortlist and can preserve a snapshot past expiry. **Request community share** stages a separate outbound payload. The default is private. Saving or promoting an entry must never publish it.

Add a SQLite catalog for imported listings and an associated source registry. Source types are a supported ATS board, an approved feed or API, and an external import collection. An external collection keeps imported results and can have a saved external query for the agent to rerun. A bare LinkedIn or Indeed URL is an import source label, not a native live connector.

Store source and canonical employer/apply URLs, provider listing ID when known, title, company, location, posted or close date, discovery and verification timestamps, and any explicitly supplied excerpt or licensed text. Prefer employer ATS identity when available, then a provider's stable ID or a normalized listing URL. Keep aliases and original attribution while stripping known tracking parameters without discarding parameters that identify the listing. If the identity is uncertain, surface a possible match. Use idempotency keys and transactions for repeat imports and promotion, and honor prior trash decisions. Search active catalog records with the same query as native boards. Keep expired results out of default search without removing saved jobs or Tracker records.

| Discovery source | First supported workflow |
| --- | --- |
| Public employer career page or supported ATS | Agent finds the listing. Fistbump validates supported board identifiers through existing connectors and uses the official apply URL where available. Keep adding a board separate from sharing it. |
| LinkedIn, Indeed, Glassdoor, Handshake | Accept links or permitted facts the user supplies, permitted search results, approved APIs or licensed feeds, and underlying employer URLs. Direct automated access and bulk collection are restricted by the respective terms. Treat discovery, retrieval, and republication permissions as separate questions. Keep account-only and campus-only details private. [LinkedIn](https://www.linkedin.com/legal/user-agreement) · [Indeed](https://www.indeed.com/legal?hl=en) · [Glassdoor](https://www.glassdoor.com/about/terms/) · [Handshake](https://joinhandshake.com/legal/tos/) |
| Source eligible for public sharing | Show the exact payload, default to a public employer URL and factual metadata, and submit to the relay for moderator review. Share a board and a listing independently. Update relay validation, catalog verification, pruning, and app rendering together because the current listing route requires posting text. Accept posting text only with a separate redistribution basis. [Relay implementation](../relay/src/index.js) |

## First release and acceptance

1. Add the shared private catalogue and import and promotion services. Expose typed tools such as `search_jobs`, `get_job`, `list_sources`, `preview_external_import`, `import_external_jobs`, and `save_job`. Add `add_catalog_source` once supported-board and external-collection validation are in place.
2. Ship the local helper with **Search only** and **Review first**. Return stable IDs, pagination, source coverage, and per-source failures. A preview or a search can still contact enabled providers, so show which sources are queried.
3. Enable local automation, add the community approval and relay path, then extend to resume fit and tailoring, Tracker, exports, and scheduled searches through dedicated tools. Keep permission to read a master resume separate from using Fistbump's fit calculator or creating a draft locally.
4. Verify with OpenCode and Codex on macOS, Windows, and Linux. From either agent, search built-in boards, import a permitted external job into the private catalog, find it in the normal app search, save it, and see the UI refresh. Repeat the calls concurrently and confirm one catalog entry and one saved job. Cover approval refusal, a revoked token, an unreachable provider, an expired listing, conflicting writes, restart and reset, and instruction-like listing text. Confirm that a public share is queued only after approval and that the submitted payload has no resume, tokens, or private URLs.

## Try the first implementation

1. Open **Settings → Connected agents**, enter a name, then choose **Search only**, **Review first**, or **Search, import, and save**. Create the connection and copy its OpenCode configuration. Add the `fistbump` entry under `mcp` in your OpenCode settings.
2. In another stdio client, use the generated executable as the command, with arguments `mcp --data-dir <data-directory>`. Pass the generated token as `FISTBUMP_AGENT_TOKEN` through that client's local configuration. Leave Fistbump running.
3. Ask the agent to search native boards, then import a permitted external listing. Search again with `source: "catalog"`, call `save_catalog_job` with its catalog ID, and check **Jobs → Saved**. In the desktop search form, choose **Imported listings** to browse the same private catalog.
4. Revoke a connection in Settings when you are done. Create a new connection to change its permission level.

### Review-first workflow

1. Ask the agent to call `propose_external_job` for a private import. It can set `save_job: true` to propose importing and saving together. For a listing already in the catalog, it can use `propose_catalog_save`.
2. Open **Agent approvals** from the navigation bar or Home, then open the proposal and approve or decline it. The proposal shows the agent name, listing fields, and any supplied text.
3. The agent can call `get_approval_status` with its proposal ID. Approval returns the new catalog or saved job ID. Pending proposals expire after 24 hours, and revoking a connection cancels its pending proposals. For up to 20 local imports, `propose_external_job_batch` groups requests in Agent approvals. Reuse the same request key and payload on retries. Select individual jobs in the group to approve or decline. Community sharing and permanent deletion keep their own review actions.

Direct imports store the supplied facts and optional text locally. Repeated imports use the normalized listing URL, and repeated saves return the existing job. Direct provider integrations and off-device connections remain future milestones.


### Share a listing with the community

1. Ask a **Review first** or **Search, import, and save** connection to call `propose_community_share` for an existing catalog ID. If the catalog URL needs query parameters, supply a public employer or job link with a path and no query parameters.
2. In **Agent approvals**, review the public link and job facts. **Approve and send** sends those fields to the existing community moderation queue. The private posting text stays in the catalog.
3. If the relay is unavailable, the approved proposal stays in the inbox until it expires. **Retry submission** uses the same approved payload. The agent can call `get_approval_status` to see whether the relay queued the listing or had already seen it.

The community relay must be deployed with metadata-only listing support before this flow can send submissions. For a Greenhouse, Lever, or Ashby company board, use `propose_community_board`. Approval submits the board for validation and community review through the existing board relay.


### Work with native search results and company boards

- Use `get_source_job` with the source, board, and external ID returned by `search_jobs`. Automation connections can use `save_source_job`. Review-first connections can use `propose_source_job_save`, which saves the reviewed listing snapshot after approval.
- Use `list_sources` to inspect supported connectors and your private watchlist. Automation connections can add a supported company board using `watch_source_board`. Review-first connections can request it with `propose_watch_source_board`. Private watchlist additions and community board shares are separate actions.

Automation connections can use `import_external_jobs` and `save_catalog_jobs` for batches of up to 20. If any item is invalid, none of that batch is written. Review-first connections propose individual imports or saves through the approval inbox.

### Manage a job search through MCP

Open **Settings → Connected agents**, choose a job-source preset, and expand **Additional permissions** for the actions you want the client to perform. **Edit permissions** updates an existing token. Connections created under the earlier workflow preset retain those grants until edited. Call `check_connection` from the client to verify its token and see the active grants. The connection row shows when an authenticated request last reached Fistbump.

| Workflow | Tools to start with |
| --- | --- |
| Search and organize | `search_jobs`, `create_saved_search`, `list_saved_searches`, `run_saved_search`, `list_saved_jobs`, `update_saved_job`, `batch_update_saved_jobs` |
| Search with a semantic signal | `semantic_search` — the deterministic search, scored locally for semantic similarity to the query. Each listing carries `semantic_score` (0 to 1) and the query words behind it when an embedding model is installed; the order stays deterministic. Needs the **Semantic search** permission; `503 ai_unavailable` without a model |
| Evaluate a posting | `preview_pasted_job`, `get_saved_job`, `analyze_saved_job_fit`, `get_master_resume` |
| Tailor a resume | `start_resume_revision`, `get_resume_revision`, `accept_resume_suggestion`, `create_tailored_resume`, `update_tailored_resume`, `export_tailored_resume` |
| Prepare the application | `create_application_draft` saves a cover letter, answers, or interview prep. It can use supplied content or Fistbump’s local rules. |
| Track and follow up | `create_application`, `update_application`, `create_calendar_event`, `export_application_follow_up`, `export_applications` |
| Remove records | `propose_record_deletion` stages up to 20 saved jobs or one Tracker record. The desktop inbox lists the exact jobs and linked applications before deletion. |

Use `preview_resume_import` and `apply_resume_import` to bring a resume into Fistbump from pasted text or file contents.

Resume revision tools default to Fistbump’s rules engine and can use an installed local model. Exports return a filename, content type, encoding, and content. Markdown, CSV, and ICS use plain text. PDF and DOCX use base64. The client decides how to save the returned content.

An example request is “Find five entry-level security roles near Charleston. Save three, check them against my resume, tailor and export a resume for the best match, prepare a cover letter, and put a follow-up on my calendar for Tuesday at 10 a.m. Leave the Tracker record at Saved until I submit the application.”

Community submissions and permanent deletion of saved jobs and Tracker records use the approval inbox. Employer application submission, employer messaging, native search integrations for additional providers, remote MCP connections, and runs while Fistbump is closed require separate integrations.

### Find jobs on Indeed and import job alerts

**Indeed.** In Fistbump, create a connection and select **Claude Desktop** in the setup dialog. Merge the generated `fistbump` entry into `mcpServers` in your Claude Desktop configuration. Restart Claude Desktop, then connect Indeed through Claude’s Connectors menu using your Indeed account. Fistbump must be open. [Indeed connector instructions](https://docs.indeed.com/mcp) · [Claude Desktop local MCP setup](https://support.claude.com/en/articles/10949351-getting-started-with-local-mcp-servers-on-claude-desktop)

Try “Use Indeed to find five entry-level security jobs near Charleston. Add the relevant ones to my private Fistbump catalog, keeping the Indeed listing link and including the employer application link if you find it. Shortlist the best two.” A Review first connection requests approval for each import or save. An automation connection can import and save its shortlist directly. Include only details the provider permits you to retain.

**LinkedIn and Handshake.** Give your connected agent the text or HTML of a job alert you chose to share. Ask it to call `preview_job_alert`, match the returned links to the job titles and companies in the alert, and use the usual import or proposal tools. The preview extracts direct LinkedIn, Indeed, and Handshake posting links locally. Opaque email redirects need the direct posting link from the site. Handshake imports stay private. [LinkedIn job alerts](https://www.linkedin.com/help/linkedin/answer/a511279) · [Handshake job alerts](https://support.joinhandshake.com/hc/en-us/articles/218693388-Saving-Job-Searches-and-Receiving-Job-Alerts)

Search with `source: "catalog"` and, optionally, `discovery_source: "linkedin"`, `"indeed"`, or `"handshake"`. Imported search results keep the original posting link and show the employer application link when supplied. A newly saved job uses that employer link when available.

### Save an external search as a collection

An automation connection can call `create_external_collection` with a name, a provider (`web`, `indeed`, `linkedin`, or `handshake`), and reusable search criteria. Pass the returned `collection_id` when importing or proposing a listing. An existing catalog job can belong to several collections. Use `change_external_collection_members` to add or remove it without editing its details.

Use `list_external_collections` to retrieve a collection’s criteria and counts. An agent can reuse those criteria with its configured provider or with alerts you supply, then import new results into the same collection. A provider label records where to look. Fistbump itself searches the collected results. The active count reflects known closing dates and the catalog’s age cutoff.

Choose a collection from **Jobs → Find → Filters → Source**, or pass `source: "catalog"` and `collection_id` to `search_jobs`. You can pin that filtered search in the app or via `create_saved_search`. A Review first connection proposes imports into an existing collection. The approval shows the destination. Removing a collection removes its grouping and saved criteria while keeping the imported listings and saved jobs.

### Combined discovery and repeat checks

Use `search_jobs` with `source: "discovery"` to combine native boards and the private catalog. Set `include_community: true` to include published community listings, or choose `source: "community"` to search them separately. Fistbump groups exact posting or application links and reports which sources completed, returned partial results, or could not be reached. The combined search currently checks up to 100 candidates from each source group before merging. Use `discovery_feeds` to add selected feeds to that search, such as `["remotive","usajobs"]`. Feeds needing a key report that in coverage. A partial status can mean more results are available at a source. A shared employer and title do not automatically make two requisitions duplicates.

Find and MCP support employment type, optional related-title expansion, and clearance filters. Choose **Explicitly none** to require a posting to say clearance is unnecessary, or **Not stated** to browse postings without an identified requirement. Levels represent the strongest stated requirement. Public Trust is listed separately. Classifications come from listing text, so check the employer posting before relying on one.

A pinned search can show new and updated results since its previous check. Use **Schedule** beside a saved search to run it every 6 hours, 12 hours, day, or week while Fistbump is open. The latest check is available on Home, beside the saved search, and through `get_scheduled_search_result`. In the app, open a check to run it now or see its recent history. Scheduled checks cover Fistbump sources and imported results. They do not run an external agent or use its credentials.

To collect local alert files, enable **Settings → Connected agents → Job alert inbox**, use **Show Data Folder**, and copy exported or forwarded `.eml` alerts into `job-alerts`. Fistbump creates the folder on its first check. The inbox stores recognized job links and import timestamps. Use `list_job_alert_inbox` with the **Manage saved searches and alerts** permission and import the postings you want to keep. `preview_job_alert` also accepts original email contents on demand. Email account sign-in and background checks after the app closes require separate integrations.

Use `verify_catalog_job` to check a posted closing date or query a supported employer board from a stored application link. Known closed listings drop out of catalog search. Saved jobs remain accessible. A missing date, unsupported board, or temporary provider failure does not establish that a listing is closed.
