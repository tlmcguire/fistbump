// Achievements gallery: the catalog lives in Go (backend/internal/achievements), and its English text is the
// translation key in the page. Every title and description must be translated, and the page must carry the section.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const root = path.join(__dirname, '..', '..');
const go = fs.readFileSync(path.join(root, 'backend', 'internal', 'achievements', 'achievements.go'), 'utf8');
const catalog = [...go.matchAll(/\{"([a-z_0-9]+)", "([^"]+)", "([^"]+)", "([^"]+)",/g)].map((m) => ({ id: m[1], title: m[2], description: m[3], art: m[4] }));
const keys = (lang) => {
  const src = fs.readFileSync(path.join(root, 'app', 'renderer', 'js', 'locales', `${lang}.js`), 'utf8');
  return new Set([...src.matchAll(/^ {2}"((?:[^"\\]|\\.)*)":/gm)].map((m) => m[1]));
};

test('the Go catalog is readable and every badge has art on disk', () => {
  assert.ok(catalog.length >= 10, `found ${catalog.length} catalog rows`);
  for (const a of catalog) {
    assert.ok(fs.existsSync(path.join(root, 'app', 'renderer', 'views', 'graphics', 'mascots', a.art)), `${a.id}: ${a.art}`);
  }
});

test('every title and description is translated into es, fr and de', () => {
  for (const lang of ['es', 'fr', 'de']) {
    const have = keys(lang);
    for (const a of catalog) {
      assert.ok(have.has(a.title), `${lang}: missing title "${a.title}"`);
      assert.ok(have.has(a.description), `${lang}: missing description "${a.description}"`);
    }
    for (const s of ['Achievements', 'See achievements', 'Not yet earned', 'Earned {0}', '{0} of {1} earned', '{0} of {1} applications', '{0} of {1} applications in one week']) {
      assert.ok(have.has(s), `${lang}: missing "${s}"`);
    }
  }
});

test('Settings carries the Achievements section, its link and the script', () => {
  const html = fs.readFileSync(path.join(root, 'app', 'renderer', 'index.html'), 'utf8');
  assert.match(html, /id="set-achievements"/);
  assert.match(html, /id="achievements-card"/);
  assert.match(html, /href="#\/jobs\/settings\/achievements"/);
  assert.match(html, /js\/achievements\.js/);
});
