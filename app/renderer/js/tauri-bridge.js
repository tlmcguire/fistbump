// Tauri v2 bridge implementing `window.api` for the renderer.
// Skips initialization when a test harness or mock already defines `window.api`.
(() => {
  if (window.api || !window.__TAURI__) return;

  const { invoke } = window.__TAURI__.core;
  const { listen } = window.__TAURI__.event;
  const { getCurrentWebview } = window.__TAURI__.webview;

  const call = (channel, ...args) => invoke('ipc_call', { channel, args });

  const bytesToBase64 = (input) => {
    const view = input instanceof ArrayBuffer
      ? new Uint8Array(input)
      : ArrayBuffer.isView(input)
        ? new Uint8Array(input.buffer, input.byteOffset, input.byteLength)
        : null;
    if (!view) return '';
    let binary = '';
    const chunk = 0x8000;
    for (let i = 0; i < view.length; i += chunk) {
      binary += String.fromCharCode(...view.subarray(i, i + chunk));
    }
    return btoa(binary);
  };

  const detectPlatform = () => {
    const raw = window.__TAURI_INTERNALS__?.metadata?.currentPlatform || '';
    if (raw === 'macos' || raw === 'darwin') return 'darwin';
    if (raw === 'windows' || raw === 'win32') return 'win32';
    if (raw === 'linux') return 'linux';
    const ua = navigator.userAgent || '';
    if (ua.includes('Mac')) return 'darwin';
    if (ua.includes('Win')) return 'win32';
    return 'linux';
  };

  const platform = detectPlatform();
  const isMac = platform === 'darwin';

  // Backend event bus. The Tauri host keeps one server-sent-events
  // stream open to the backend (src-tauri/src/backend.rs) and re-broadcasts
  // every frame as a `backend:event` IPC event; this shared listener
  // re-dispatches it as a `fistbump:events` CustomEvent, so views get push
  // updates without opening a connection or polling. The renderer never sees
  // the backend URL or token: everything crosses the IPC boundary the app
  // already uses. Views without the bus (test harnesses, mocks) keep their
  // fetch-on-open behavior; `window.api.eventsBus.available` tells them apart.
  if (window.__TAURI__) {
    listen('backend:event', (event) => {
      const payload = event?.payload || {};
      window.dispatchEvent(new CustomEvent('fistbump:events', {
        detail: {name: String(payload.name || ''), data: payload.data},
      }));
    });
  }

  // Block browser-style keyboard zoom shortcuts (Cmd/Ctrl + +/-/0) while keeping Settings text size working.
  window.addEventListener('keydown', (event) => {
    const mod = isMac ? event.metaKey : event.ctrlKey;
    if (mod && ['+', '=', '-', '_', '0'].includes(event.key)) {
      event.preventDefault();
    }
  }, true);

  window.api = {
    platform,

    // The event bus marker: views check this to decide between push
    // updates and their polling fallback. Only the real bridge sets it. Named
    // eventsBus because `events` is the calendar-events namespace.
    eventsBus: {available: true},

    setZoom: (factor) => {
      if ([0.9, 1, 1.15, 1.3].includes(factor)) {
        getCurrentWebview().setZoom(factor).catch(() => {});
        // Zoom shrinks the page's own width (a 1240px window at 130% is a 954px page), which trips the compact layouts
        // in a window that looks roomy. The smallest window grows with the zoom, so the page keeps its proportions.
        const win = window.__TAURI__?.window;
        if (win?.getCurrentWindow && win?.LogicalSize) {
          win.getCurrentWindow().setMinSize(new win.LogicalSize(Math.round(760 * factor), Math.round(520 * factor))).catch(() => {});
        }
      }
    },

    onBackendRestarted: (cb) => {
      listen('backend:restarted', () => cb());
    },
    onBackendReady: (cb) => {
      listen('backend:ready', () => cb());
    },

    error: {
      details: () => call('error:details'),
      copyDetails: () => call('error:copyDetails'),
      quit: () => call('error:quit'),
    },

    connectors: {
      link: (url) => call('connectors:link', url),
      posting: (board, jobId) => call('connectors:posting', board, jobId),
      watchBoard: (board) => call('connectors:watchBoard', board),
      search: (query) => call('connectors:search', query),
      suggest: (query) => call('connectors:suggest', query),
      progress: () => call('connectors:progress'),
      list: () => call('connectors:list'),
      categories: () => call('connectors:categories'),
      locationRadius: (query) => call('connectors:location-radius', query),
      discover: (body) => call('connectors:discover', body),
      logo: (url, board) => call('connectors:logo', url, board),
      cancelSearch: () => call('connectors:cancel-search'),
      import: (postings) => call('connectors:import', postings),
    },

    // relevance feedback on search results. The vote is stored on this computer and
    // only nudges the next run of a relevance search; it is never sent to a provider.
    search: {
      feedback: (vote) => call('search:feedback', vote),
      // instant search over the person's own saved jobs and applications (local FTS5).
      local: (q, limit) => call('search:local', { q, limit }),
    },

    resume: {
      get: () => call('resume:get'),
      putProfile: (profile) => call('resume:putProfile', profile),
      preview: () => call('resume:preview'),
      createExperience: (entry) => call('experiences:create', entry),
      updateExperience: (id, entry) => call('experiences:update', id, entry),
      deleteExperience: (id) => call('experiences:delete', id),
      createEducation: (entry) => call('education:create', entry),
      updateEducation: (id, entry) => call('education:update', id, entry),
      deleteEducation: (id) => call('education:delete', id),
      importFile: () => call('resume:importFile'),
      importData: (filename, bytes) => call('resume:importData', filename, bytesToBase64(bytes)),
      importText: (text) => call('resume:importText', text),
      importApply: (body) => call('resume:importApply', body),
      audit: (style) => call('resume:audit', style),
      health: (jobId) => call('resume:health', jobId),
      export: (format, style) => call('resume:export', format, style),
      previewPdf: (style) => call('resume:previewPdf', style),
    },

    tracks: {
      list: () => call('tracks:list'),
      create: (body) => call('tracks:create', body),
      rename: (id, name) => call('tracks:rename', id, name),
      delete: (id) => call('tracks:delete', id),
    },
    lock: {
      status: () => call('lock:status'),
      enable: (password) => call('lock:enable', password),
      unlock: (password) => call('lock:unlock', password),
      lock: () => call('lock:lock'),
      change: (current, password) => call('lock:change', current, password),
      recover: (secret, password) => call('lock:recover', secret, password),
      disable: (password) => call('lock:disable', password),
    },
    resumes: {
      list: (track) => call('resumes:list', track),
      get: (id) => call('resumes:get', id),
      diff: (id, otherId) => call('resumes:diff', id, otherId),
      create: (body) => call('resumes:create', body),
      update: (id, body) => call('resumes:update', id, body),
      delete: (id) => call('resumes:delete', id),
      diff: (id, compareId) => call('resumes:diff', id, compareId),
    },

    revisions: {
      create: (body) => call('revisions:create', body),
      queue: (body) => call('revisions:queue', body),
      list: (jobId) => call('revisions:list', jobId),
      get: (id) => call('revisions:get', id),
      cancel: (id) => call('revisions:cancel', id),
      delete: (id) => call('revisions:delete', id),
    },

    suggestions: {
      accept: (rid, sid) => call('suggestions:accept', rid, sid),
      reject: (rid, sid) => call('suggestions:reject', rid, sid),
      edit: (rid, sid, text) => call('suggestions:edit', rid, sid, text),
    },

    tailored: {
      create: (revisionId) => call('tailored:create', revisionId),
      createBlank: (jobId, baseResumeId) => call('tailored:createBlank', jobId, baseResumeId),
      list: (jobId) => call('tailored:list', jobId),
      library: (q, track) => call('tailored:library', q, track),
      get: (id) => call('tailored:get', id),
      update: (id, content) => call('tailored:update', id, content),
      diff: (id) => call('tailored:diff', id),
      delete: (id) => call('tailored:delete', id),
      export: (id, format, style) => call('tailored:export', id, format, style),
      exportPacket: (id, style) => call('tailored:exportPacket', id, style),
      previewPdf: (id, style) => call('tailored:previewPdf', id, style),
    },

    sources: {
      status: () => call('sources:status'),
      test: (source) => call('sources:test', source),
      setKeys: (keys) => call('sources:setKeys', keys),
    },

    ai: {
      status: () => call('ai:status'),
      setMode: (mode) => call('ai:setMode', mode),
      setRemote: (remote) => call('ai:setRemote', remote),
      clearRemote: () => call('ai:clearRemote'),
      test: (engine) => call('ai:test', engine),
    },

    shell: {
      showItem: (filePath) => call('shell:showItem', filePath),
    },

    agents: {
      list: () => call('agents:list'),
      create: (body) => call('agents:create', body),
      updateScopes: (id, scopes) => call('agents:updateScopes', id, scopes),
      revoke: (id) => call('agents:revoke', id),
      setup: () => call('agents:setup'),
      activity: () => call('agents:activity'),
      approvals: () => call('agents:approvals'),
      approvalCount: () => call('agents:approvalCount'),
      decide: (id, decision) => call('agents:decide', id, decision),
      submitShare: (id) => call('agents:submit-share', id),
    },

    catalog: {
      collections: () => call('catalog:collections'),
      previewAlert: (body) => call('catalog:previewAlert', body),
      importAlert: (body) => call('catalog:importAlert', body),
      save: (id) => call('catalog:save', id),
    },

    settings: {
      get: () => call('settings:get'),
      put: (values) => call('settings:put', values),
    },
    intelligence: {
      get: () => call('intelligence:get'),
      brief: () => call('intelligence:brief'),
      forget: () => call('intelligence:forget'),
      setLearning: (enabled) => call('intelligence:setLearning', enabled),
      putSkill: (body) => call('intelligence:putSkill', body),
      deleteSkill: (id) => call('intelligence:deleteSkill', id),
      putPreference: (body) => call('intelligence:putPreference', body),
      deletePreference: (id) => call('intelligence:deletePreference', id),
      feedback: (body) => call('intelligence:feedback', body),
      putMute: (body) => call('intelligence:putMute', body),
      deleteMute: (id) => call('intelligence:deleteMute', id),
      putWin: (body) => call('intelligence:putWin', body),
      deleteWin: (id) => call('intelligence:deleteWin', id),
      useWin: (id) => call('intelligence:useWin', id),
      dismissWin: (id) => call('intelligence:dismissWin', id),
      putCareer: (body) => call('intelligence:putCareer', body),
      packet: (since) => call('intelligence:packet', since),
      explain: (jobId) => call('intelligence:explain', jobId),
      stories: (jobId) => call('intelligence:stories', jobId),
      exportBackup: (body) => call('intelligence:exportBackup', body),
      importBackup: (body) => call('intelligence:importBackup', body),
    },
    automation: {
      testWebhook: () => call('automation:testWebhook'),
    },

    // the weekly review
    digest: {
      list: () => call('digest:list'),
      get: (week, options) => call('digest:get', week, options),
      generate: (body) => call('digest:generate', body),
    },

    storage: {
      report: () => call('storage:report'),
      cleanup: (payload) => call('storage:cleanup', payload),
      exportFull: () => call('export:full'),
      importFull: (doc) => call('import:full', doc),
      backupDrill: (body) => call('backup:drill', body),
    },

    // "What left my machine".
    outbound: {
      list: () => call('outbound:list'),
      clear: () => call('outbound:clear'),
    },
    // the database integrity check and guided repair.
    integrity: {
      status: () => call('integrity:status'),
      check: (body) => call('integrity:check', body),
      repair: (body) => call('integrity:repair', body),
    },

    app: {
      info: () => call('app:info'),
      checkForUpdates: () => call('app:check-updates'),
      showDataFolder: () => call('app:show-data-folder'),
      reset: (phrase) => call('app:reset', phrase),
      finishReset: () => call('app:finish-reset'),
      openReleases: (url) => call('app:open-releases', url),
      downloadUpdate: () => call('app:download-update'),
      cancelUpdate: () => call('app:cancel-update'),
      openUpdate: () => call('app:open-update'),
      installUpdate: () => call('app:install-update'),
      onUpdateProgress: (cb) => {
        listen('update:progress', (event) => {
          const payload = event.payload || {};
          cb(payload.received ?? 0, payload.total ?? 0);
        });
      },
      onOpenSettings: (cb) => {
        listen('app:open-settings', () => cb());
      },
    },

    //opt-in desktop integration (desktop.rs): global shortcut, menu-bar item, notifications, deep links
    reflections: {
      list: (applicationId) => call('reflections:list', applicationId),
      create: (applicationId, b) => call('reflections:create', applicationId, b),
      update: (id, b) => call('reflections:update', id, b),
      delete: (id) => call('reflections:delete', id),
    },
    journal: {
      list: (applicationId) => call('journal:list', applicationId),
      create: (applicationId, b) => call('journal:create', applicationId, b),
      update: (id, b) => call('journal:update', id, b),
      delete: (id) => call('journal:delete', id),
    },
    pipelineTemplates: {
      list: () => call('pipelineTemplates:list'),
      create: (b) => call('pipelineTemplates:create', b),
      update: (id, b) => call('pipelineTemplates:update', id, b),
      delete: (id) => call('pipelineTemplates:delete', id),
      apply: (id, b) => call('pipelineTemplates:apply', id, b),
    },
    watchlist: {
      quiet: (q) => call('watchlist:quiet', q || {}),
    },
    references: {
      list: (applicationId) => call('references:list', applicationId),
      create: (applicationId, b) => call('references:create', applicationId, b),
      update: (id, b) => call('references:update', id, b),
      delete: (id) => call('references:delete', id),
    },
    offers: {
      list: () => call('offers:list'),
      setDeadline: (id, deadline) => call('offers:setDeadline', id, { deadline }),
      negotiationSheet: (id, b) => call('offers:negotiationSheet', id, b),
    },
    events: {
      list: (q) => call('events:list', q || {}),
      create: (b) => call('events:create', b),
      update: (id, b) => call('events:update', id, b),
      delete: (id) => call('events:delete', id),
      previewIcs: (body) => call('events:previewIcs', body),
      applyIcs: (body) => call('events:applyIcs', body),
    },
    calendar: {
      feeds: () => call('calendar:feeds'),
      addFeed: (url) => call('calendar:add-feed', url),
      clearFeeds: () => call('calendar:clear-feeds'),
      busy: () => call('calendar:busy'),
      openIcs: (name, text) => call('calendar:open-ics', name, text),
    },

    community: {
      similar: (words) => call('relay:similar', words),
      report: (body) => call('relay:report', body),
      shareBoards: (body) => call('relay:share-boards', body),
      boards: () => call('relay:boards'),
      shareListing: (body) => call('relay:share-listing', body),
      listings: () => call('relay:listings'),
      pluginInstall: (body) => call('relay:plugin-install', body),
    },

    desktop: {
      setShortcut: (on) => call('app:setShortcut', Boolean(on)),
      setTray: (on, info) => call('app:setTray', Boolean(on), info || {}),
      notify: (title, body) => call('app:notify', title, body || ''),
      requestPermission: () => call('app:notify-permission'),
      autostart: () => call('app:autostart'),
      setAutostart: (on) => call('app:autostart-set', Boolean(on)),
      onFocusSearch: (cb) => { listen('app:focus-search', () => cb()); },
      onDeepLink: (cb) => { listen('app:deep-link', (event) => cb(String(event.payload || ''))); },
      setMenuState: (state) => call('app:setMenuState', state || {}),
      menuModel: () => call('app:menuModel'),
      menuInvoke: (id) => call('app:menuInvoke', String(id || '')),
      onMenu: (cb) => { listen('app:menu', (event) => cb(String(event.payload || ''))); },
    },

    jobs: {
      parse: (t) => call('jobs:parse', t),
      create: (b) => call('jobs:create', b),
      list: (q, opts) => call('jobs:list', q, opts),
      get: (id) => call('jobs:get', id),
      similar: (id) => call('jobs:similar', id),
      moreLike: (b) => call('jobs:moreLike', b),
      similarApplications: (id) => call('jobs:similarApplications', id),
      semanticRelated: (id) => call('jobs:semanticRelated', id),
      update: (id, b) => call('jobs:update', id, b),
      delete: (id) => call('jobs:delete', id),
      deletePreview: (body) => call('jobs:delete-preview', body),
      batch: (body) => call('jobs:batch', body),
      compare: (body) => call('jobs:compare', body),
      analyze: (id) => call('jobs:analyze', id),
      analyzeBatch: (ids) => call('jobs:analyzeBatch', ids),
      analyzeText: (t) => call('jobs:analyzeText', t),
      archive: (id, opts) => call('jobs:archive', id, opts),
      unarchive: (id) => call('jobs:unarchive', id),
      trash: (id) => call('jobs:trash', id),
      restore: (id) => call('jobs:restore', id),
    },

    cost: {
      analyze: (body) => call('cost:analyze', body),
      compare: (body) => call('cost:compare', body),
    },
    adjacent: {
      list: () => call('adjacent:list'),
      mute: (body) => call('adjacent:mute', body),
    },
    market: {
      pack: () => call('market:pack'),
      occupation: (body) => call('market:occupation', body),
      signals: (body) => call('market:signals', body),
      refresh: (body) => call('market:refresh', body),
    },

    modelRouting: {
      get: () => call('modelRouting:get'),
    },
    models: {
      list: () => call('models:list'),
      get: (id) => call('models:get', id),
      download: (id) => call('models:download', id),
      downloadStatus: (id) => call('models:downloadStatus', id),
      cancelDownload: (id) => call('models:cancelDownload', id),
      delete: (id) => call('models:delete', id),
    },

    applications: {
      submittedPacket: id => call('applications:submittedPacket', id),
      recordPacket: (id, archive) => call('applications:recordPacket', id, {archive}),
      exportKit: id => call('applications:exportKit', id),
      // the deterministic interview prep pack, built when the stage moved to Interviewing.
      prep: id => call('applications:prep', id),
      list: (filters) => call('applications:list', filters),
      stats: () => call('applications:stats'),
      goal: () => call('applications:goal'),
      create: (body) => call('applications:create', body),
      get: (id) => call('applications:get', id),
      events: (id) => call('applications:events', id),
      journey: (id) => call('applications:journey', id),
      update: (id, patch) => call('applications:update', id, patch),
      delete: (id) => call('applications:delete', id),
      bulkStatus: (ids, status) => call('applications:bulkStatus', ids, status),
      archive: (id) => call('applications:archive', id),
      unarchive: (id) => call('applications:unarchive', id),
      bulkArchive: (ids, archived) => call('applications:bulkArchive', ids, archived),
      importCSV: body => call('applications:import', body),
      emailSuggestion: body => call('applications:emailSuggestion', body),
      emailStage: (id, body) => call('applications:emailStage', id, body),
    },

    plugins: {
      list: () => call('plugins:list'),
      catalog: (refresh = false) => call('plugins:catalog', refresh),
      install: (body) => call('plugins:install', body),
      toggle: (id, enabled) => call('plugins:toggle', id, enabled),
      remove: (id) => call('plugins:remove', id),
    },

    searchProfiles: {
      list: () => call('searchProfiles:list'),
      create: (body) => call('searchProfiles:create', body),
      update: (id, body) => call('searchProfiles:update', id, body),
      delete: (id) => call('searchProfiles:delete', id),
    },

    savedSearches: {
      shortlist: (id) => call('savedSearches:shortlist', id),
      shortlistRule: (id, rule) => call('savedSearches:shortlistRule', id, {rule}),
      shortlistPreview: (id, rule) => call('savedSearches:shortlistPreview', id, rule),
      shortlistDismiss: (id, identity, dismissed) => call('savedSearches:shortlistDismiss', id, {identity, dismissed}),
      schedules: () => call('savedSearches:schedules'),
      schedule: (id) => call('savedSearches:schedule', id),
      runSchedule: (id) => call('savedSearches:runSchedule', id),
      history: (id) => call('savedSearches:history', id),
      setSchedule: (id, hours) => call('savedSearches:setSchedule', id, hours),
      list: () => call('savedSearches:list'),
      create: (body) => call('savedSearches:create', body),
      update: (id, body) => call('savedSearches:update', id, body),
      rules: (id, rule) => call('savedSearches:rules', id, rule),
      markSeen: (id, seenKeys) => call('savedSearches:markSeen', id, seenKeys),
      delete: (id) => call('savedSearches:delete', id),
    },

    bullets: {
      list: (filters) => call('bullets:list', filters),
      create: (body) => call('bullets:create', body),
      update: (id, body) => call('bullets:update', id, body),
      delete: (id) => call('bullets:delete', id),
      suggest: (jobId) => call('bullets:suggest', jobId),
      skills: (text) => call('bullets:skills', text),
      insert: (id, body) => call('bullets:insert', id, body),
    },
    answers: {
      list: () => call('answers:list'),
      get: (id) => call('answers:get', id),
      create: (body) => call('answers:create', body),
      update: (id, body) => call('answers:update', id, body),
      delete: (id) => call('answers:delete', id),
      match: (question) => call('answers:match', question),
    },
    draftBlocks: {
      list: (draftId) => call('draftBlocks:list', draftId),
      create: (b) => call('draftBlocks:create', b),
      update: (id, b) => call('draftBlocks:update', id, b),
      delete: (id) => call('draftBlocks:delete', id),
      assemble: (draftId) => call('draftBlocks:assemble', draftId),
    },
    sheets: {
      import: (b) => call('sheets:import', b),
    },
    interviews: {
      create: (appId, b) => call('interviews:create', appId, b),
      list: (appId) => call('interviews:list', appId),
      next: () => call('interviews:next'),
    },
    optimizer: {
      suggest: () => call('optimizer:suggest'),
    },
    demo: {
      seed: () => call('demo:seed'),
      clear: () => call('demo:clear'),
    },
    batchQueue: {
      create: (b) => call('batchQueue:create', b),
      list: () => call('batchQueue:list'),
      decide: (id, b) => call('batchQueue:decide', id, b),
    },
    backup: {
      sync: (b) => call('backup:sync', b),
    },
    conceptTracks: {
      list: () => call('conceptTracks:list'),
      create: (b) => call('conceptTracks:create', b),
      update: (id, b) => call('conceptTracks:update', id, b),
      delete: (id) => call('conceptTracks:delete', id),
    },
    resumeLayouts: {
      list: () => call('resumeLayouts:list'),
      create: (b) => call('resumeLayouts:create', b),
      delete: (id) => call('resumeLayouts:delete', id),
    },
    drafts: {
      decide: (id, b) => call('drafts:decide', id, b),
      list: (jobId) => call('drafts:list', jobId),
      create: (jobId, body) => call('drafts:create', jobId, body),
      update: (jobId, did, body) => call('drafts:update', jobId, did, body),
      delete: (jobId, did) => call('drafts:delete', jobId, did),
    },

    // LinkedIn data export. files are [{name, bytes}]; the zip is read by the backend, in memory.
    linkedin: {
      preview: (files) => call('linkedin:preview', {files: files.map(f => ({name: f.name, data_base64: bytesToBase64(f.bytes)}))}),
      apply: (files, sections) => call('linkedin:apply', {files: files.map(f => ({name: f.name, data_base64: bytesToBase64(f.bytes)})), sections}),
    },

    companies: {
      overview: name => call('companies:overview', name),
    },

    achievements: {
      list: () => call('achievements:list'),
    },
  };

  // Native-style titlebar buttons for the frameless Windows and Linux windows.
  if ((platform === 'win32' || platform === 'linux') && window.__TAURI__.window?.getCurrentWindow) {
    const mountWinControls = () => {
      if (document.querySelector('.win-controls')) return;
      const win = window.__TAURI__.window.getCurrentWindow();
      const bar = document.createElement('div');
      bar.className = 'win-controls';
      bar.setAttribute('aria-label', 'Window controls');
      const addBtn = (label, cls, glyph, onClick) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = `win-btn ${cls}`;
        btn.setAttribute('aria-label', label);
        btn.innerHTML = glyph;
        btn.addEventListener('click', onClick);
        bar.appendChild(btn);
      };
      addBtn('Minimize', 'win-min', '<svg viewBox="0 0 10 10"><path d="M1 5h8"/></svg>', () => win.minimize());
      addBtn('Maximize', 'win-max', '<svg viewBox="0 0 10 10"><rect x="1.5" y="1.5" width="7" height="7"/></svg>', () => win.toggleMaximize());
      addBtn('Close', 'win-close', '<svg viewBox="0 0 10 10"><path d="M2 2l6 6M8 2L2 8"/></svg>', () => win.close());
      document.body.appendChild(bar);
      // The maximize button shows which way it will go: a square to maximize, two squares to restore.
      const maxBtn = bar.querySelector('.win-max');
      const RESTORE = '<svg viewBox="0 0 10 10"><rect x="1.5" y="2.5" width="6" height="6"/><path d="M3 2.5V1.5h5.5v5.5H7.5"/></svg>';
      const MAXIMIZE = '<svg viewBox="0 0 10 10"><rect x="1.5" y="1.5" width="7" height="7"/></svg>';
      const sync = async () => {
        try {
          const max = await win.isMaximized();
          maxBtn.innerHTML = max ? RESTORE : MAXIMIZE;
          maxBtn.setAttribute('aria-label', max ? 'Restore' : 'Maximize');
          document.documentElement.classList.toggle('win-maximized', max);
        } catch { /* the window API is not there (tests) */ }
      };
      sync();
      win.onResized?.(sync);
    };
    // Double-clicking the titlebar maximizes or restores, the way windows behave on these
    // platforms. The drag region takes the window on movement, but a double-click made without
    // moving still reaches the page.
    const attachTitlebarDouble = () => {
      const bar = document.querySelector('.titlebar');
      if (!bar || bar.__dblAttached) return;
      bar.__dblAttached = true;
      bar.addEventListener('dblclick', () => {
        window.__TAURI__.window?.getCurrentWindow?.()?.toggleMaximize?.();
      });
    };
    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', mountWinControls);
      document.addEventListener('DOMContentLoaded', attachTitlebarDouble);
    } else {
      mountWinControls();
      attachTitlebarDouble();
    }
  }

  // Right-click menu for https: links (Open in Browser / Copy Link).
  let ctxMenu = null;
  const closeCtxMenu = () => {
    if (ctxMenu) {
      ctxMenu.remove();
      ctxMenu = null;
    }
  };
  document.addEventListener('click', closeCtxMenu);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeCtxMenu(); });
  window.addEventListener('blur', closeCtxMenu);

  document.addEventListener('contextmenu', (event) => {
    closeCtxMenu();
    const link = event.target?.closest?.('a[href]');
    const href = link?.href || '';
    if (href.startsWith('https://')) {
      event.preventDefault();
      const menu = document.createElement('div');
      menu.className = 'tauri-context-menu';
      menu.setAttribute('role', 'menu');
      const addItem = (label, action) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.setAttribute('role', 'menuitem');
        btn.textContent = label;
        btn.addEventListener('click', () => { closeCtxMenu(); action(); });
        menu.appendChild(btn);
      };
      addItem('Open in Browser', () => call('app:open-releases', href));
      addItem('Copy Link', () => navigator.clipboard?.writeText?.(href).catch(() => {}));
      const cx = event.clientX, cy = event.clientY;
      menu.style.left = `${cx}px`;
      menu.style.top = `${cy}px`;
      document.body.appendChild(menu);
      requestAnimationFrame(() => {
        if (!menu.isConnected) return;
        const rect = menu.getBoundingClientRect();
        menu.style.left = `${Math.min(cx, window.innerWidth - rect.width - 8)}px`;
        menu.style.top = `${Math.min(cy, window.innerHeight - rect.height - 8)}px`;
      });
      ctxMenu = menu;
      return;
    }
    const editable = event.target?.closest?.('input, textarea, [contenteditable="true"]');
    const hasSelection = Boolean(window.getSelection?.()?.toString?.().trim());
    if (!editable && !hasSelection) {
      event.preventDefault();
    }
  });
})();
