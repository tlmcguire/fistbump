const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js/role-family.js'), 'utf8'), {window});

test('role family: titles map to one family and the rest to Other', () => {
  const cases = {'Senior Software Engineer': 'Engineer', 'UI Engineer': 'Engineer', 'Engineering Manager': 'Manager',
    'UX Designer': 'Designer', 'Data Analyst': 'Analyst', 'Head of Data': 'Manager', 'Retail Associate': 'Other', '': 'Other'};
  for (const [title, family] of Object.entries(cases)) assert.equal(window.RoleFamily.of(title), family, title);
});

test('role family: grouping keeps every application once', () => {
  const list = ['Retail Associate', 'Data Analyst', 'DevOps Engineer', 'QA Engineer'].map(position_title => ({position_title}));
  const groups = window.RoleFamily.group(list);
  assert.deepEqual(Array.from(groups, ([f]) => f), ['Engineer', 'Analyst', 'Other']);
  assert.equal(groups.reduce((n, [, items]) => n + items.length, 0), list.length);
});
