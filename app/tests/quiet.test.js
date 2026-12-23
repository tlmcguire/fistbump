const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js/quiet.js'), 'utf8'), {window});
const {Quiet} = window;
const at = (h, m = 0) => new Date(2026, 0, 5, h, m);

test('quiet hours: a window that crosses midnight, one that does not, and empty ones', () => {
  assert.equal(Quiet.inQuietHours(at(23), '22:00', '07:00'), true);
  assert.equal(Quiet.inQuietHours(at(3), '22:00', '07:00'), true);
  assert.equal(Quiet.inQuietHours(at(7), '22:00', '07:00'), false); // the end is outside
  assert.equal(Quiet.inQuietHours(at(22), '22:00', '07:00'), true); // the start is inside
  assert.equal(Quiet.inQuietHours(at(12), '22:00', '07:00'), false);
  assert.equal(Quiet.inQuietHours(at(13), '12:30', '14:00'), true);
  assert.equal(Quiet.inQuietHours(at(15), '12:30', '14:00'), false);
  assert.equal(Quiet.inQuietHours(at(3), '08:00', '08:00'), false);
  assert.equal(Quiet.inQuietHours(at(3), 'soon', '07:00'), false);
});

test('route: non-urgent events queue inside quiet hours, urgent kinds and off bypass', () => {
  const base = {now: at(23), enabled: true, start: '22:00', end: '07:00', urgent: 'interview'};
  assert.equal(Quiet.route({...base, kind: 'matches'}), 'queue');
  assert.equal(Quiet.route({...base, kind: 'due'}), 'queue');
  assert.equal(Quiet.route({...base, kind: 'interview'}), 'send');
  assert.equal(Quiet.route({...base, kind: 'due', urgent: 'interview,due'}), 'send'); // the user marked it urgent
  assert.equal(Quiet.route({...base, kind: 'matches', now: at(12)}), 'send');
  assert.equal(Quiet.route({...base, kind: 'matches', enabled: false}), 'send');
});

test('digest: many events make one notification', () => {
  assert.equal(Quiet.digest([]), null);
  const one = Quiet.digest([{title: '3 new roles', body: 'Boston'}]);
  assert.equal(one.title, '1 update while you were away');
  const many = Quiet.digest([1, 2, 3, 4, 5].map(i => ({title: `Event ${i}`, body: ''})));
  assert.equal(many.title, '5 updates while you were away');
  assert.match(many.body, /Event 1; Event 2; Event 3 and 2 more/);
});
