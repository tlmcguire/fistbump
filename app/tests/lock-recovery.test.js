// Round 5: password recovery via a setup secret. The backend hands the recovery code out once —
// when the lock is turned on, the password changes, or a recovery succeeds — and the lock screen
// offers "Forgot password?" with a panel that copies the code or saves it as a .txt file.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const read = rel => fs.readFileSync(path.join(__dirname, '..', 'renderer', rel), 'utf8');

test('the lock wiring carries the recovery code end to end', () => {
  const bridge = read('js/tauri-bridge.js');
  assert.ok(bridge.includes("recover: (secret, password) => call('lock:recover', secret, password)"), 'the bridge should expose lock:recover');
  assert.ok(read('js/api.js').includes('"recover"'), 'the lock wrap should include recover');
  const lock = read('js/app-lock.js');
  assert.ok(lock.includes('Forgot password?'), 'the lock screen should offer the recovery path');
  assert.ok(lock.includes('api().lock.recover('), 'the recovery form should call the endpoint');
  assert.ok(lock.includes('fistbump-recovery-code.txt'), 'the code should be saveable as a .txt file');
  assert.ok(lock.includes('lock-recovery-code'), 'the code should be shown in a selectable block');
  assert.ok(lock.includes('I saved it'), 'the panel should have a way to dismiss it');
});