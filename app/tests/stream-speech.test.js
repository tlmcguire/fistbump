// Unit tests for the streaming read-out (item 80): sentence-sized chunks, throttled, never token by token.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function load() {
  const sandbox = {window: {}};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, '..', 'renderer', 'js', 'stream-speech.js'), 'utf8'), sandbox);
  return sandbox.window.StreamSpeech;
}

// A fake clock: timers run when the test says so.
function rig(wait = 2500) {
  const said = [];
  const timers = [];
  const api = load().create({say: t => said.push(t), wait, setTimer: fn => timers.push(fn) - 1, clearTimer: id => { if (id != null) timers[id] = null; }});
  const tick = () => { const fn = timers.find(Boolean); if (fn) { timers[timers.indexOf(fn)] = null; fn(); } };
  return {api, said, tick};
}

test('only finished sentences are found; decimals and unfinished tails wait', () => {
  const {finished} = load();
  assert.equal(finished('Analyst who'), '');
  assert.equal(finished('Analyst who writes SQL. Then more'), 'Analyst who writes SQL.');
  assert.equal(finished('Raised cost by 3.5 percent'), '');
  assert.equal(finished('First line\nsecond'), 'First line\n');
  assert.equal(finished('Really? Yes! And'), 'Really? Yes!');
});

test('a growing draft is spoken a sentence at a time, not per update', () => {
  const {api, said, tick} = rig();
  api.push('summary', 'Summary', 'Analyst');
  api.push('summary', 'Summary', 'Analyst who writes');
  assert.deepEqual(said, []);                       // nothing finished yet
  api.push('summary', 'Summary', 'Analyst who writes SQL. Ships');
  assert.deepEqual(said, ['Summary: Analyst who writes SQL.']); // the first sentence goes out at once, named
  api.push('summary', 'Summary', 'Analyst who writes SQL. Ships reports. Mentors');
  api.push('summary', 'Summary', 'Analyst who writes SQL. Ships reports. Mentors two. Owns');
  assert.equal(said.length, 1);                      // cooling down: nothing more yet
  tick();
  assert.deepEqual(said.slice(1), ['Ships reports. Mentors two.']); // one message for what finished meanwhile, label not repeated
});

test('flush says the unfinished tail once, and a new part is named', () => {
  const {api, said} = rig();
  api.push('summary', 'Summary', 'One. Two');
  api.push('skills', 'Skills', 'SQL, Python');
  api.flush();
  assert.deepEqual(said, ['Summary: One.', 'Two Skills: SQL, Python']);
  api.flush();
  assert.equal(said.length, 2);                      // nothing said twice
});

test('rewritten text starts the part over instead of going silent', () => {
  const {api, said} = rig();
  api.push('s', 'Summary', 'Old words. More');
  api.push('s', 'Summary', 'New words. More');
  api.flush();
  assert.equal(said[0], 'Summary: Old words.');
  assert.ok(said.some(t => t.includes('New words.')));
});
