// Round 5: the follow-up cadence rows share one grid, so the three day inputs line up in a
// single vertical column whatever the text lengths (or translations), the boxes stay compact,
// and the labels stay clickable through display: contents.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const read = rel => fs.readFileSync(path.join(__dirname, '..', 'renderer', rel), 'utf8');

test('the cadence rows live in one shared grid with display:contents labels', () => {
  const js = read('views/automations/automations.js');
  assert.ok(js.includes('class: "auto-cadence"'), 'the three rows should be wrapped in a shared grid');
  const rows = js.match(/auto-toggle auto-cadence-row/g) || [];
  assert.equal(rows.length, 3, 'all three cadence rows should carry the row class');
  const css = read('styles/v3.css');
  assert.ok(css.includes('.auto-cadence { display: grid;'), 'the wrapper should be a grid');
  assert.ok(css.includes('.auto-cadence .auto-cadence-row { display: contents; }'), 'the labels should dissolve into the grid so the columns line up');
  assert.ok(css.includes('grid-template-columns: auto 52px'), 'the input column should be fixed so the boxes align vertically');
  assert.ok(/\.auto-cadence \.auto-number \{ width: 52px; height: 26px;/.test(css), 'the boxes should be smaller than the old 64x32');
});