// Lightweight local HTTP harness for Playwright E2E tests and README screenshots.
// Spawns the real `fistbump-core` Go backend with a temporary data directory, serves
// `app/renderer/`, and exposes `/__rpc` so a thin browser shim implements `window.api`.
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const { spawn } = require('node:child_process');
const hostArch = require('../scripts/host-arch');

const ROOT = path.join(__dirname, '..');
const RENDERER = path.join(ROOT, 'app', 'renderer');
const PKG = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8'));
const HOST = 'localhost';

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.png': 'image/png',
  '.svg': 'image/svg+xml',
  '.woff2': 'font/woff2',
  '.json': 'application/json',
};

function startBackend(dataDir) {
  return new Promise((resolve, reject) => {
    const binName = process.platform === 'win32' ? 'fistbump-core.exe' : 'fistbump-core';
    const bin = path.join(ROOT, 'bin', `${process.platform}-${hostArch()}`, binName);
    if (!fs.existsSync(bin)) {
      reject(new Error(`Backend binary not found at ${bin}. Run "npm run build:go".`));
      return;
    }
    const token = crypto.randomBytes(32).toString('hex');
    const child = spawn(bin, ['--data-dir', dataDir], {
      env: { ...process.env, FISTBUMP_TOKEN: token },
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    let buf = '';
    const timer = setTimeout(() => reject(new Error('Backend did not report a port in time.')), 30_000);
    child.stdout.on('data', (chunk) => {
      buf += chunk.toString();
      const m = buf.match(/^PORT=(\d+)$/m);
      if (m) {
        clearTimeout(timer);
        resolve({ child, port: Number(m[1]), token });
      }
    });
    child.once('exit', (code) => {
      clearTimeout(timer);
      reject(new Error(`Backend exited early (code ${code}).`));
    });
  });
}

async function stopBackend(child) {
  if (!child || child.exitCode !== null) return;
  await new Promise((resolve) => {
    let settled = false;
    let timer, killTimer;
    const done = () => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      clearTimeout(killTimer);
      resolve();
    };
    timer = setTimeout(() => {
      try { child.kill(); } catch { done(); return; }
      // On Windows kill() is asynchronous; wait for the exit event so the database file is released.
      killTimer = setTimeout(done, 5000);
    }, 5000);
    child.once('exit', done);
    try { child.stdin.end(); } catch { /* wait for the exit event or the kill timer */ }
    if (child.exitCode !== null) done();
  });
}

function routeRequest(channel, args) {
  const [a0, a1, a2] = args;
  const qs = (obj, allowed) => {
    const p = new URLSearchParams();
    if (obj && typeof obj === 'object') {
      for (const k of allowed) if (typeof obj[k] === 'string' && obj[k]) p.set(k, obj[k]);
    }
    const s = p.toString();
    return s ? `?${s}` : '';
  };
  const map = {
    'connectors:list': () => ['GET', '/v1/connectors'],
    'connectors:discover': () => ['POST', '/v1/connectors/discover', a0],
    'connectors:location-radius': () => ['POST', '/v1/connectors/location-radius', a0],
    'connectors:categories': () => ['GET', '/v1/connectors/greenhouse/categories'],
    'resume:get': () => ['GET', '/v1/resume'],
    'resume:putProfile': () => ['PUT', '/v1/resume/profile', a0],
    'resume:importText': () => ['POST', '/v1/resume/import', { text: a0 }],
    'resume:preview': () => ['GET', '/v1/resume/preview'],
    'resume:health': () => ['GET', `/v1/resume/health${a0 ? `?job_id=${a0}` : ''}`],
    'resume:audit': () => ['GET', `/v1/resume/audit${a0 ? `?style=${encodeURIComponent(a0)}` : ''}`],
    'resume:importData': () => ['POST', '/v1/resume/import', {filename: a0, data_base64: typeof a1 === 'string' ? a1 : Buffer.from(Object.values(a1)).toString('base64')}],
    'resume:importText': () => ['POST', '/v1/resume/import', {text: a0}],
    'resume:importApply': () => ['POST', '/v1/resume/import/apply', a0],
    'experiences:create': () => ['POST', '/v1/resume/experiences', a0],
    'education:create': () => ['POST', '/v1/resume/education', a0],
    'experiences:update': () => ['PUT', `/v1/resume/experiences/${a0}`, a1],
    'experiences:delete': () => ['DELETE', `/v1/resume/experiences/${a0}`],
    'connectors:link': () => ['GET', `/v1/connectors/greenhouse/link?url=${encodeURIComponent(a0 || '')}`],
    'lock:status': () => ['GET', '/v1/lock'],
    'lock:enable': () => ['POST', '/v1/lock/enable', { password: a0 }],
    'lock:unlock': () => ['POST', '/v1/lock/unlock', { password: a0 }],
    'lock:lock': () => ['POST', '/v1/lock/lock', {}],
    'lock:change': () => ['POST', '/v1/lock/change', { current: a0, password: a1 }],
    'lock:recover': () => ['POST', '/v1/lock/recover', { secret: a0, password: a1 }],
    'lock:disable': () => ['POST', '/v1/lock/disable', { password: a0 }],
    'resumes:list': () => ['GET', a0 > 0 ? `/v1/resumes?track=${a0}` : '/v1/resumes'],
    'tracks:list': () => ['GET', '/v1/career-tracks'],
    'tracks:create': () => ['POST', '/v1/career-tracks', a0],
    'tracks:rename': () => ['PUT', `/v1/career-tracks/${a0}`, { name: a1 }],
    'tracks:delete': () => ['DELETE', `/v1/career-tracks/${a0}`],
    'resumes:get': () => ['GET', `/v1/resumes/${a0}`],
    'resumes:create': () => ['POST', '/v1/resumes', a0],
    'resumes:update': () => ['PUT', `/v1/resumes/${a0}`, a1],
    'resumes:delete': () => ['DELETE', `/v1/resumes/${a0}`],
    'resumes:diff': () => ['GET', `/v1/resumes/${a0}/diff?compare=${encodeURIComponent(a1)}`],
    'agents:list': () => ['GET', '/v1/agent-connections'],
    'agents:create': () => ['POST', '/v1/agent-connections', a0],
    'agents:updateScopes': () => ['PUT', `/v1/agent-connections/${a0}`, {scopes: a1}],
    'agents:approvalCount': () => ['GET', '/v1/agent-approvals/count'],
    'agents:activity': () => ['GET', '/v1/agent-activity'],
    'agents:approvals': () => ['GET', '/v1/agent-approvals'],
    'agents:decide': () => ['POST', `/v1/agent-approvals/${a0}`, {decision: a1}],
    'settings:get': () => ['GET', '/v1/settings'],
    'intelligence:get': () => ['GET', '/v1/intelligence'],
    'intelligence:brief': () => ['GET', '/v1/intelligence/brief'],
    'intelligence:forget': () => ['DELETE', '/v1/intelligence'],
    'intelligence:setLearning': () => ['PUT', '/v1/intelligence/learning', { enabled: a0 }],
    'intelligence:putSkill': () => ['PUT', '/v1/intelligence/skills', a0],
    'intelligence:deleteSkill': () => ['DELETE', `/v1/intelligence/skills/${a0}`],
    'intelligence:putPreference': () => ['PUT', '/v1/intelligence/preferences', a0],
    'intelligence:deletePreference': () => ['DELETE', `/v1/intelligence/preferences/${a0}`],
    'intelligence:feedback': () => ['POST', '/v1/intelligence/feedback', a0],
    'intelligence:putMute': () => ['PUT', '/v1/intelligence/mutes', a0],
    'intelligence:deleteMute': () => ['DELETE', `/v1/intelligence/mutes/${a0}`],
    'intelligence:putWin': () => ['PUT', '/v1/intelligence/wins', a0],
    'intelligence:deleteWin': () => ['DELETE', `/v1/intelligence/wins/${a0}`],
    'intelligence:useWin': () => ['POST', `/v1/intelligence/wins/${a0}/use`],
    'intelligence:dismissWin': () => ['POST', `/v1/intelligence/wins/${a0}/dismiss`],
    'intelligence:putCareer': () => ['PUT', '/v1/intelligence/career', a0],
    'intelligence:packet': () => ['GET', a0 ? `/v1/intelligence/packet?since=${a0}` : '/v1/intelligence/packet'],
    'intelligence:explain': () => ['GET', `/v1/intelligence/explain/${a0}`],
    'intelligence:stories': () => ['GET', `/v1/intelligence/stories/${a0}`],
    'intelligence:exportBackup': () => ['POST', '/v1/intelligence/export', a0],
    'intelligence:importBackup': () => ['POST', '/v1/intelligence/import', a0],
    'automation:testWebhook': () => ['POST', '/v1/automation/webhook/test'],
    'settings:put': () => ['PUT', '/v1/settings', a0],
    // Item 45: relevance feedback on search results, stored locally and applied to the next
    // relevance search. It is never sent to a provider.
    'search:feedback': () => ['POST', '/v1/search/feedback', a0],
    'digest:list': () => ['GET', '/v1/digest'],
    'digest:get': () => ['GET', `/v1/digest?week=${encodeURIComponent(a0)}${a1 && a1.files ? '&include=files' : ''}${a1 && a1.lang ? `&lang=${encodeURIComponent(a1.lang)}` : ''}`],
    'digest:generate': () => ['POST', '/v1/digest/generate', a0 || {}],
    'storage:report': () => ['GET', '/v1/storage'],
    'storage:cleanup': () => ['POST', '/v1/storage/cleanup', a0],
    'outbound:list': () => ['GET', '/v1/outbound-log'],
    'outbound:clear': () => ['DELETE', '/v1/outbound-log'],
    // Test-only: report a request the way the desktop shell does, so the item 69 spec has known rows.
    'test:outboundReport': () => ['POST', '/v1/outbound-log', a0],
    'export:full': () => ['GET', '/v1/export/full'],
    'import:full': () => ['POST', '/v1/import/full', a0],
    'linkedin:preview': () => ['POST', '/v1/import/linkedin/preview', { files: a0.files }],
    'linkedin:apply': () => ['POST', '/v1/import/linkedin/apply', { files: a0.files, sections: a0.sections }],
    'integrity:status': () => ['GET', '/v1/integrity'],
    'integrity:check': () => ['POST', '/v1/integrity/check', {full: a0?.full !== false}],
    'integrity:repair': () => ['POST', '/v1/integrity/repair', a0],
    'backup:drill': () => ['POST', '/v1/backup/drill', a0 || {}],
    'ai:status': () => ['GET', '/v1/ai/status'],
    'ai:setMode': () => ['PUT', '/v1/ai/mode', {mode: a0}],
    'ai:setRemote': () => ['PUT', '/v1/ai/remote', a0],
    'ai:clearRemote': () => ['DELETE', '/v1/ai/remote'],
    'ai:test': () => ['POST', '/v1/ai/test', {engine: a0}],
    'models:list': () => ['GET', '/v1/models'],
    'jobs:create': () => ['POST', '/v1/jobs', a0],
    'jobs:parse': () => ['POST', '/v1/jobs/parse', { raw_text: a0 }],
    'jobs:list': () => ['GET', `/v1/jobs${qs({ ...(a1 || {}), q: a0 || '' }, ['q', 'archived', 'trashed', 'saved_by_rule', 'limit', 'offset'])}`],
    'jobs:get': () => ['GET', `/v1/jobs/${a0}`],
    'jobs:similarApplications': () => ['GET', `/v1/jobs/${a0}/similar-applications`],
    'jobs:moreLike': () => ['POST', '/v1/jobs/more-like', a0],
    'modelRouting:get': () => ['GET', '/v1/model-routing'],
    'jobs:analyze': () => ['POST', `/v1/jobs/${a0}/analyze`],
    'jobs:analyzeBatch': () => ['POST', '/v1/jobs/analyze-batch', { ids: a0 }],
    'jobs:analyzeText': () => ['POST', '/v1/jobs/analyze', { raw_text: a0 }],
    'connectors:progress': () => ['GET', '/v1/connectors/search/progress'],
    'sources:status': () => ['GET', '/v1/connectors/sources'],
    'sources:test': () => ['POST', '/v1/connectors/sources/test', { source: a0 }],
    'sources:setKeys': () => ['PUT', '/v1/connectors/sources/keys', a0],
    'connectors:suggest': () => ['POST', '/v1/connectors/greenhouse/fetch', { query: a0 }],
    'connectors:search': () => ['POST', '/v1/connectors/greenhouse/fetch', { query: a0 }],
    'catalog:previewAlert': () => ['POST', '/v1/catalog/alerts/preview', a0],
    'catalog:importAlert': () => ['POST', '/v1/catalog/alerts/import', a0],
    'catalog:collections': () => ['GET', '/v1/catalog/collections'],
    'searchProfiles:list': () => ['GET', '/v1/search-profiles'],
    'searchProfiles:create': () => ['POST', '/v1/search-profiles', a0],
    'searchProfiles:update': () => ['PUT', `/v1/search-profiles/${a0}`, a1],
    'searchProfiles:delete': () => ['DELETE', `/v1/search-profiles/${a0}`],
    'savedSearches:shortlist': () => ['GET', `/v1/saved-searches/${a0}/shortlist`],
    'savedSearches:shortlistRule': () => ['PUT', `/v1/saved-searches/${a0}/shortlist/rule`, a1],
    'savedSearches:shortlistPreview': () => ['POST', `/v1/saved-searches/${a0}/shortlist/preview`, a1],
    'savedSearches:shortlistDismiss': () => ['PUT', `/v1/saved-searches/${a0}/shortlist/dismiss`, a1],
    'savedSearches:schedules': () => ['GET', '/v1/saved-search-schedules'],
    'savedSearches:schedule': () => ['GET', `/v1/saved-searches/${a0}/schedule`],
    'savedSearches:runSchedule': () => ['POST', `/v1/saved-searches/${a0}/schedule/run`],
    'savedSearches:history': () => ['GET', `/v1/saved-searches/${a0}/schedule/history`],
    'savedSearches:setSchedule': () => ['PUT', `/v1/saved-searches/${a0}/schedule`, {interval_hours: a1}],
    'savedSearches:update': () => ['PUT', `/v1/saved-searches/${a0}`, a1],
    'savedSearches:rules': () => ['PUT', `/v1/saved-searches/${a0}/rules`, a1],
    'savedSearches:list': () => ['GET', '/v1/saved-searches'],
    'savedSearches:create': () => ['POST', '/v1/saved-searches', a0],
    'savedSearches:markSeen': () => ['POST', `/v1/saved-searches/${a0}/mark-seen`, { seen_keys: a1 }],
    'savedSearches:delete': () => ['DELETE', `/v1/saved-searches/${a0}`],
    'reflections:list': () => ['GET', `/v1/applications/${a0}/reflections`],
    'reflections:create': () => ['POST', `/v1/applications/${a0}/reflections`, a1],
    'reflections:update': () => ['PUT', `/v1/reflections/${a0}`, a1],
    'reflections:delete': () => ['DELETE', `/v1/reflections/${a0}`],
    'journal:list': () => ['GET', `/v1/applications/${a0}/journal`],
    'journal:create': () => ['POST', `/v1/applications/${a0}/journal`, a1],
    'journal:update': () => ['PUT', `/v1/journal/${a0}`, a1],
    'journal:delete': () => ['DELETE', `/v1/journal/${a0}`],
    'pipelineTemplates:list': () => ['GET', '/v1/pipeline-templates'],
    'pipelineTemplates:create': () => ['POST', '/v1/pipeline-templates', a0],
    'pipelineTemplates:update': () => ['PUT', `/v1/pipeline-templates/${a0}`, a1],
    'pipelineTemplates:delete': () => ['DELETE', `/v1/pipeline-templates/${a0}`],
    'pipelineTemplates:apply': () => ['POST', `/v1/pipeline-templates/${a0}/apply`, a1],
    'watchlist:quiet': () => ['GET', `/v1/watchlist/quiet${qs(a0, ['days', 'now'])}`],
    'references:list': () => ['GET', `/v1/applications/${a0}/references`],
    'references:create': () => ['POST', `/v1/applications/${a0}/references`, a1],
    'references:update': () => ['PUT', `/v1/references/${a0}`, a1],
    'references:delete': () => ['DELETE', `/v1/references/${a0}`],
    'offers:list': () => ['GET', '/v1/offers'],
    'offers:setDeadline': () => ['PUT', `/v1/offers/${a0}/deadline`, a1],
    'offers:negotiationSheet': () => ['POST', `/v1/offers/${a0}/negotiation-sheet`, a1 || {}],
    'drafts:decide': () => ['POST', `/v1/drafts/${a0}/decision`, a1],
    'draftBlocks:list': () => ['GET', `/v1/drafts/${a0}/blocks`],
    'draftBlocks:create': () => ['POST', '/v1/drafts/blocks', a0],
    'draftBlocks:update': () => ['PUT', `/v1/draft-blocks/${a0}`, a1],
    'draftBlocks:delete': () => ['DELETE', `/v1/draft-blocks/${a0}`],
    'draftBlocks:assemble': () => ['POST', '/v1/drafts/blocks/assemble', { draft_id: a0 }],
    'sheets:import': () => ['POST', '/v1/applications/import/sheets', a0],
    'interviews:create': () => ['POST', `/v1/applications/${a0}/interviews`, a1],
    'interviews:list': () => ['GET', `/v1/applications/${a0}/interviews`],
    'interviews:next': () => ['GET', '/v1/interviews/next'],
    'optimizer:suggest': () => ['GET', '/v1/search/optimizer'],
    'demo:seed': () => ['POST', '/v1/demo/seed', {}],
    'demo:clear': () => ['POST', '/v1/demo/clear', {}],
    'batchQueue:create': () => ['POST', '/v1/batch-queue', a0],
    'batchQueue:list': () => ['GET', '/v1/batch-queue'],
    'batchQueue:decide': () => ['POST', `/v1/batch-queue/${a0}/decide`, a1],
    'backup:sync': () => ['POST', '/v1/backup/sync', a0],
    'conceptTracks:list': () => ['GET', '/v1/tracks'],
    'conceptTracks:create': () => ['POST', '/v1/tracks', a0],
    'conceptTracks:update': () => ['PUT', `/v1/tracks/${a0}`, a1],
    'conceptTracks:delete': () => ['DELETE', `/v1/tracks/${a0}`],
    'resumeLayouts:list': () => ['GET', '/v1/resume/layouts'],
    'resumeLayouts:create': () => ['POST', '/v1/resume/layouts', a0],
    'resumeLayouts:delete': () => ['DELETE', `/v1/resume/layouts/${a0}`],
    'events:list': () => ['GET', `/v1/events${qs(a0 || {}, ['from', 'to'])}`],
    'events:create': () => ['POST', '/v1/events', a0],
    'events:update': () => ['PUT', `/v1/events/${a0}`, a1],
    'events:delete': () => ['DELETE', `/v1/events/${a0}`],
    'events:previewIcs': () => ['POST', '/v1/calendar/import/preview', a0],
    'events:applyIcs': () => ['POST', '/v1/calendar/import/apply', a0],
    'bullets:list': () => ['GET', `/v1/bullets${qs(a0, ['skill', 'q'])}`],
    'bullets:create': () => ['POST', '/v1/bullets', a0],
    'bullets:update': () => ['PUT', `/v1/bullets/${a0}`, a1],
    'bullets:delete': () => ['DELETE', `/v1/bullets/${a0}`],
    'bullets:suggest': () => ['POST', '/v1/bullets/suggest', { job_id: a0 }],
    'bullets:skills': () => ['POST', '/v1/bullets/skills', { text: a0 }],
    'bullets:insert': () => ['POST', `/v1/bullets/${a0}/insert`, a1],
    'drafts:list': () => ['GET', `/v1/jobs/${a0}/drafts`],
    'drafts:create': () => ['POST', `/v1/jobs/${a0}/drafts`, a1 || {}],
    'drafts:update': () => ['PUT', `/v1/jobs/${a0}/drafts/${a1}`, a2 || {}],
    'answers:list': () => ['GET', '/v1/answers'],
    'answers:get': () => ['GET', `/v1/answers/${a0}`],
    'answers:create': () => ['POST', '/v1/answers', a0],
    'answers:update': () => ['PUT', `/v1/answers/${a0}`, a1],
    'answers:delete': () => ['DELETE', `/v1/answers/${a0}`],
    'answers:match': () => ['GET', `/v1/answers/match?q=${encodeURIComponent(a0 || '')}`],
    'drafts:delete': () => ['DELETE', `/v1/jobs/${a0}/drafts/${a1}`],
    'companies:overview': () => ['GET', `/v1/companies/${encodeURIComponent(a0 || '')}/overview`],
    'achievements:list': () => ['GET', '/v1/achievements'],
    'jobs:delete': () => ['DELETE', `/v1/jobs/${a0}`],
    'jobs:delete-preview': () => ['POST', '/v1/jobs/delete-preview', a0],
    'jobs:batch': () => ['POST', '/v1/jobs/batch', a0],
    'jobs:compare': () => ['POST', '/v1/jobs/compare', a0],
    'jobs:archive': () => ['POST', `/v1/jobs/${a0}/archive`, a1 || {}],
    'jobs:unarchive': () => ['POST', `/v1/jobs/${a0}/unarchive`],
    'jobs:trash': () => ['POST', `/v1/jobs/${a0}/trash`],
    'jobs:restore': () => ['POST', `/v1/jobs/${a0}/restore`],
    'applications:archive': () => ['POST', `/v1/applications/${a0}/archive`],
    'applications:unarchive': () => ['POST', `/v1/applications/${a0}/unarchive`],
    'applications:update': () => ['PUT', `/v1/applications/${a0}`, a1],
    'applications:get': () => ['GET', `/v1/applications/${a0}`],
    'applications:events': () => ['GET', `/v1/applications/${a0}/events`],
    'applications:journey': () => ['GET', `/v1/applications/${a0}/journey`],
    'applications:stats': () => ['GET', `/v1/applications/stats${qs(a0, ['archived'])}`],
    'applications:goal': () => ['GET', '/v1/applications/goal'],
    'applications:bulkStatus': () => ['POST', '/v1/applications/bulk-status', { ids: a0, status: a1 }],
    'applications:emailSuggestion': () => ['POST', '/v1/applications/email-suggestion', a0],
    'applications:emailStage': () => ['POST', `/v1/applications/${a0}/email-stage`, a1],
    'applications:import': () => ['POST', '/v1/applications/import', a0],
    'revisions:create': () => ['POST', '/v1/revisions', a0],
    'revisions:queue': () => ['POST', '/v1/revisions/queue', a0],
    'revisions:list': () => ['GET', a0 ? `/v1/revisions?job_id=${a0}` : '/v1/revisions'],
    'revisions:get': () => ['GET', `/v1/revisions/${a0}`],
    'revisions:cancel': () => ['POST', `/v1/revisions/${a0}/cancel`],
    'revisions:delete': () => ['DELETE', `/v1/revisions/${a0}`],
    'suggestions:accept': () => ['POST', `/v1/revisions/${a0}/suggestions/${a1}/accept`],
    'suggestions:reject': () => ['POST', `/v1/revisions/${a0}/suggestions/${a1}/reject`],
    'suggestions:edit': () => ['POST', `/v1/revisions/${a0}/suggestions/${a1}/edit`, { edited_text: a2 }],
    'tailored:create': () => ['POST', '/v1/tailored-resumes', { revision_id: a0 }],
    'tailored:createBlank': () => ['POST', '/v1/tailored-resumes', a1 ? { job_id: a0, base_resume_id: a1 } : { job_id: a0 }],
    'tailored:library': () => ['GET', `/v1/tailored-library?q=${encodeURIComponent(a0 || '')}${a1 > 0 ? `&track=${a1}` : ''}`],
    'tailored:list': () => ['GET', a0 ? `/v1/tailored-resumes?job_id=${a0}` : '/v1/tailored-resumes'],
    'applications:list': () => ['GET', `/v1/applications${qs(a0, ['status', 'q', 'archived'])}`],
    'plugins:list': () => ['GET', '/v1/plugins'],
    'plugins:catalog': () => ['GET', '/v1/plugins/catalog' + (a0 ? '?refresh=1' : '')],
    'plugins:install': () => ['POST', '/v1/plugins', a0],
    'plugins:toggle': () => ['PUT', `/v1/plugins/${encodeURIComponent(a0)}`, {enabled: a1}],
    'plugins:remove': () => ['DELETE', `/v1/plugins/${encodeURIComponent(a0)}`],
    'applications:submittedPacket': () => ['GET', `/v1/applications/${a0}/submitted-packet`],
    'applications:recordPacket': () => ['PUT', `/v1/applications/${a0}/submitted-packet`, a1],
    'applications:create': () => ['POST', '/v1/applications', a0],
    'cost:analyze': () => ['POST', '/v1/cost', a0],
    'cost:compare': () => ['POST', '/v1/cost/compare', a0],
    'adjacent:list': () => ['GET', '/v1/suggestions/adjacent'],
    'adjacent:mute': () => ['POST', '/v1/suggestions/adjacent/mute', a0],
    'market:pack': () => ['GET', '/v1/market/pack'],
    'market:occupation': () => ['GET', `/v1/market/occupation/${encodeURIComponent(a0?.soc || '')}`],
    'market:signals': () => ['POST', '/v1/market/signals', a0],
    'market:refresh': () => ['POST', '/v1/market/refresh', a0],
  };
  return map[channel]?.() || null;
}

const CLIENT_SHIM = `
(() => {
  if (window.api) return;
  const call = async (channel, ...args) => {
    const res = await fetch('/__rpc', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ channel, args }),
    });
    return res.json();
  };
  const toB64 = bytes => { let s = ''; const v = bytes instanceof ArrayBuffer ? new Uint8Array(bytes) : new Uint8Array(bytes.buffer ? bytes.buffer : bytes, bytes.byteOffset || 0, bytes.byteLength); for (let i = 0; i < v.length; i += 0x8000) s += String.fromCharCode(...v.subarray(i, i + 0x8000)); return btoa(s); };
  const group = (prefix, map) => Object.fromEntries(
    Object.entries(map).map(([k, ch]) => [k, (...a) => call(ch || prefix + ':' + k, ...a)])
  );
  window.api = {
    platform: '${process.platform}',
    setZoom: () => {},
    onBackendRestarted: () => {},
    error: group('error', { details: 0, copyDetails: 0, quit: 0 }),
    agents: group('agents', { list: 0, create: 0, updateScopes: 0, approvals: 0, approvalCount: 0, activity: 0, decide: 0 }),
    plugins: group('plugins', { list: 0, catalog: 0, install: 0, toggle: 0, remove: 0 }),
    sources: group('sources', { status: 0, test: 0, setKeys: 0 }),
    connectors: group('connectors', { link: 0, posting: 0, search: 0, suggest: 0, progress: 0, list: 0, categories: 0, locationRadius: 'connectors:location-radius', discover: 0, logo: 0, cancelSearch: 'connectors:cancel-search', import: 0 }),
    catalog: group('catalog', { collections: 0, previewAlert: 0, importAlert: 0 }),
    searchProfiles: group('searchProfiles', { list: 0, create: 0, update: 0, delete: 0 }),
    savedSearches: group('savedSearches', { shortlist: 0, shortlistRule: 0, shortlistPreview: 0, shortlistDismiss: 0, schedules: 0, schedule: 0, runSchedule: 0, history: 0, setSchedule: 0, list: 0, create: 0, update: 0, rules: 0, markSeen: 0, delete: 0 }),
    resume: group('resume', { get: 0, putProfile: 0, preview: 0, audit: 0, health: 0, createExperience: 'experiences:create', updateExperience: 'experiences:update', deleteExperience: 'experiences:delete', createEducation: 'education:create', updateEducation: 'education:update', deleteEducation: 'education:delete', importFile: 0, importData: 0, importText: 0, importApply: 0, export: 0, previewPdf: 0 }),
    lock: group('lock', { status: 0, enable: 0, unlock: 0, lock: 0, change: 0, recover: 0, disable: 0 }),
    tracks: group('tracks', { list: 0, create: 0, rename: 0, delete: 0 }),
    resumes: group('resumes', { list: 0, get: 0, create: 0, update: 0, delete: 0, diff: 0 }),
    revisions: group('revisions', { create: 0, queue: 0, list: 0, get: 0, cancel: 0, delete: 0 }),
    suggestions: group('suggestions', { accept: 0, reject: 0, edit: 0 }),
    tailored: group('tailored', { create: 0, createBlank: 0, list: 0, library: 0, get: 0, update: 0, diff: 0, delete: 0, export: 0, previewPdf: 0 }),
    ai: group('ai', { status: 0, setMode: 0, setRemote: 0, clearRemote: 0, test: 0, mockProvider: 'ai:mockProvider', mockRequests: 'ai:mockRequests' }),
    shell: group('shell', { showItem: 0 }),
    answers: group('answers', { list: 0, get: 0, create: 0, update: 0, delete: 0, match: 0 }),
    bullets: group('bullets', { list: 0, create: 0, update: 0, delete: 0, suggest: 0, skills: 0, insert: 0 }),
    drafts: group('drafts', { list: 0, create: 0, update: 0, delete: 0, decide: 0 }),
    draftBlocks: group('draftBlocks', { list: 0, create: 0, update: 0, delete: 0, assemble: 0 }),
    sheets: group('sheets', { import: 0 }),
    interviews: group('interviews', { create: 0, list: 0, next: 0 }),
    optimizer: group('optimizer', { suggest: 0 }),
    demo: group('demo', { seed: 0, clear: 0 }),
    batchQueue: group('batchQueue', { create: 0, list: 0, decide: 0 }),
    backup: group('backup', { sync: 0 }),
    conceptTracks: group('conceptTracks', { list: 0, create: 0, update: 0, delete: 0 }),
    resumeLayouts: group('resumeLayouts', { list: 0, create: 0, delete: 0 }),
    companies: group('companies', { overview: 0 }),
    achievements: group('achievements', { list: 0 }),
    linkedin: { preview: async (files) => call('linkedin:preview', { files: files.map(f => ({ name: f.name, data_base64: toB64(f.bytes) })) }), apply: async (files, sections) => call('linkedin:apply', { files: files.map(f => ({ name: f.name, data_base64: toB64(f.bytes) })), sections }) },
    events: group('events', { list: 0, create: 0, update: 0, delete: 0, previewIcs: 0, applyIcs: 0 }),
    reflections: group('reflections', { list: 0, create: 0, update: 0, delete: 0 }),
    journal: group('journal', { list: 0, create: 0, update: 0, delete: 0 }),
    pipelineTemplates: group('pipelineTemplates', { list: 0, create: 0, update: 0, delete: 0, apply: 0 }),
    watchlist: group('watchlist', { quiet: 0 }),
    references: group('references', { list: 0, create: 0, update: 0, delete: 0 }),
    offers: {
      list: () => call('offers:list'),
      setDeadline: (id, deadline) => call('offers:setDeadline', id, { deadline }),
      negotiationSheet: (id, b) => call('offers:negotiationSheet', id, b),
    },
    calendar: {
      feeds: async () => ({ count: window.__feeds ? 1 : 0 }),
      addFeed: async () => { window.__feeds = true; return { count: 1 }; },
      clearFeeds: async () => { window.__feeds = false; return { count: 0 }; },
      busy: async () => ({ calendars: window.__busyIcs ? [window.__busyIcs] : [], failed: 0 }),
      openIcs: async (name, text) => { window.__openedIcs = { name, text }; return { ok: true }; },
    },
    community: {
      similar: async q => ({ reports: /search/i.test(q) ? [{ number: 12, title: 'Search results never load', url: 'https://github.com/x/y/issues/12', comments: 2 }] : [] }),
      report: async b => { window.__report = b; return b.same_as ? { status: 'added', number: b.same_as, url: 'https://github.com/x/y/issues/' + b.same_as } : { status: 'created', number: 40, url: 'https://github.com/x/y/issues/40' }; },
      shareBoards: async b => { window.__shared = b; return { queued: b.boards, known: [], not_found: [] }; },
      boards: async () => ({ version: 1, boards: [{ ats: 'greenhouse', token: 'stripe', company: 'Stripe' }] }),
    },
    settings: group('settings', { get: 0, put: 0 }),
    search: group('search', { feedback: 0 }),
    intelligence: group('intelligence', { get: 0, brief: 0, forget: 0, setLearning: 0, putSkill: 0, deleteSkill: 0, putPreference: 0, deletePreference: 0, feedback: 0, putMute: 0, deleteMute: 0, putWin: 0, deleteWin: 0, useWin: 0, dismissWin: 0, putCareer: 0, packet: 0, explain: 0, stories: 0, exportBackup: 0, importBackup: 0 }),
    automation: group('automation', { testWebhook: 0 }),
    digest: group('digest', { list: 0, get: 0, generate: 0 }),
    storage: group('storage', { report: 0, cleanup: 0, exportFull: 'export:full', importFull: 'import:full', backupDrill: 'backup:drill' }),
    integrity: group('integrity', { status: 0, check: 0, repair: 0 }),
    outbound: group('outbound', { list: 0, clear: 0 }),
    desktop: { setShortcut: async () => ({ ok: true }), setTray: async () => ({ ok: true }), notify: async (title, body) => { window.__notifications = window.__notifications || []; window.__notifications.push({ title, body }); return { ok: true }; }, requestPermission: async () => ({ state: 'Granted' }), autostart: async () => ({ enabled: localStorage.getItem('e2e-autostart') === 'on' }), setAutostart: async on => { localStorage.setItem('e2e-autostart', on ? 'on' : 'off'); return { enabled: Boolean(on) }; }, onFocusSearch: () => {}, onDeepLink: () => {}, setMenuState: async () => ({ ok: true }), onMenu: cb => { window.__menu = cb; } },
    app: { ...group('app', { info: 0, checkForUpdates: 'app:check-updates', showDataFolder: 'app:show-data-folder', openReleases: 'app:open-releases', downloadUpdate: 'app:download-update', cancelUpdate: 'app:cancel-update', openUpdate: 'app:open-update', installUpdate: 'app:install-update' }), onUpdateProgress: () => {}, onOpenSettings: () => {} },
    jobs: group('jobs', { parse: 0, create: 0, list: 0, get: 0, similarApplications: 0, moreLike: 0, update: 0, delete: 0, deletePreview: 'jobs:delete-preview', batch: 0, compare: 0, analyze: 0, analyzeBatch: 0, analyzeText: 0, archive: 0, unarchive: 0, trash: 0, restore: 0 }),
    cost: group('cost', { analyze: 0, compare: 0 }),
    adjacent: group('adjacent', { list: 0, mute: 0 }),
    market: group('market', { pack: 0, occupation: 0, signals: 0, refresh: 0 }),
    models: group('models', { list: 0, get: 0, download: 0, downloadStatus: 0, cancelDownload: 0, delete: 0 }),
    modelRouting: group('modelRouting', { get: 0 }),
    applications: group('applications', { submittedPacket: 0, recordPacket: 0, exportKit: 0, list: 0, create: 0, get: 0, update: 0, delete: 0, bulkStatus: 0, archive: 0, unarchive: 0, bulkArchive: 0, events: 0, journey: 0, stats: 0, goal: 0, emailSuggestion: 0, emailStage: 0, importCSV: 'applications:import' }),
  };
})();
`;

async function startHarness(dataDir) {
  const { child, port, token } = await startBackend(dataDir);
  const authHeader = ['Bearer', token].join(' ');
  const apiBase = `http://${HOST}:${port}`;
  // The agent token a test:agentConnect call created, reused by test:catalogImport.
  let agentToken = '';
  // Item 32: fake Anthropic/Gemini endpoints on loopback, started on demand by ai:mockProvider.
  const mockProviders = {};
  // Item 64: the Tauri host keeps one event stream open to the core and forwards each frame to the
  // renderer. The harness reads the same stream and keeps the frames; test:takeEvents hands them to
  // the page, which dispatches them the way tauri-bridge.js does.
  const pushed = [];
  const busAbort = new AbortController();
  (async () => {
    try {
      const r = await fetch(`${apiBase}/v1/events/stream`, { headers: { Authorization: authHeader }, signal: busAbort.signal });
      const decoder = new TextDecoder();
      let buffer = '';
      for await (const chunk of r.body) {
        buffer += decoder.decode(chunk, { stream: true });
        let end;
        while ((end = buffer.indexOf('\n\n')) >= 0) {
          const frame = buffer.slice(0, end);
          buffer = buffer.slice(end + 2);
          const name = (frame.match(/^event: (.*)$/m) || [])[1] || '';
          const data = (frame.match(/^data: (.*)$/m) || [])[1] || 'null';
          if (name && name !== 'state') pushed.push({ name, data: JSON.parse(data) });
        }
      }
    } catch { /* the harness is shutting down */ }
  })();

  let closing = false;
  const handle = async (req, res) => {
    if (req.method === 'POST' && req.url === '/__rpc') {
      let body = '';
      for await (const chunk of req) body += chunk;
      const { channel, args = [] } = JSON.parse(body || '{}');
      if (channel === 'app:info') {
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ version: PKG.version, tauri: '2', platform: process.platform, arch: hostArch(), dataDir }));
        return;
      }
      if (channel === 'app:check-updates') {
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ status: 'current', current: PKG.version, latest: PKG.version, message: '', downloadable: false, size: 0 }));
        return;
      }
      // Test-only seeding for the auto-save rule e2e (item 17): create an automate-mode
      // agent connection, then import catalog listings through the agent catalog route.
      // Both are shipped product routes; the harness just keeps the agent token between
      // the two calls so a test can stage what a scheduled check will find. The agent
      // routes also need the launch's X-Fistbump-Instance discovery value.
      const agentInstance = () => JSON.parse(fs.readFileSync(path.join(dataDir, '.agent-endpoint.json'), 'utf8')).instance;
      if (channel === 'test:agentConnect') {
        const r = await fetch(`${apiBase}/v1/agent-connections`, {
          method: 'POST',
          headers: { Authorization: authHeader, 'Content-Type': 'application/json' },
          body: JSON.stringify({ name: args[0] || 'E2E', mode: 'automate' }),
        });
        const body = await r.json();
        if (r.ok) agentToken = body.token || '';
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify(r.ok ? { ok: true } : { error: body.error || { code: 'failed', message: 'agent connection failed' } }));
        return;
      }
      if (channel === 'test:takeEvents') {
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify(pushed.splice(0)));
        return;
      }
      // Item 64: one agent request with a connection that has the permissions given, as an MCP client would send it.
      if (channel === 'test:agentRequest') {
        const [{ mode = 'review', scopes = [], method = 'GET', path: target, body } = {}] = args;
        const made = await fetch(`${apiBase}/v1/agent-connections`, {
          method: 'POST',
          headers: { Authorization: authHeader, 'Content-Type': 'application/json' },
          body: JSON.stringify({ name: 'E2E agent', mode, scopes }),
        }).then(r => r.json());
        const r = await fetch(`${apiBase}${target}`, {
          method,
          headers: { Authorization: ['Bearer', made.token].join(' '), 'Content-Type': 'application/json', 'X-Fistbump-Instance': agentInstance() },
          body: body === undefined ? undefined : JSON.stringify(body),
        });
        const text = await r.text();
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ status: r.status, body: text ? JSON.parse(text) : null }));
        return;
      }
      if (channel === 'test:catalogImport') {
        const r = await fetch(`${apiBase}/v1/agent/catalog`, {
          method: 'POST',
          headers: { Authorization: ['Bearer', agentToken].join(' '), 'Content-Type': 'application/json',
            'X-Fistbump-Instance': agentInstance() },
          body: JSON.stringify(args[0]),
        });
        const text = await r.text();
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(r.ok ? text : JSON.stringify({ error: { code: 'failed', message: `catalog import failed: ${r.status} ${text}` } }));
        return;
      }
      if (channel === 'resume:previewPdf' || channel === 'tailored:previewPdf') {
        const p = channel === 'resume:previewPdf' ? '/v1/resume/export' : `/v1/tailored-resumes/${args[0]}/export`;
        const style = channel === 'resume:previewPdf' ? args[0] : args[1];
        const payload = { format: 'pdf', ...(style ? { style } : {}) };
        const r = await fetch(`${apiBase}${p}`, {
          method: 'POST',
          headers: { Authorization: authHeader, 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        const buf = Buffer.from(await r.arrayBuffer());
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ data_base64: buf.toString('base64') }));
        return;
      }
      // Item 90: the desktop shell asks where to save the kit; the harness saves it under the data
      // folder instead and answers the same {saved, path} the shell does.
      if (channel === 'applications:exportKit') {
        const r = await fetch(`${apiBase}/v1/applications/${args[0]}/kit`, { headers: { Authorization: authHeader } });
        res.writeHead(200, { 'content-type': 'application/json' });
        if (!r.ok) { res.end(await r.text()); return; }
        const dir = path.join(dataDir, 'kits');
        fs.mkdirSync(dir, { recursive: true });
        const file = path.join(dir, `kit-${args[0]}.zip`);
        fs.writeFileSync(file, Buffer.from(await r.arrayBuffer()));
        res.end(JSON.stringify({ saved: true, path: file, disposition: r.headers.get('content-disposition'), nosniff: r.headers.get('x-content-type-options') }));
        return;
      }
      // Item 32: a mock provider endpoint so e2e exercises the native Anthropic and Gemini
      // adapters end to end. The mock speaks on loopback (the backend reaches it), answers
      // both message shapes, and records every request for assertions.
      if (channel === 'ai:mockProvider') {
        const provider = args[0] === 'gemini' ? 'gemini' : 'anthropic';
        let rec = mockProviders[provider];
        if (!rec) {
          const seen = [];
          const srv = http.createServer(async (req, res) => {
            let body = '';
            for await (const chunk of req) body += chunk;
            seen.push({
              path: req.url,
              'x-api-key': req.headers['x-api-key'] || null,
              'x-goog-api-key': req.headers['x-goog-api-key'] || null,
              'anthropic-version': req.headers['anthropic-version'] || null,
              body: JSON.parse(body || '{}'),
            });
            const reply = req.url.endsWith('/messages')
              ? { content: [{ type: 'text', text: 'pong from the mock' }] }
              : { candidates: [{ content: { parts: [{ text: 'pong from the mock' }] } }] };
            res.writeHead(200, { 'content-type': 'application/json' });
            res.end(JSON.stringify(reply));
          });
          await new Promise(resolve => srv.listen(0, '127.0.0.1', resolve));
          rec = { srv, seen, port: srv.address().port };
          mockProviders[provider] = rec;
        }
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ provider, base_url: `http://127.0.0.1:${rec.port}${provider === 'gemini' ? '/v1beta' : '/v1'}` }));
        return;
      }
      if (channel === 'ai:mockRequests') {
        const rec = mockProviders[args[0]];
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify(rec ? rec.seen : []));
        return;
      }
      const route = routeRequest(channel, args);
      if (!route) {
        res.writeHead(200, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ error: { code: 'not_found', message: `Unsupported test channel: ${channel}`, details: null } }));
        return;
      }
      const [method, urlPath, payload] = route;
      const r = await fetch(`${apiBase}${urlPath}`, {
        method,
        headers: { Authorization: authHeader, ...(payload !== undefined ? { 'Content-Type': 'application/json' } : {}) },
        ...(payload !== undefined ? { body: JSON.stringify(payload) } : {}),
      });
      const text = r.status === 204 ? '{"ok":true}' : await r.text();
      res.writeHead(200, { 'content-type': 'application/json' });
      res.end(text);
      return;
    }

    if (req.url === '/__events') {
      // Server-sent-events proxy for the event bus (item 14 e2e): the page opens
      // EventSource here; the harness holds the bearer token and forwards frames.
      res.writeHead(200, {
        'content-type': 'text/event-stream',
        'cache-control': 'no-cache',
        'connection': 'keep-alive',
      });
      try {
        const r = await fetch(`${apiBase}/v1/events/stream`, { headers: { Authorization: authHeader } });
        const reader = r.body.getReader();
        req.on('close', () => { reader.cancel().catch(() => {}); });
        for (;;) {
          const { done, value } = await reader.read();
          if (done) break;
          res.write(value);
        }
      } catch {
        // The backend went away; the page's EventSource reconnects on its own.
      }
      res.end();
      return;
    }

    if (req.url === '/__shim.js') {
      res.writeHead(200, { 'content-type': 'text/javascript; charset=utf-8' });
      res.end(CLIENT_SHIM);
      return;
    }

    const reqPath = (req.url || '/').split('?')[0];
    const rel = reqPath === '/' ? 'index.html' : reqPath.replace(/^\/+/, '');
    const full = path.join(RENDERER, rel);
    if (!full.startsWith(RENDERER) || !fs.existsSync(full) || fs.statSync(full).isDirectory()) {
      res.writeHead(404);
      res.end('Not found');
      return;
    }
    if (rel === 'index.html') {
      const html = fs.readFileSync(full, 'utf8').replace(
        '<script src="js/tauri-bridge.js" defer></script>',
        '<script src="/__shim.js" defer></script>\n        <script src="js/tauri-bridge.js" defer></script>'
      );
      res.writeHead(200, { 'content-type': MIME['.html'] });
      res.end(html);
      return;
    }
    res.writeHead(200, { 'content-type': MIME[path.extname(full)] || 'application/octet-stream' });
    fs.createReadStream(full).pipe(res);
  };
  const server = http.createServer((req, res) => handle(req, res).catch((error) => {
    // A request still in flight when the backend stops fails here; that is not a test failure.
    if (!closing) console.error('harness request failed:', error);
    res.destroy();
  }));

  await new Promise((resolve) => server.listen(0, HOST, resolve));
  const url = `http://${HOST}:${server.address().port}/`;
  return {
    url,
    dataDir,
    agentRequest(token, route, body) {
      return fetch(`${apiBase}/v1/agent/${route}`, {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json',
          'X-Fistbump-Instance': JSON.parse(fs.readFileSync(path.join(dataDir, '.agent-endpoint.json'), 'utf8')).instance },
        body: JSON.stringify(body),
      });
    },
    async close() {
      closing = true;
      busAbort.abort();
      for (const rec of Object.values(mockProviders)) await new Promise(resolve => rec.srv.close(resolve));
      // The page is still open here: drop its connections so an unfinished request cannot hold up teardown.
      await new Promise((resolve) => { server.close(resolve); server.closeAllConnections(); });
      await stopBackend(child);
    },
  };
}

module.exports = { startHarness };
