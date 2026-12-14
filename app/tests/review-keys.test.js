// Unit tests for the tailor review keyboard loop (item 28): keys typed into an
// edit field stay text, the movement order follows the cards, and there is no
// bulk-accept action anywhere in the map.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const renderer = path.join(__dirname, '..', 'renderer');
const read = rel => fs.readFileSync(path.join(renderer, rel), 'utf8');

function loadReviewKeys() {
  const sandbox = {window: {}};
  vm.runInNewContext(read('js/review-keys.js'), sandbox);
  return sandbox.window.ReviewKeys;
}

const ev = (key, extra = {}) => ({key, target: {tagName: 'BODY'}, ...extra});
const on = {active: true, dialogOpen: false};

test('the review decides moves, decisions, edit and help', () => {
  const ReviewKeys = loadReviewKeys();
  assert.deepEqual(ReviewKeys.decide(ev('j'), on), {type: 'move', delta: 1});
  assert.deepEqual(ReviewKeys.decide(ev('ArrowDown'), on), {type: 'move', delta: 1});
  assert.deepEqual(ReviewKeys.decide(ev('k'), on), {type: 'move', delta: -1});
  assert.deepEqual(ReviewKeys.decide(ev('ArrowUp'), on), {type: 'move', delta: -1});
  assert.deepEqual(ReviewKeys.decide(ev('a'), on), {type: 'accept'});
  assert.deepEqual(ReviewKeys.decide(ev('r'), on), {type: 'reject'});
  assert.deepEqual(ReviewKeys.decide(ev('e'), on), {type: 'edit'});
  assert.deepEqual(ReviewKeys.decide(ev('Enter'), on), {type: 'edit'});
  assert.deepEqual(ReviewKeys.decide(ev('?'), on), {type: 'help'});
});

test('keys typed into an edit field never fire actions', () => {
  const ReviewKeys = loadReviewKeys();
  for (const tag of ['INPUT', 'TEXTAREA', 'SELECT']) {
    assert.equal(ReviewKeys.decide({key: 'a', target: {tagName: tag}}, on), null, `${tag} typed a`);
    assert.equal(ReviewKeys.decide({key: 'j', target: {tagName: tag}}, on), null, `${tag} typed j`);
    assert.equal(ReviewKeys.decide({key: '?', target: {tagName: tag}}, on), null, `${tag} typed ?`);
  }
  // The guard matches the app's editable tags exactly.
  assert.ok(ReviewKeys.EDITABLE.test('TEXTAREA'));
  assert.ok(!ReviewKeys.EDITABLE.test('BUTTON'));
  assert.ok(!ReviewKeys.EDITABLE.test('DIV'));
});

test('the review stays quiet when it is not the active context', () => {
  const ReviewKeys = loadReviewKeys();
  assert.equal(ReviewKeys.decide(ev('a'), {active: false, dialogOpen: false}), null);
  assert.equal(ReviewKeys.decide(ev('a'), {active: true, dialogOpen: true}), null);
  assert.equal(ReviewKeys.decide(ev('a'), null), null);
  assert.equal(ReviewKeys.decide(ev('a', {metaKey: true}), on), null);
  assert.equal(ReviewKeys.decide(ev('a', {ctrlKey: true}), on), null);
  assert.equal(ReviewKeys.decide(ev('a', {altKey: true}), on), null);
  assert.equal(ReviewKeys.decide(ev('x'), on), null);
  assert.equal(ReviewKeys.decide(ev('Escape'), on), null);
});

test('the key map has no bulk action and the help rows cover the loop', () => {
  const ReviewKeys = loadReviewKeys();
  // Every key the map knows answers with one of these, and nothing accepts
  // more than one suggestion at a time — the loop decides one at a time.
  const allowed = new Set(['move', 'accept', 'reject', 'edit', 'help']);
  for (const key of ['a', 'j', 'k', 'r', 'e', 'Enter', '?', ' ', 'Tab', 'Escape', '1', 's', 't', 'A', 'J']) {
    const action = ReviewKeys.decide(ev(key), on);
    assert.ok(!action || allowed.has(action.type), `unexpected action for ${key}: ${JSON.stringify(action)}`);
  }
  assert.ok(ReviewKeys.SHORTCUTS.length >= 5);
  for (const row of ReviewKeys.SHORTCUTS) {
    assert.equal(row.length, 2);
    assert.ok(row[0] && row[1]);
  }
});