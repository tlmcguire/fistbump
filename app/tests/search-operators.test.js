const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js/search-operators.js'), 'utf8'), {window});
const parse = text => JSON.parse(JSON.stringify(window.SearchOperators.parse(text, ['greenhouse', 'lever'])));

test('operators: plain text and unreadable text stay as typed', () => {
  for (const text of ['data analyst, remote', 'research and development', '(go OR rust)', 'go OR', 'NOT java', 'skill:', 'OR go']) {
    assert.equal(parse(text), null, text);
  }
});

test('operators: boolean words become the title query', () => {
  assert.equal(parse('security AND engineer NOT senior').title_expression, 'security engineer -senior');
  const either = parse('"site reliability" OR devops');
  assert.equal(either.title_expression, '"site reliability" OR devops');
  assert.deepEqual(either.keywords, ['site reliability', 'devops']);
});

test('operators: skill: and site: fill their filters', () => {
  const p = parse('analyst skill:sql skill:"machine learning" site:lever');
  assert.deepEqual(p.skills, ['sql', 'machine learning']);
  assert.equal(p.source, 'lever');
  assert.equal(p.title_expression, '');
  assert.equal(parse('analyst site:Acme').company, 'Acme');
});
