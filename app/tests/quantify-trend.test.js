const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
for (const file of ['quantify.js', 'skill-trend.js']) {
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js', file), 'utf8'), {window});
}

test('quantify: only bullets without a number get ideas', () => {
  assert.equal(window.Quantify.ideas('Reduced build times by 40%').length, 0);
  assert.equal(window.Quantify.ideas('Mentored two interns').length, 0);
  const [idea] = window.Quantify.ideas('Reduced build times.');
  assert.match(idea, /\[percent\]/);
  const draft = window.Quantify.withIdea('Reduced build times.', idea);
  assert.ok(draft.startsWith('Reduced build times, by'));
  assert.equal(window.Quantify.unfilled(draft), true);
  assert.equal(window.Quantify.unfilled('Reduced build times [CI] by 40%'), false);
});

test('skill trend: most missed skills, month by month', () => {
  const {months, skills} = window.SkillTrend.rows([{month: '2026-10', skills: {Go: 1}}, {month: '2026-11', skills: {Go: 2, SQL: 1}}]);
  assert.deepEqual(Array.from(months), ['2026-10', '2026-11']);
  assert.deepEqual(Array.from(skills, s => [s.name, Array.from(s.counts).join()]), [['Go', '1,2'], ['SQL', '0,1']]);
});
