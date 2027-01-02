// Round 5: locale-aware money. The reader's locale formats the digits and the currency symbol
// comes from the money; a webview without the data falls back to en-US and "$". The converted
// surfaces (listing.js market chip, sankey.js) use the shared formatter.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function load(locale) {
  const window = {I18n: {locale: () => locale}};
  const sandbox = {window, Intl};
  vm.createContext(sandbox);
  vm.runInContext(fs.readFileSync(path.join(__dirname, '..', 'renderer', 'js', 'locale-format.js'), 'utf8'), sandbox);
  return window.LocaleFormat;
}

test('money formats digits in the reader locale and keeps the currency visible', () => {
  assert.equal(load('en').money(120000), '$120,000');
  // German groups with a dot and puts the symbol after; the space is a no-break space.
  assert.match(load('de').money(120000), /^120\.000\s*\$$/);
  assert.equal(load('en').money(120000, 'EUR'), '€120,000');
  assert.equal(load('en').money(-5000), '-$5,000');
  assert.equal(load('en').money(0), '$0');
  assert.equal(load('en').money('not a number'), '$0');
});

test('a webview without the currency data falls back to en-US dollars', () => {
  // An invalid currency code makes Intl throw; the fallback keeps the amount readable.
  assert.equal(load('en').money(5, 'NOT-A-CURRENCY'), '$5');
});

test('the converted surfaces use the shared formatter', () => {
  const listing = fs.readFileSync(path.join(__dirname, '..', 'renderer', 'js', 'listing.js'), 'utf8');
  const sankey = fs.readFileSync(path.join(__dirname, '..', 'renderer', 'js', 'sankey.js'), 'utf8');
  assert.ok(listing.includes('LocaleFormat.money'), 'listing.js should format money through LocaleFormat');
  assert.ok(sankey.includes('LocaleFormat.money'), 'sankey.js should format money through LocaleFormat');
  assert.ok(!listing.includes('toLocaleString("en-US")'), 'listing.js should not hardcode en-US money');
});
