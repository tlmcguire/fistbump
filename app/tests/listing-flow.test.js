// Tests for the cached-first search, the explained resume fit, and the shared listing pieces. The renderer is plain
// scripts, so each one is loaded into a bare context with just what it touches.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const renderer = path.join(__dirname, '..', 'renderer');
const read = rel => fs.readFileSync(path.join(renderer, rel), 'utf8');

const memoryStorage = () => {
  const map = new Map();
  return {
    getItem: k => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => { map.set(k, String(v)); },
    removeItem: k => { map.delete(k); },
    map,
  };
};
const load = (file, extra = {}) => {
  const sandbox = {window: {}, ...extra};
  vm.createContext(sandbox);
  vm.runInContext(read(file), sandbox);
  return sandbox;
};

// ---------- pasted listings ----------

test('a long LinkedIn search result URL remains a link and uses the selected posting ID', () => {
  const {PostingInput} = load('js/posting-input.js', {URL}).window;
  const raw = `https://www.linkedin.com/jobs/search-results/?currentJobId=4494373334&eBP=${'x'.repeat(500)}&trackingId=private`;
  assert.equal(PostingInput.link(raw), 'https://www.linkedin.com/jobs/view/4494373334/');
  assert.equal(PostingInput.looksLikePosting(raw), false);
});

test('a copied CEIPAL link and description are separated while body links stay in the text', () => {
  const {PostingInput} = load('js/posting-input.js', {URL}).window;
  const source = 'https://candidateportal.ceipal.com/job-details/3H5CCkIkgzZFFifha9d3B97GdAGpqijLTmHahML8L2w';
  const text = 'Software Engineer at Acme\nBuild APIs using Go.\n\nBenefits at https://example.org/benefits';
  for (const paste of [
    `${source}#.job_boards.LinkedIn\n\n${text}`,
    `${text}\n\nListing URL: ${source}`,
    `${source} ${text}`,
  ]) {
    const result = PostingInput.split(paste);
    assert.equal(result.url, source);
    assert.equal(result.text, text);
    assert.equal(PostingInput.looksLikePosting(paste), true);
  }
});

// ---------- search state ----------

test('a search has one key whatever order its fields were written in', () => {
  const {SearchState} = load('js/search-state.js', {localStorage: memoryStorage()}).window;
  assert.equal(SearchState.queryKey({a: 1, b: [2]}), SearchState.queryKey({b: [2], a: 1}));
  assert.notEqual(SearchState.queryKey({a: 1}), SearchState.queryKey({a: 2}));
});

test('kept results come back for the same search, expire, and survive a restart through storage', () => {
  const storage = memoryStorage();
  const first = load('js/search-state.js', {localStorage: storage}).window.SearchState;
  const query = {keywords: ['go'], limit: 25};
  const data = {postings: [{id: 1}], matched: 1};
  first.put(query, data, 1000);
  assert.deepEqual(first.get(query, 2000).data, data);
  assert.equal(first.get({keywords: ['rust']}, 2000), null);
  assert.equal(first.get(query, 1000 + first.MAX_AGE + 1), null, 'old answers are not shown first');

  //a new window reads what the last one kept
  const second = load('js/search-state.js', {localStorage: storage}).window.SearchState;
  assert.deepEqual(second.get(query, 2000).data, data);
});

test('only the newest few searches are kept, and a full or missing storage does not break the cache', () => {
  const {SearchState} = load('js/search-state.js', {localStorage: {getItem: () => null, setItem() { throw new Error('full'); }, removeItem() {}}}).window;
  for (let i = 0; i < 10; i++) SearchState.put({n: i}, {postings: [{id: i}]}, 1000);
  assert.equal(SearchState.get({n: 0}, 1001), null, 'the oldest was dropped');
  assert.ok(SearchState.get({n: 9}, 1001), 'the newest is still there');
  const bare = load('js/search-state.js').window.SearchState; //no localStorage at all
  bare.put({n: 1}, {postings: []}, 1000);
  assert.ok(bare.get({n: 1}, 1001));
});

test('diff says what is new or gone, and whether the rows would move', () => {
  const {SearchState} = load('js/search-state.js').window;
  const key = p => p.id;
  assert.equal(SearchState.diff([{id: 1}, {id: 2}], [{id: 1}, {id: 2}], key).same, true);
  const d = SearchState.diff([{id: 1}, {id: 2}], [{id: 3}, {id: 1}, {id: 2}], key);
  assert.deepEqual(d.added.map(key), [3]);
  assert.equal(d.removed.length, 0);
  assert.equal(d.same, false);
  assert.equal(SearchState.diff([{id: 1}, {id: 2}], [{id: 2}, {id: 1}], key).same, false, 'a reorder moves rows');
});

test('relax takes off only the fields a filter set, and never changes the original', () => {
  const {SearchState} = load('js/search-state.js').window;
  const query = {keywords: ['go'], pay_min: 150000, pay_max: 0, work_mode: 'Remote', min_fit: 60, categories: ['x'], exclude: ['senior']};
  const relaxed = SearchState.relax(query, ['search-pay-min']);
  assert.equal(relaxed.pay_min, 0);
  assert.equal(relaxed.work_mode, 'Remote');
  assert.deepEqual(relaxed.keywords, ['go']);
  assert.equal(query.pay_min, 150000);
  assert.equal(SearchState.relax(query, ['search-min-fit']).min_fit, 0);
  assert.equal(SearchState.relax(query, ['search-work-mode']).work_mode, 'Any');
  assert.equal(SearchState.canRelax(['search-pay-min']), true);
  assert.equal(SearchState.canRelax(['search-use-resume']), false, 'turning the resume off is not a way to find more');
  assert.equal(SearchState.canRelax([]), false);
});

test('bestRelaxation offers the one filter whose removal gains the most, and nothing when no filter is worth it', async () => {
  const {SearchState} = load('js/search-state.js').window;
  const query = {pay_min: 150000, work_mode: 'Remote', posted_within: 7};
  const filters = [
    {text: 'Pay at least $150k', ids: ['search-pay-min']},
    {text: 'Remote only', ids: ['search-work-mode']},
    {text: 'Posted in the last 7 days', ids: ['search-posted']},
    {text: 'Resume not used', ids: ['search-use-resume']},
  ];
  const counts = q => (q.pay_min === 0 ? 41 : q.work_mode === 'Any' ? 9 : q.posted_within === 0 ? 4 : 2);
  const seen = [];
  const best = await SearchState.bestRelaxation(query, filters, 2, async q => { seen.push(q); return counts(q); });
  assert.equal(best.filter.text, 'Pay at least $150k');
  assert.equal(best.count, 41);
  assert.equal(seen.length, 3, 'a filter that cannot be relaxed is never probed');

  const none = await SearchState.bestRelaxation(query, filters, 2, async () => 3);
  assert.equal(none, null, 'a gain of one is not worth interrupting for');
});

test('bestRelaxation stops probing as soon as a newer search starts, and skips a probe that fails', async () => {
  const {SearchState} = load('js/search-state.js').window;
  const filters = [{text: 'a', ids: ['search-pay-min']}, {text: 'b', ids: ['search-posted']}];
  let calls = 0, stale = false;
  const result = await SearchState.bestRelaxation({}, filters, 0, async () => { calls++; stale = true; return 50; }, {isStale: () => stale});
  assert.equal(result, null);
  assert.equal(calls, 1);
  const flaky = await SearchState.bestRelaxation({}, filters, 0, async q => { if (q.pay_min === 0) throw new Error('x'); return 20; });
  assert.equal(flaky.filter.text, 'b');
});

test('age words the kept results in minutes and hours', () => {
  const {SearchState} = load('js/search-state.js').window;
  assert.equal(SearchState.age(1000, 1000), 'just now');
  assert.equal(SearchState.age(0, 3 * 60000), '3 minutes ago');
  assert.equal(SearchState.age(0, 60 * 60000), '1 hour ago');
});

// ---------- fit ----------

const analysis = () => ({
  required: {
    tech: {
      matched: [{skill: 'Go', experience_ids: [1, 2]}, {skill: 'SQL', experience_ids: [2]}],
      likely: [{skill: 'Redis', because: 'memcached'}],
      missing: ['Kubernetes', 'Terraform'],
    },
    soft: {matched: [], likely: [], missing: [], unmentioned: ['leadership']},
  },
  preferred: {tech: {matched: [], likely: [], missing: ['Rust']}, soft: {matched: [], likely: [], missing: [], unmentioned: []}},
  score: 0.5,
});

test('fit with no corrections reproduces the backend score, and names the strongest evidence and the biggest gap', () => {
  const {Fit} = load('js/fit.js', {localStorage: memoryStorage()}).window;
  const adj = Fit.adjust(analysis(), {});
  assert.equal(adj.total, 5);
  assert.equal(adj.score, (2 + 0.5) / 5); //the backend: matched plus half of likely, over all required
  assert.equal(adj.percent, 50);
  assert.equal(adj.strongest.skill, 'Go', 'shown in the most roles');
  assert.equal(adj.gap, 'Kubernetes', 'the first one the posting asks for');
  assert.equal(adj.corrected, 0);
});

test('"I have this" and "Not a requirement" change the score the way the backend would count them', () => {
  const {Fit} = load('js/fit.js', {localStorage: memoryStorage()}).window;
  const have = Fit.adjust(analysis(), {kubernetes: 'have'});
  assert.equal(have.required.missing.length, 1);
  assert.equal(have.required.have.length, 3);
  assert.equal(have.percent, Math.round(((3 + 0.5) / 5) * 100));
  assert.equal(have.gap, 'Terraform');

  const ignored = Fit.adjust(analysis(), {kubernetes: 'ignore', terraform: 'ignore'});
  assert.equal(ignored.total, 3);
  assert.equal(ignored.percent, Math.round(((2 + 0.5) / 3) * 100));
  assert.equal(ignored.gap, null);

  const claimedNeverStrongest = Fit.adjust(analysis(), {go: 'ignore-have', sql: 'ignore-have', kubernetes: 'have'});
  assert.equal(claimedNeverStrongest.strongest, null, 'a skill only claimed is not evidence');

  const everything = Fit.adjust(analysis(), {go: 'ignore', sql: 'ignore', redis: 'ignore', kubernetes: 'ignore', terraform: 'ignore'});
  assert.equal(everything.total, 0);
  assert.equal(everything.percent, 100);
});

test('corrections are kept per listing, can be undone, and the same listing has one key wherever it was opened', () => {
  const storage = memoryStorage();
  const {Fit} = load('js/fit.js', {localStorage: storage}).window;
  assert.equal(Fit.keyFor({board: 'acme', external_id: '7', id: 3}), 'acme/7');
  assert.equal(Fit.keyFor({id: 3}), 'job/3');
  assert.equal(Fit.keyFor({}), '');
  Fit.set('acme/7', 'Kubernetes', 'have');
  Fit.set('acme/7', 'Terraform', 'ignore');
  assert.deepEqual(Fit.get('acme/7'), {kubernetes: 'have', terraform: 'ignore'});
  assert.deepEqual(Fit.get('other/1'), {});
  Fit.set('acme/7', 'Terraform', null);
  assert.deepEqual(Fit.get('acme/7'), {kubernetes: 'have'});
  Fit.reset('acme/7');
  assert.deepEqual(Fit.get('acme/7'), {});
  Fit.set('', 'x', 'have'); //a posting with no key keeps nothing
  assert.equal(storage.map.size === 0 || !JSON.parse(storage.getItem('fistbump.fit-overrides') || '{}')[''], true);
});

test('applyTo rewrites the whole analysis so other views show the same breakdown and score', () => {
  const {Fit} = load('js/fit.js', {localStorage: memoryStorage()}).window;
  const a = Fit.applyTo(analysis(), {kubernetes: 'have', terraform: 'ignore'});
  assert.deepEqual(a.required.tech.missing, []);
  assert.ok(a.required.tech.matched.some(m => m.skill === 'Kubernetes'));
  assert.ok(Math.abs(a.score - (3.5 / 4)) < 1e-9);
  assert.equal(Fit.applyTo(analysis(), {}).score, 0.5, 'nothing corrected, nothing changed');
});

test('a search result row\'s fit follows the corrections that can be read from it', () => {
  const {Fit} = load('js/fit.js', {localStorage: memoryStorage()}).window;
  const fit = {percent: 50, matched: 2, required: 5, missing: ['Kubernetes', 'Terraform'], likely: ['Redis']};
  assert.equal(Fit.adjustFit(fit, {}), fit);
  const shown = Fit.adjustFit(fit, {kubernetes: 'have'});
  assert.equal(shown.matched, 3);
  assert.equal(shown.percent, 70);
  assert.equal(shown.corrected, true);
});

test('each match points at the resume bullet that shows it', () => {
  const {Fit} = load('js/fit.js', {localStorage: memoryStorage()}).window;
  const experiences = [
    {id: 1, job_title: 'Engineer', company_name: 'Acme', description: '- Wrote C++ drivers\n- Built Go services handling 2M requests', impact: ''},
    {id: 2, job_title: 'Analyst', company_name: 'Beta', description: 'Reporting', impact: 'Cut query time with better SQL indexes'},
  ];
  const go = Fit.bulletsFor('Go', [1], experiences);
  assert.equal(go.length, 1);
  assert.equal(go[0].text, 'Built Go services handling 2M requests', 'the bullet mark is not part of the text');
  assert.equal(go[0].where, 'Engineer, Acme');
  assert.equal(go[0].experience_id, 1);
  assert.equal(go[0].field, 'description');
  assert.equal(Fit.bulletsFor('SQL', [2], experiences)[0].field, 'impact');
  assert.deepEqual(Fit.bulletsFor('C', [1], experiences), [], '"C" is not found inside "C++" or "Acme"');
  assert.deepEqual(Fit.bulletsFor('Go', [1], [{id: 1, description: 'Go-to-market planning'}]), [], '"Go-to-market" is not Go');
  assert.deepEqual(Fit.bulletsFor('Kubernetes', [], experiences), []);
  assert.deepEqual(Fit.split('Built Go services', 'go'), ['Built ', 'Go', ' services']);
});

test('skill names are written the way people write them', () => {
  const {Fit} = load('js/fit.js', {localStorage: memoryStorage()}).window;
  assert.equal(Fit.display('sql'), 'SQL');
  assert.equal(Fit.display('kubernetes'), 'Kubernetes');
  assert.equal(Fit.display('machine learning'), 'Machine learning');
  assert.equal(Fit.display('JavaScript'), 'JavaScript');
  assert.equal(Fit.display('javascript'), 'JavaScript');
  assert.equal(Fit.display(''), '');
});

// ---------- listing ----------

const listingSandbox = () => load('js/listing.js', {document: {}}).window;
const withUi = () => {
  const sandbox = {window: {UI: {make: (tag, attrs, ...kids) => ({tag, attrs, kids: kids.flat()}), play() {}}, Places: {summary: l => ({short: String(l || '').split(',')[0]})}}};
  vm.createContext(sandbox);
  vm.runInContext(read('js/listing.js'), sandbox);
  return sandbox.window.Listing;
};

test('the glance leads with place, work mode, pay and freshness, and leaves out a work mode the place already says', () => {
  const Listing = withUi();
  const facts = job => Listing.facts(job).map(f => f.text);
  assert.deepEqual(facts({location: 'Boston, MA', work_mode: 'Hybrid', pay_min: 120000, pay_max: 150000}), ['Boston', 'Hybrid', '$120k–$150k']);
  assert.deepEqual(facts({location: 'Remote', work_mode: 'Remote'}), ['Remote']);
  assert.deepEqual(facts({}), ['Location not listed']);
  assert.equal(Listing.payLine({pay_min: 90000, pay_max: 90000}), '$90k');
  assert.equal(Listing.payLine({}), '');
  assert.equal(Listing.ago('2026-01-10', Date.parse('2026-01-10T12:00:00Z')), 'Updated today');
  assert.equal(Listing.ago('2026-01-01', Date.parse('2026-01-04T12:00:00Z')), 'Updated 3 days ago');
  assert.equal(Listing.ago('not a date'), '');
});

// ---------- wiring ----------

test('index.html loads the new scripts before the views that use them, and the page has the elements they fill', () => {
  const html = read('index.html');
  const at = name => html.indexOf(`src="${name}"`);
  for (const file of ['js/search-state.js', 'js/fit.js', 'js/listing.js', 'js/fit-panel.js']) {
    assert.ok(at(file) > 0, `${file} is loaded`);
    assert.ok(at(file) < at('views/job/job.js'), `${file} loads before the Job page`);
  }
  //The Find view loads on demand (js/app.js VIEWS scripts), after every eager script, so the
  //helpers above are always ready before job-parser.js runs.
  assert.ok(at('views/job-parser/job-parser.js') < 0, 'job-parser.js is not loaded at boot');
  assert.match(read('js/app.js'), /scripts: \["views\/resume-builder\/resume-builder\.js", "views\/job-parser\/job-parser\.js"\]/,
    'Find loads ResumeBuilder first, then job-parser');
  assert.ok(at('js/ui.js') < at('js/listing.js'), 'ui.js (make) loads before listing.js');
  for (const id of ['job-glance', 'job-posting', 'result-fresh', 'result-suggest']) assert.ok(html.includes(`id="${id}"`), `#${id}`);
});

test('every place that opens Tailor from a job offers the way back, and Tailor shows it', () => {
  assert.match(read('views/job-parser/job-parser.js'), /Tailor\.open\(id, \{back:/);
  assert.match(read('views/job/job.js'), /Tailor\.open\(current\.job\.id, \{back:/);
  const tailor = read('views/diff-view/diff-view.js');
  assert.match(tailor, /open\(id, opts = \{\}\)/);
  assert.match(tailor, /tailor-back/);
});

test('saving answers where the click was, and the first save and first draft are the only times Pico speaks', () => {
  const ui = read('js/ui.js');
  assert.match(ui, /answerAt/);
  assert.match(ui, /MILESTONES_KEY/);
  const find = read('views/job-parser/job-parser.js');
  assert.match(find, /milestone\("first-import"/);
  assert.match(read('views/diff-view/diff-view.js'), /milestone\("first-draft"/);
  assert.match(find, /dataset\.mode === "tailor"/, 'Save turns into Tailor on the same button');
});

test("prewarm reads the last search again only when its kept answer is old, and never while a search is under way", async () => {
  const store = new Map();
  global.localStorage = {getItem: k => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: k => store.delete(k)};
  const load = () => { delete require.cache[require.resolve("../renderer/js/search-state.js")]; global.window = {}; require("../renderer/js/search-state.js"); return window.SearchState; };
  const SS = load();
  const query = {keywords: ["data"], source: "", include_community: false, limit: 25};
  const calls = [];
  const search = async q => { calls.push(q); return {postings: [{id: 1}], matched: 1}; };

  assert.equal(await SS.prewarm(search), false); //nothing remembered yet
  SS.remember({...query, source: "community"});
  assert.equal(await SS.prewarm(search), false); //community searches are not prewarmed
  SS.remember(query);
  assert.equal(await SS.prewarm(search, {isBusy: () => true}), false);
  assert.equal(calls.length, 0);

  assert.equal(await SS.prewarm(search), false); //no kept answer: the boards would have to be asked for
  SS.put(query, {postings: [{id: 0}]}, Date.now() - 40 * 60000);
  assert.equal(await SS.prewarm(search), true);
  assert.equal(calls.length, 1);
  assert.equal("include_community" in calls[0], false);
  assert.equal(calls[0].offset, 0);
  assert.ok(SS.get(query));

  assert.equal(await SS.prewarm(search), false); //just answered: still fresh
  assert.equal(await SS.prewarm(search, {now: Date.now() + 31 * 60000}), true); //old enough to read again
  SS.put(query, {postings: [{id: 0}]}, Date.now() - 6 * 3600000);
  assert.equal(await SS.prewarm(search), false); //the boards on disk have expired; reading would cost requests
  delete global.localStorage;
});

test("searches that differ only in capitals or spacing share one kept answer", () => {
  global.localStorage = {getItem: () => null, setItem() {}, removeItem() {}};
  delete require.cache[require.resolve("../renderer/js/search-state.js")];
  global.window = {};
  require("../renderer/js/search-state.js");
  const SS = window.SearchState;
  const a = {keywords: ["Software Engineer"], location: "Boston, MA", company: "", exclude: ["Intern"], sort: "relevance", limit: 25};
  const b = {sort: "relevance", limit: 25, keywords: [" software   engineer "], location: "boston, ma", company: "", exclude: ["intern"]};
  assert.equal(SS.queryKey(a), SS.queryKey(b));
  SS.put(a, {postings: [{id: 1}]});
  assert.ok(SS.get(b), "the lowercase search finds the answer kept for the capitalized one");
  assert.notEqual(SS.queryKey(a), SS.queryKey({...a, keywords: ["Data Engineer"]}));
  SS.clear();
  delete global.localStorage;
});

test("opened listings are remembered, and a company's openings group together in order of first appearance", () => {
  const store = new Map();
  global.localStorage = {getItem: k => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: k => store.delete(k)};
  delete require.cache[require.resolve("../renderer/js/search-state.js")];
  global.window = {};
  require("../renderer/js/search-state.js");
  const SS = window.SearchState;
  assert.equal(SS.seen("acme/1"), false);
  SS.markSeen("acme/1");
  assert.equal(SS.seen("acme/1"), true);
  for (let i = 0; i < 700; i++) SS.markSeen(`x/${i}`);
  assert.equal(SS.seen("acme/1"), false, "the oldest are let go past the cap");
  assert.equal(SS.seen("x/699"), true);

  const groups = SS.groupByCompany([{company_name: "Acme", n: 1}, {company_name: "Globex", n: 2}, {company_name: "Acme", n: 3}, {n: 4}]);
  assert.deepEqual(groups.map(g => [g.company, g.items.map(i => i.n)]), [["Acme", [1, 3]], ["Globex", [2]], ["Unknown company", [4]]]);
  delete global.localStorage;
});

test('hints: old listings, duplicates and follow-up nudges', () => {
  const {Hints} = load('js/hints.js').window;
  const now = Date.parse('2026-12-03T12:00:00Z');
  assert.equal(Hints.stale({updated_at: '2026-11-20T00:00:00Z'}, now), '');
  assert.match(Hints.stale({updated_at: '2026-08-01T00:00:00Z'}, now), /months ago/);
  assert.match(Hints.stale({updated_at: '2025-01-01T00:00:00Z'}, now), /over a year/);
  assert.equal(Hints.stale({}, now), '');
  const out = Hints.dedupe([
    {company_name: 'Acme', position_title: 'Engineer', location: 'Remote'},
    {company_name: ' acme ', position_title: 'engineer', location: 'remote'},
    {company_name: 'Acme', position_title: 'Engineer', location: 'Boston'}]);
  assert.equal(out.length, 2);
  assert.equal(out[0].duplicates, 1);
  const apps = [
    {id: 1, status: 'Applied', date_applied: '2026-11-20'},
    {id: 2, status: 'Applied', date_applied: '2026-11-30'},
    {id: 3, status: 'Applied', date_applied: '2026-11-01', next_step_date: '2026-12-05'},
    {id: 4, status: 'Rejected', date_applied: '2026-11-01'},
    {id: 5, status: 'Applied', date_applied: '2026-10-15', archived_at: 'x'},
    {id: 6, status: 'Applied', date_applied: '2026-11-10'}];
  assert.deepEqual(Hints.followUps(apps, now).map(x => x.app.id), [6, 1]);
  //item 51: a user cadence moves the threshold; the default stays a week
  assert.ok(Hints.followUps(apps, now, 1).length >= Hints.followUps(apps, now).length);
  assert.equal(Hints.followUps(apps, now, 100000).length, 0);
});

test('dismissed search results survive reload and are visible when tracked facts change', () => {
  const memory = new Map();
  const localStorage = {
    getItem: key => memory.get(key),
    setItem: (key, value) => memory.set(key, value),
  };
  const state = () => load('js/search-state.js', {localStorage}).window.SearchState;
  const job = {identity: 'job-42', position_title: 'Security analyst', location: 'Charleston', pay_min: 70000};
  const first = state();
  first.setDismissal(job, 'Salary');
  const reloaded = state();
  assert.equal(reloaded.dismissal(job, reloaded.dismissed()), 'Salary');
  assert.equal(reloaded.dismissal({...job, updated_at: '2026-12-13'}, reloaded.dismissed()), 'Salary');
  assert.equal(reloaded.dismissal({...job, pay_min: 85000}, reloaded.dismissed()), '');
  reloaded.setDismissal(job, '');
  assert.equal(state().dismissal(job, state().dismissed()), '');
});

test('commands: the palette matches by word start', () => {
  const {Commands} = load('js/commands.js').window;
  assert.deepEqual(Commands.match('').map(c => c.id), []);
  assert.equal(Commands.match('tai')[0].id, 'library');
  assert.equal(Commands.match('sett')[0].id, 'settings');
  assert.ok(Commands.match('track')[0].id === 'tracker');
  assert.deepEqual(Commands.match('zzz'), []);
});

test('hints: searches the resume suggests, and stage messages', () => {
  const {Hints} = load('js/hints.js').window;
  const ideas = Hints.searchIdeas({profile: {target_positions: ['Data Analyst'], skills: ['SQL', 'Excel']},
    experiences: [{skills: ['sql', 'Python']}, {skills: ['SQL']}]});
  assert.deepEqual(ideas.map(i => i.query), ['Data Analyst', 'SQL Excel']);
  assert.deepEqual(Hints.searchIdeas({}), []);
  const {Templates} = load('js/templates.js').window;
  assert.match(Templates.forStatus('Applied', {position_title: 'Analyst', company_name: 'Acme'}), /Analyst role at Acme/);
  assert.equal(Templates.forStatus('Saved', {}), '');
});

test('sound cues are off unless turned on, and silent under no motion', () => {
  let started = 0;
  const node = () => ({connect: n => n, frequency: {}, gain: {setValueAtTime() {}, exponentialRampToValueAtTime() {}}, start() { started++; }, stop() {}});
  const AudioContext = function () { this.currentTime = 0; this.state = 'running'; this.destination = {};
    this.createOscillator = node; this.createGain = node; };
  let on = false, reduced = false;
  const ctxt = {window: {AudioContext, Prefs: {get: () => on}}, document: {documentElement: {classList: {contains: () => reduced}}}};
  vm.createContext(ctxt);
  vm.runInContext(read('js/sound.js'), ctxt);
  const S = ctxt.window.Sound;
  assert.equal(S.cue('done'), false);          //off by default
  on = true;
  assert.equal(S.cue('done'), true);
  assert.equal(started, 2);
  assert.equal(S.cue('nope'), false);
  reduced = true;
  assert.equal(S.cue('offer'), false);         //Motion: None silences it too
});

test('hints: what changed since a listing was saved, and how fit moved', () => {
  const {Hints} = load('js/hints.js').window;
  const saved = {position_title: 'Data Engineer', location: 'Boston, MA', work_mode: 'Hybrid', pay_min: 120000, pay_max: 150000};
  assert.deepEqual(Hints.changes(saved, {...saved, position_title: ' data  engineer '}), []);
  assert.deepEqual(Hints.changes(saved, {position_title: 'Data Engineer'}), []); //an unknown field is not a change
  const diff = Hints.changes(saved, {...saved, pay_min: 135000, pay_max: 160000, work_mode: 'Remote'});
  assert.equal(diff.length, 2);
  assert.match(diff.join(' '), /Pay is now \$135k–\$160k, was \$120k–\$150k/);
  assert.deepEqual(Hints.changes(null, saved), []);

  const storage = memoryStorage();
  assert.equal(Hints.fitTrend(Hints.recordFit(storage, 7, 58, Date.parse('2026-11-03T12:00:00Z')), 'en-US'), '');
  Hints.recordFit(storage, 7, 58, 1);            //same value: not kept twice
  const h = Hints.recordFit(storage, 7, 74, Date.parse('2026-12-01T12:00:00Z'));
  assert.equal(h.length, 2);
  assert.match(Hints.fitTrend(h, 'en-US'), /^up from 58% \(Nov 3\)$/);
  assert.match(Hints.fitTrend([{t: 1, p: 80}, {t: 2, p: 70}], 'en-US'), /^down from 80%/);
  for (let i = 0; i < 20; i++) Hints.recordFit(storage, 9, i);
  assert.equal(JSON.parse(storage.getItem('fistbump.fit-history'))[9].length, 12);
});

test('hints: agenda effort comes from the item type, and sorts shortest first with a stable order', () => {
  const {Hints} = load('js/hints.js').window;
  assert.equal(Hints.effort('follow').minutes, 5);
  assert.equal(Hints.effort('due').band, 'quick');
  assert.equal(Hints.effort('review').band, 'short');
  assert.equal(Hints.effort('tailor').minutes, 45);
  assert.equal(Hints.effort('tailor').band, 'deep');
  assert.equal(Hints.effort('something-new').minutes, 15); // an unknown kind still gets a hint
  assert.equal(Hints.effortLabel(5), '5 min');
  assert.equal(Hints.effortLabel(60), '1 h');
  assert.equal(Hints.effortLabel(65), '1 h 5 min');
  const items = [{kind: 'tailor', n: 1}, {kind: 'due', n: 2}, {kind: 'follow', n: 3}, {kind: 'due', n: 4}, {kind: 'review', n: 5}];
  assert.deepEqual(Hints.byEffort(items).map(i => i.n), [3, 2, 4, 5, 1]); // equal efforts keep priority order
  assert.deepEqual(items.map(i => i.n), [1, 2, 3, 4, 5]); // the input is not changed
  assert.equal(Hints.totalEffort(items), 45 + 10 + 5 + 10 + 15);
});
