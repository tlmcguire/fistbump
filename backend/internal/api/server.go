// Package api serves the backend's HTTP API on loopback, behind a per-launch bearer token.
package api

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
	"github.com/tlmcguire/fistbump/backend/internal/analyze"
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/discover"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
	"github.com/tlmcguire/fistbump/backend/internal/logos"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
	"github.com/tlmcguire/fistbump/backend/internal/plugins"
	"github.com/tlmcguire/fistbump/backend/internal/secure"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// jobFetcher is the part of the Greenhouse client the API uses, so tests can pass a fake.
type jobFetcher interface {
	FetchJob(ctx context.Context, board, jobID string) (connectors.Posting, error)
}

// jobSearcher is the part of the Greenhouse client the search route uses, so tests can pass a fake.
type jobSearcher interface {
	Search(ctx context.Context, q connectors.Query, boards []string) (connectors.SearchResult, error)
}

// logoFinder is the part of the logos package the logo route uses, so tests can pass a fake.
type logoFinder interface {
	Logo(ctx context.Context, site, board string) (logos.Logo, error)
}

// Config is what main.go and tests pass to New. Fields are exported so other packages can set them.
type Config struct {
	DB         *sql.DB
	Greenhouse jobFetcher
	Lever      jobFetcher
	Ashby      jobFetcher
	Searcher   jobSearcher
	Logos      logoFinder
	DataDir    string         // where the database and other app data live, for the storage report
	Caches     []CacheClearer // emptied by storage cleanup
	Token      string         // per-launch bearer token from FISTBUMP_TOKEN
	Version    string

	AgentInstance string // per-launch agent discovery value

	// DataKey seals the personal-intelligence tables (32 bytes). Empty means a random key for this run
	// only, which suits tests; the app always passes its stored key. DataKeySource names where it came from.
	DataKey       []byte
	DataKeySource string

	// Engines write resume suggestions. Rules is filled in when left nil, so a zero Config works.
	// Remote and Local are filled from the fields below when left nil.
	Engines ai.Engines
	// Remote is the OpenAI-compatible client the AI routes configure. Nil means a new, empty one.
	Remote *ai.Remote
	// Local runs llama-server. Nil means no local engine (tests, or a build without the binary).
	Local *ai.Local
	// Downloads fetches models into DataDir. Nil means a new manager for DataDir.
	Downloads *ai.Downloads
	// PDF turns resume Markdown into a PDF titled after fileName (the download name, extension
	// included). Without it, PDF export fails and offers Markdown.
	PDF func(markdown, fileName string) ([]byte, error)
	// PDFStyled turns resume Markdown into a PDF using a named style ("classic", "modern", etc.).
	PDFStyled func(markdown, fileName, style string) ([]byte, error)
	// Outbound is the "What left my machine" log (item 69). Nil means a log over DB.
	Outbound *outbound.Log
	// BaseContext is the parent of every background round. Cancel it to stop them at shutdown.
	// Nil means context.Background().
	BaseContext context.Context
}

// Server holds the dependencies handlers need. Handlers are methods on it so they can reach them.
type Server struct {
	lock              appLock
	communityListings func(context.Context) ([]communityListing, error)
	db                *sql.DB
	store             *store.Store
	intel             *store.Intel
	dataKeySource     string
	gh                jobFetcher
	lever             jobFetcher
	ashby             jobFetcher
	search            jobSearcher
	// progress is the search the app is watching, if any. Reading it reads memory only.
	progress          atomic.Pointer[connectors.Progress]
	scheduleWake      chan struct{}
	discoveryPages    discoveryPages
	pluginCatalogHTTP *http.Client
	pluginPreviews    sync.Map
	pluginStatsMu     sync.Mutex
	pluginStats       map[string]plugins.Stat
	webHTTP           *http.Client
	// discoverVerify and discoverHTTP let tests stand in for the board readers and the careers page fetch.
	discoverVerify discover.Verifier
	discoverHTTP   *http.Client
	// The newer ATS readers, the aggregator feeds and the person's own keys for them (sources.go). Keys stay in memory.
	sourcesMu  sync.RWMutex
	atsClients map[string]*ats.Client
	feeds      *feeds.Client
	feedKeys   feeds.Keys
	logos      logoFinder
	dataDir    string
	caches     []CacheClearer
	token      string
	version    string
	// parse and analyze are parser.Parse and analyze.Run; tests swap them for fixed results.
	parse     func(raw string) parser.Result
	analyze   func(job models.Job, m models.Master) analyze.Result
	rounds    *roundRunner // background suggestion rounds, see revisions.go
	remote    *ai.Remote
	local     *ai.Local
	engines   ai.Engines
	downloads *ai.Downloads
	// renderPDF makes the PDF for the export routes; tests swap it for a fake.
	renderPDF       func(markdown, fileName string) ([]byte, error)
	renderPDFStyled func(markdown, fileName, style string) ([]byte, error)
	handler         http.Handler // the mux wrapped in middleware, built once in New
	// events is the server-sent-events bus (item 14); busDone closes when the
	// base context is canceled at shutdown, so open streams exit cleanly.
	events  *eventHub
	busDone chan struct{}
	// webhook is the outbound hook dispatcher (item 39): bus events in, one JSON
	// POST per whitelisted event out, fire-and-forget with one retry.
	webhook *webhookDispatcher
	// integrityMu keeps an integrity check from running beside a repair (item 70, integrity.go).
	integrityMu sync.Mutex
	// digestMu guards digestChecked, the last time the scheduler looked at the weekly digest (item 97).
	digestMu      sync.Mutex
	digestChecked time.Time
	// outLog is the "What left my machine" log (item 69).
	outLog *outbound.Log
}

// route pairs a mux pattern ("METHOD /path/{wildcard}") with its handler.
type route struct {
	pattern string
	h       handlerFunc
}

// routes lists the routes that are built. Each one replaces its 501 stub in New.
func (s *Server) routes() []route {
	return []route{
		{"GET /v1/health", s.health},
		{"GET /v1/lock", s.lockStatus},
		{"POST /v1/lock/enable", s.lockEnable},
		{"POST /v1/lock/unlock", s.lockUnlock},
		{"POST /v1/lock/lock", s.lockNow},
		{"POST /v1/lock/change", s.lockChange},
		{"POST /v1/lock/disable", s.lockDisable},
		{"POST /v1/lock/recover", s.lockRecover},
		{"GET /v1/agent-connections", s.agentConnectionList},
		{"POST /v1/agent-connections", s.agentConnectionCreate},
		{"PUT /v1/agent-connections/{id}", s.agentConnectionUpdate},
		{"DELETE /v1/agent-connections/{id}", s.agentConnectionDelete},
		{"GET /v1/agent-approvals", s.agentApprovalList},
		{"GET /v1/agent-approvals/count", s.agentApprovalCount},
		{"GET /v1/agent-activity", s.agentActivityList},
		{"POST /v1/agent-approvals/{id}", s.agentApproveOrDecline},
		{"GET /v1/agent-shares/{id}", s.agentSharePayload},
		{"POST /v1/agent-shares/{id}/receipt", s.agentShareReceipt},
		{"GET /v1/catalog/collections", s.catalogCollectionList},
		{"POST /v1/catalog/alerts/preview", s.previewDesktopAlert},
		{"POST /v1/catalog/alerts/import", s.importDesktopAlert},
		{"POST /v1/catalog/{id}/save", s.catalogSave},
		{"POST /v1/connectors/watchlist", s.agentWatchBoard},
		{"POST /v1/connectors/discover", s.connectorsDiscover},
		{"GET /v1/connectors", s.connectorList},
		{"POST /v1/connectors/greenhouse/fetch", s.greenhouseFetch},
		{"GET /v1/connectors/search/progress", s.searchProgress},
		{"GET /v1/connectors/sources", s.sourcesStatus},
		{"PUT /v1/connectors/sources/keys", s.setSourceKeys},
		{"POST /v1/connectors/sources/test", s.testSource},
		{"POST /v1/connectors/location-radius", s.locationRadius},
		{"POST /v1/search/feedback", s.searchFeedback},
		{"GET /v1/search/local", s.searchLocal},
		{"GET /v1/applications/{id}/prep", s.appPrep},
		{"GET /v1/connectors/greenhouse/categories", s.categoryList},
		{"PUT /v1/connectors/greenhouse/categories/{category}", s.categoryUpdate},
		{"GET /v1/connectors/greenhouse/logo", s.companyLogo},
		{"GET /v1/intelligence", s.intelligenceGet},
		{"DELETE /v1/intelligence", s.intelligenceForget},
		{"GET /v1/intelligence/brief", s.intelligenceBrief},
		{"PUT /v1/intelligence/learning", s.intelligenceLearningPut},
		{"PUT /v1/intelligence/skills", s.intelligenceSkillPut},
		{"DELETE /v1/intelligence/skills/{id}", s.intelligenceSkillDelete},
		{"PUT /v1/intelligence/preferences", s.intelligencePreferencePut},
		{"DELETE /v1/intelligence/preferences/{id}", s.intelligencePreferenceDelete},
		{"POST /v1/intelligence/feedback", s.intelligenceFeedback},
		{"PUT /v1/intelligence/mutes", s.intelligenceMutePut},
		{"DELETE /v1/intelligence/mutes/{id}", s.intelligenceMuteDelete},
		{"PUT /v1/intelligence/wins", s.intelligenceWinPut},
		{"DELETE /v1/intelligence/wins/{id}", s.intelligenceWinDelete},
		{"POST /v1/intelligence/wins/{id}/use", s.intelligenceWinUse},
		{"POST /v1/intelligence/wins/{id}/dismiss", s.intelligenceWinDismiss},
		{"PUT /v1/intelligence/career", s.intelligenceCareerPut},
		{"GET /v1/intelligence/packet", s.intelligencePacket},
		{"GET /v1/intelligence/explain/{id}", s.intelligenceExplain},
		{"GET /v1/intelligence/stories/{id}", s.intelligenceStories},
		{"POST /v1/intelligence/export", s.intelligenceExport},
		{"POST /v1/intelligence/import", s.intelligenceImport},
		{"GET /v1/digest", s.digestGet},
		{"POST /v1/digest/generate", s.digestGenerate},
		{"GET /v1/storage", s.storage},
		{"POST /v1/storage/cleanup", s.storageCleanup},
		{"GET /v1/integrity", s.integrityGet},
		{"POST /v1/integrity/check", s.integrityCheck},
		{"POST /v1/integrity/repair", s.integrityRepair},
		{"GET /v1/outbound-log", s.outboundLogList},
		{"POST /v1/outbound-log", s.outboundLogReport},
		{"DELETE /v1/outbound-log", s.outboundLogClear},
		{"GET /v1/connectors/greenhouse/link", s.greenhouseLink},
		{"GET /v1/connectors/link", s.greenhouseLink},
		{"GET /v1/saved-search-schedules", s.savedScheduleList},
		{"GET /v1/saved-searches/{id}/schedule", s.savedScheduleGet},
		{"PUT /v1/saved-searches/{id}/schedule", s.savedSchedulePut},
		{"POST /v1/saved-searches/{id}/schedule/run", s.savedScheduleRun},
		{"GET /v1/saved-searches/{id}/schedule/history", s.savedScheduleHistory},
		{"GET /v1/saved-searches/{id}/shortlist", s.savedShortlistGet},
		{"PUT /v1/saved-searches/{id}/shortlist/rule", s.savedShortlistRulePut},
		{"POST /v1/saved-searches/{id}/shortlist/preview", s.savedShortlistPreview},
		{"PUT /v1/saved-searches/{id}/shortlist/dismiss", s.savedShortlistDismiss},
		{"GET /v1/search-profiles", s.searchProfilesList},
		{"POST /v1/search-profiles", s.searchProfileCreate},
		{"PUT /v1/search-profiles/{id}", s.searchProfileUpdate},
		{"DELETE /v1/search-profiles/{id}", s.searchProfileDelete},
		{"GET /v1/saved-searches", s.savedSearchList},
		{"POST /v1/saved-searches", s.savedSearchCreate},
		{"PUT /v1/saved-searches/{id}", s.savedSearchUpdate},
		{"PUT /v1/saved-searches/{id}/rules", s.savedSearchRulesPut},
		{"POST /v1/saved-searches/{id}/mark-seen", s.savedSearchMarkSeen},
		{"DELETE /v1/saved-searches/{id}", s.savedSearchDelete},
		{"GET /v1/resume", s.resumeGet},
		{"PUT /v1/resume/profile", s.profilePut},
		{"GET /v1/resume/experiences", s.experienceList},
		{"POST /v1/resume/experiences", s.experienceCreate},
		{"PUT /v1/resume/experiences/{id}", s.experienceUpdate},
		{"DELETE /v1/resume/experiences/{id}", s.experienceDelete},
		{"GET /v1/resume/education", s.educationList},
		{"POST /v1/resume/education", s.educationCreate},
		{"PUT /v1/resume/education/{id}", s.educationUpdate},
		{"DELETE /v1/resume/education/{id}", s.educationDelete},
		{"POST /v1/resume/import", s.resumeImport},
		{"POST /v1/resume/import/apply", s.resumeImportApply},
		{"POST /v1/resume/summary", s.resumeSummary},
		{"GET /v1/resume/preview", s.resumePreview},
		{"GET /v1/resume/audit", s.resumeAudit},
		{"GET /v1/resume/health", s.resumeHealth},
		{"POST /v1/resume/export", s.resumeExport},
		{"GET /v1/career-tracks", s.trackList},
		{"POST /v1/career-tracks", s.trackCreate},
		{"PUT /v1/career-tracks/{id}", s.trackRename},
		{"DELETE /v1/career-tracks/{id}", s.trackDelete},
		{"GET /v1/resumes", s.resumeList},
		{"POST /v1/resumes", s.resumeCreate},
		{"GET /v1/resumes/{id}", s.resumeGetOne},
		{"GET /v1/resumes/{id}/diff", s.resumeDiff},
		{"PUT /v1/resumes/{id}", s.resumeUpdate},
		{"DELETE /v1/resumes/{id}", s.resumeDelete},
		{"GET /v1/plugins", s.pluginsInstalled},
		{"GET /v1/plugins/catalog", s.pluginCatalog},
		{"POST /v1/plugins", s.pluginInstall},
		{"PUT /v1/plugins/{plugin}", s.pluginToggle},
		{"DELETE /v1/plugins/{plugin}", s.pluginRemove},
		{"GET /v1/settings", s.settingsGet},
		{"PUT /v1/settings", s.settingsPut},
		{"GET /v1/connectors/greenhouse/boards/{board}/jobs/{job_id}", s.greenhouseJob},
		{"POST /v1/connectors/greenhouse/import", s.greenhouseImport},
		{"POST /v1/jobs/parse", s.jobParse},
		{"POST /v1/jobs", s.jobCreate},
		{"GET /v1/jobs", s.jobList},
		{"GET /v1/companies/{name}/overview", s.companyOverview},
		{"POST /v1/jobs/delete-preview", s.jobDeletePreview},
		{"POST /v1/jobs/batch", s.jobBatch},
		{"GET /v1/jobs/{id}", s.jobGet},
		{"GET /v1/jobs/{id}/similar", s.jobSimilar},
		{"GET /v1/jobs/{id}/similar-applications", s.jobSimilarApplications},
		{"GET /v1/jobs/{id}/semantic-related", s.jobSemanticRelated},
		{"PUT /v1/jobs/{id}", s.jobUpdate},
		{"DELETE /v1/jobs/{id}", s.jobDelete},
		{"POST /v1/jobs/analyze", s.jobAnalyzeText},
		{"POST /v1/jobs/analyze-batch", s.jobAnalyzeBatch},
		{"POST /v1/jobs/compare", s.jobCompare},
		{"POST /v1/jobs/{id}/analyze", s.jobAnalyze},
		{"POST /v1/cost", s.costAnalyze},
		{"GET /v1/suggestions/adjacent", s.adjacentSuggestions},
		{"POST /v1/suggestions/adjacent/mute", s.adjacentMute},
		{"GET /v1/market/pack", s.marketPack},
		{"GET /v1/market/occupation/{soc}", s.marketOccupation},
		{"POST /v1/market/signals", s.marketSignals},
		{"POST /v1/market/refresh", s.marketRefresh},
		{"POST /v1/cost/compare", s.costCompare},
		{"POST /v1/jobs/more-like", s.jobsMoreLike},
		{"GET /v1/model-routing", s.modelRouting},
		{"POST /v1/jobs/{id}/archive", s.jobArchive},
		{"GET /v1/bullets", s.bulletList},
		{"POST /v1/bullets", s.bulletCreate},
		{"POST /v1/bullets/skills", s.bulletSkills},
		{"POST /v1/bullets/suggest", s.bulletSuggest},
		{"PUT /v1/bullets/{id}", s.bulletUpdate},
		{"DELETE /v1/bullets/{id}", s.bulletDelete},
		{"POST /v1/bullets/{id}/insert", s.bulletInsert},
		{"POST /v1/jobs/{id}/unarchive", s.jobUnarchive},
		{"POST /v1/jobs/{id}/trash", s.jobTrash},
		{"POST /v1/jobs/{id}/restore", s.jobRestore},
		{"GET /v1/answers", s.answerList},
		{"GET /v1/answers/match", s.answerMatch},
		{"POST /v1/answers", s.answerCreate},
		{"GET /v1/answers/{id}", s.answerGet},
		{"PUT /v1/answers/{id}", s.answerUpdate},
		{"DELETE /v1/answers/{id}", s.answerDelete},
		{"GET /v1/jobs/{id}/drafts", s.draftList},
		{"POST /v1/jobs/{id}/drafts", s.draftCreate},
		{"PUT /v1/jobs/{id}/drafts/{did}", s.draftUpdate},
		{"DELETE /v1/jobs/{id}/drafts/{did}", s.draftDelete},
		{"POST /v1/drafts/{id}/decision", s.draftDecision},
		{"GET /v1/applications/{id}/references", s.referenceList},
		{"POST /v1/applications/{id}/references", s.referenceCreate},
		{"PUT /v1/references/{id}", s.referenceUpdate},
		{"DELETE /v1/references/{id}", s.referenceDelete},
		{"GET /v1/offers", s.offerList},
		{"PUT /v1/offers/{id}/deadline", s.offerDeadline},
		{"POST /v1/offers/{id}/negotiation-sheet", s.negotiationSheet},
		{"GET /v1/events/stream", s.eventsStream},
		{"GET /v1/events", s.eventList},
		{"POST /v1/events", s.eventCreate},
		{"PUT /v1/events/{id}", s.eventUpdate},
		{"DELETE /v1/events/{id}", s.eventDelete},
		{"GET /v1/applications", s.appList},
		{"GET /v1/applications/export", s.appExportCSV},
		{"POST /v1/applications/import", s.appImportCSV},
		{"POST /v1/calendar/import/preview", s.calendarImportPreview},
		{"POST /v1/calendar/import/apply", s.calendarImportApply},
		{"POST /v1/applications/email-suggestion", s.emailStageSuggest},
		{"POST /v1/applications/{id}/email-stage", s.emailStageApply},
		{"GET /v1/applications/stats", s.appStats},
		{"GET /v1/applications/goal", s.appGoal},
		{"GET /v1/achievements", s.achievementList},
		{"POST /v1/applications", s.appCreate},
		{"GET /v1/applications/{id}/submitted-packet", s.downloadSubmittedPacket},
		{"PUT /v1/applications/{id}/submitted-packet", s.recordSubmittedPacket},
		{"GET /v1/applications/{id}/ics", s.appExportICS},
		{"POST /v1/demo/seed", s.demoSeed},
		{"POST /v1/demo/clear", s.demoClear},
		{"POST /v1/batch-queue", s.batchQueueCreate},
		{"GET /v1/batch-queue", s.batchQueueList},
		{"POST /v1/batch-queue/{id}/decide", s.batchQueueDecide},
		{"POST /v1/backup/sync", s.backupSync},
		{"GET /v1/tracks", s.conceptTrackList},
		{"POST /v1/tracks", s.conceptTrackCreate},
		{"PUT /v1/tracks/{id}", s.conceptTrackUpdate},
		{"DELETE /v1/tracks/{id}", s.conceptTrackDelete},
		{"GET /v1/resume/layouts", s.resumeLayoutList},
		{"POST /v1/resume/layouts", s.resumeLayoutCreate},
		{"DELETE /v1/resume/layouts/{id}", s.resumeLayoutDelete},
		{"POST /v1/drafts/blocks", s.draftBlockCreate},
		{"GET /v1/drafts/{id}/blocks", s.draftBlockList},
		{"PUT /v1/draft-blocks/{id}", s.draftBlockUpdate},
		{"DELETE /v1/draft-blocks/{id}", s.draftBlockDelete},
		{"POST /v1/drafts/blocks/assemble", s.draftBlockAssemble},
		{"POST /v1/applications/import/sheets", s.sheetsImport},
		{"POST /v1/applications/{id}/interviews", s.interviewCreate},
		{"GET /v1/applications/{id}/interviews", s.interviewList},
		{"GET /v1/interviews/next", s.interviewNext},
		{"GET /v1/search/optimizer", s.optimizerSuggest},
		{"GET /v1/applications/{id}/kit", s.appKit},
		{"GET /v1/applications/{id}", s.appGet},
		{"GET /v1/applications/{id}/events", s.appEvents},
		{"GET /v1/applications/{id}/journey", s.appJourney},
		{"GET /v1/applications/{id}/reflections", s.reflectionList},
		{"POST /v1/applications/{id}/reflections", s.reflectionCreate},
		{"PUT /v1/reflections/{id}", s.reflectionUpdate},
		{"DELETE /v1/reflections/{id}", s.reflectionDelete},
		{"GET /v1/applications/{id}/journal", s.journalList},
		{"POST /v1/applications/{id}/journal", s.journalCreate},
		{"PUT /v1/journal/{id}", s.journalUpdate},
		{"DELETE /v1/journal/{id}", s.journalDelete},
		{"GET /v1/pipeline-templates", s.templateList},
		{"POST /v1/pipeline-templates", s.templateCreate},
		{"PUT /v1/pipeline-templates/{id}", s.templateUpdate},
		{"DELETE /v1/pipeline-templates/{id}", s.templateDelete},
		{"POST /v1/pipeline-templates/{id}/apply", s.templateApply},
		{"GET /v1/watchlist/quiet", s.watchlistQuiet},
		{"PUT /v1/applications/{id}", s.appUpdate},
		{"DELETE /v1/applications/{id}", s.appDelete},
		{"POST /v1/applications/bulk-status", s.appBulkStatus},
		{"POST /v1/applications/{id}/archive", s.appArchive},
		{"POST /v1/applications/{id}/unarchive", s.appUnarchive},
		{"POST /v1/applications/bulk-archive", s.appBulkArchive},
		{"POST /v1/revisions", s.revisionCreate},
		{"POST /v1/revisions/queue", s.revisionQueue},
		{"GET /v1/revisions", s.revisionList},
		{"GET /v1/revisions/{id}", s.revisionGet},
		{"POST /v1/revisions/{id}/cancel", s.revisionCancel},
		{"DELETE /v1/revisions/{id}", s.revisionDelete},
		{"POST /v1/revisions/{id}/suggestions/{sid}/accept", s.suggestionAccept},
		{"POST /v1/revisions/{id}/suggestions/{sid}/reject", s.suggestionReject},
		{"POST /v1/revisions/{id}/suggestions/{sid}/edit", s.suggestionEdit},
		{"POST /v1/tailored-resumes", s.tailoredCreate},
		{"GET /v1/tailored-library", s.tailoredLibrary},
		{"GET /v1/tailored-resumes", s.tailoredList},
		{"GET /v1/tailored-resumes/{id}", s.tailoredGet},
		{"PUT /v1/tailored-resumes/{id}", s.tailoredUpdate},
		{"GET /v1/tailored-resumes/{id}/diff", s.tailoredDiff},
		{"POST /v1/tailored-resumes/{id}/export", s.tailoredExport},
		{"POST /v1/tailored-resumes/{id}/packet", s.applicationPacket},
		{"DELETE /v1/tailored-resumes/{id}", s.tailoredDelete},
		{"GET /v1/ai/status", s.aiStatusGet},
		{"PUT /v1/ai/mode", s.aiModePut},
		{"PUT /v1/ai/remote", s.aiRemotePut},
		{"DELETE /v1/ai/remote", s.aiRemoteDelete},
		{"POST /v1/ai/test", s.aiTest},
		{"GET /v1/models", s.modelList},
		{"GET /v1/models/{id}", s.modelGet},
		{"POST /v1/models/{id}/download", s.modelDownload},
		{"GET /v1/models/downloads/{download_id}", s.downloadStatus},
		{"DELETE /v1/models/downloads/{download_id}", s.downloadCancel},
		{"DELETE /v1/models/{id}", s.modelDelete},
		{"PUT /v1/models/token", s.modelTokenPut},
		{"DELETE /v1/models/token", s.modelTokenDelete},
		{"GET /v1/export/full", s.exportFull},
		{"POST /v1/import/full", s.importFull},
		{"POST /v1/import/linkedin/preview", s.linkedInPreview},
		{"POST /v1/import/linkedin/apply", s.linkedInApply},
		{"POST /v1/backup/drill", s.backupDrill},
		{"POST /v1/automation/webhook/test", s.webhookTest},
	}
}

// unbuiltRoutePatterns lists every other route in docs/api.md, so the ones not built yet answer 501.
// Keep it in sync with docs/api.md. Routes in routes() are skipped, so listing one here is harmless.
func unbuiltRoutePatterns() []string {
	return []string{
		// Resume
		"GET /v1/resume",
		"PUT /v1/resume/profile",
		"GET /v1/resume/experiences",
		"POST /v1/resume/experiences",
		"PUT /v1/resume/experiences/{id}",
		"DELETE /v1/resume/experiences/{id}",
		"GET /v1/resume/education",
		"POST /v1/resume/education",
		"PUT /v1/resume/education/{id}",
		"DELETE /v1/resume/education/{id}",
		// Resume import and generation
		"POST /v1/resume/import",
		"POST /v1/resume/import/apply",
		"POST /v1/resume/summary",
		"GET /v1/resume/preview",
		"POST /v1/resume/export",
		// Saved resumes
		"GET /v1/resumes",
		"POST /v1/resumes",
		"GET /v1/resumes/{id}",
		"PUT /v1/resumes/{id}",
		"GET /v1/resumes/{id}/diff",
		"DELETE /v1/resumes/{id}",
		// Jobs
		"POST /v1/jobs/parse",
		"POST /v1/jobs",
		"GET /v1/jobs",
		"GET /v1/jobs/{id}",
		"PUT /v1/jobs/{id}",
		"DELETE /v1/jobs/{id}",
		"POST /v1/jobs/{id}/analyze",
		"POST /v1/jobs/{id}/archive",
		"POST /v1/jobs/{id}/unarchive",
		"POST /v1/jobs/{id}/trash",
		"POST /v1/jobs/{id}/restore",
		// Revisions
		"POST /v1/revisions",
		"GET /v1/revisions",
		"GET /v1/revisions/{id}",
		"POST /v1/revisions/{id}/cancel",
		"DELETE /v1/revisions/{id}",
		"POST /v1/revisions/{id}/suggestions/{sid}/accept",
		"POST /v1/revisions/{id}/suggestions/{sid}/reject",
		"POST /v1/revisions/{id}/suggestions/{sid}/edit",
		// Tailored resumes
		"POST /v1/tailored-resumes",
		"GET /v1/tailored-resumes",
		"GET /v1/tailored-resumes/{id}",
		"GET /v1/tailored-resumes/{id}/diff",
		"POST /v1/tailored-resumes/{id}/export",
		"DELETE /v1/tailored-resumes/{id}",
		// Applications
		"GET /v1/applications",
		"POST /v1/applications",
		"GET /v1/applications/{id}",
		"PUT /v1/applications/{id}",
		"DELETE /v1/applications/{id}",
		"POST /v1/applications/bulk-status",
		"POST /v1/applications/{id}/archive",
		"POST /v1/applications/{id}/unarchive",
		"POST /v1/applications/bulk-archive",
		// Connectors
		"GET /v1/connectors",
		"GET /v1/connectors/greenhouse/categories",
		// AI
		"GET /v1/ai/status",
		"PUT /v1/ai/mode",
		"PUT /v1/ai/remote",
		"DELETE /v1/ai/remote",
		"POST /v1/ai/test",
		// Models
		"GET /v1/models",
		"GET /v1/models/{id}",
		"POST /v1/models/{id}/download",
		"GET /v1/models/downloads/{download_id}",
		"DELETE /v1/models/downloads/{download_id}",
		"DELETE /v1/models/{id}",
		"PUT /v1/models/token",
		"DELETE /v1/models/token",
		// Settings
		"GET /v1/settings",
		"PUT /v1/settings",
		// Weekly digest
		"GET /v1/digest",
		"POST /v1/digest/generate",
		// Storage
		"GET /v1/storage",
		"POST /v1/storage/cleanup",
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// New builds the router. Unbuilt routes return 501.
func New(cfg Config) *Server {
	s := &Server{
		scheduleWake:  make(chan struct{}, 1),
		db:            cfg.DB,
		store:         store.New(cfg.DB),
		dataKeySource: cfg.DataKeySource,
		gh:            cfg.Greenhouse,
		lever:         cfg.Lever,
		ashby:         cfg.Ashby,
		search:        cfg.Searcher,
		logos:         cfg.Logos,
		dataDir:       cfg.DataDir,
		caches:        cfg.Caches,
		token:         cfg.Token,
		version:       cfg.Version,
		parse:         parser.Parse,
		analyze:       analyze.Run,

		renderPDF:       cfg.PDF,
		renderPDFStyled: cfg.PDFStyled,
	}
	cipher := secure.Ephemeral()
	if len(cfg.DataKey) > 0 {
		var err error
		if cipher, err = secure.New(cfg.DataKey); err != nil {
			panic("api.New: " + err.Error())
		}
	} else if s.dataKeySource == "" {
		s.dataKeySource = "memory"
	}
	s.intel = store.NewIntel(s.store, cipher)
	s.outLog = cfg.Outbound
	if s.outLog == nil {
		s.outLog = outbound.NewLog(cfg.DB)
	}
	s.remote = cfg.Remote
	if s.remote == nil {
		s.remote = ai.NewRemote()
	}
	s.local = cfg.Local
	s.downloads = cfg.Downloads
	if s.downloads == nil {
		s.downloads = ai.NewDownloads(cfg.DataDir)
	}
	engines := cfg.Engines
	if engines.Rules == nil {
		engines.Rules = ai.Rules{}
	}
	if engines.Remote == nil {
		engines.Remote = s.remote
	}
	if engines.Local == nil && s.local != nil {
		engines.Local = s.local
	}
	s.engines = engines
	base := cfg.BaseContext
	if base == nil {
		base = context.Background()
	}
	s.rounds = newRoundRunner(base, engines, s.failRound)
	// The SSE bus shares the base context: when shutdown cancels it, every open
	// stream ends and late subscribers are refused, so server.Shutdown returns.
	s.events = newEventHub()
	s.busDone = make(chan struct{})
	// Item 39: the webhook dispatcher listens on the bus. dispatch never blocks
	// the publisher, and the worker stops with the base context.
	s.webhook = newWebhookDispatcher(base, s.webhookSettings, s.webhookRecordError)
	s.webhook.start()
	s.events.onPublish = s.webhook.dispatch
	go func() {
		<-base.Done()
		s.events.closeAll()
		close(s.busDone)
	}()
	mux := http.NewServeMux()

	// A set of built patterns, because registering the same pattern twice panics at startup.
	built := make(map[string]bool)
	for _, rt := range s.routes() {
		mux.Handle(rt.pattern, handle(rt.h))
		built[rt.pattern] = true
	}

	stub := handle(func(w http.ResponseWriter, r *http.Request) error {
		return notImplemented()
	})
	for _, pattern := range unbuiltRoutePatterns() {
		if !built[pattern] {
			mux.Handle(pattern, stub)
		}
	}

	// "/" matches every path no other pattern claims, so unknown paths get a JSON 404.
	mux.Handle("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		return notFound("Route not found")
	}))

	// Logging is outermost so it sees every final status, including 401s and recovered panics.
	// The token check wraps the whole mux, so unknown paths ask for a token too.
	s.lock.load(s.store)
	desktop := s.requireToken(s.requireUnlocked(mux))
	agents := s.requireUnlocked(s.agentHandler(cfg.AgentInstance))
	s.handler = logRequests(recoverPanics(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/agent/") {
			agents.ServeHTTP(w, r)
			return
		}
		desktop.ServeHTTP(w, r)
	})))
	return s
}

// health reports that the backend is up and which schema version the database is on.
// The Tauri host calls it after reading the port line.
func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	var schemaVersion int
	// PRAGMA user_version is where db.Open records the last migration it applied.
	// https://www.sqlite.org/pragma.html#pragma_user_version
	if err := s.db.QueryRowContext(r.Context(), "PRAGMA user_version").Scan(&schemaVersion); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	writeJSON(w, http.StatusOK, struct {
		Status        string `json:"status"`
		Version       string `json:"version"`
		SchemaVersion int    `json:"schema_version"`
	}{"ok", s.version, schemaVersion})
	return nil
}

// requireToken rejects requests without "Authorization: Bearer <token>". The comparison is
// constant-time so response timing cannot be used to guess the token.
func (s *Server) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		// Two empty strings compare equal, so an unset token must never match.
		if !ok || s.token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeError(w, unauthorized())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recoverPanics turns a panic in a handler into a 500, so one bad request cannot stop the backend.
func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			// net/http uses this panic value to abort a response on purpose; let it through.
			if v == http.ErrAbortHandler {
				panic(v)
			}
			slog.Error("panic", "path", r.URL.Path, "value", v, "stack", string(debug.Stack()))
			writeError(w, internal())
		}()
		next.ServeHTTP(w, r)
	})
}

// statusRecorder remembers the status code for logging. It starts at 200 because a handler
// that never calls WriteHeader sends 200.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (rec *statusRecorder) WriteHeader(code int) {
	rec.status = code
	rec.ResponseWriter.WriteHeader(code)
}

func (rec *statusRecorder) Unwrap() http.ResponseWriter { return rec.ResponseWriter }

// logRequests logs method, path, status and duration to stderr. It never logs headers, bodies or
// the query string, which can hold a pasted job link or the token.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start))
	})
}
