// Cold-start budget (round 5): every launch pays for parsing and compiling the whole renderer
// before the first paint. Nothing measured it, so a slow creep was invisible. These tests compile
// every renderer script the way a launch does — parse and compile, no execution — and hold the
// total to a budget, plus a size guard so the module diet cannot quietly reverse.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const renderer = path.join(__dirname, '..', 'renderer');

function scripts(dir) {
  return fs.readdirSync(path.join(renderer, dir), {withFileTypes: true}).flatMap(entry => {
    const rel = path.join(dir, entry.name);
    if (entry.isDirectory()) return scripts(rel);
    return entry.name.endsWith('.js') ? [rel] : [];
  });
}

test('the whole renderer compiles inside the cold-start budget', () => {
  const files = scripts('.');
  assert.ok(files.length > 20, `expected the renderer scripts, found ${files.length}`);
  let bytes = 0;
  const start = process.hrtime.bigint();
  for (const file of files) {
    const code = fs.readFileSync(path.join(renderer, file), 'utf8');
    bytes += Buffer.byteLength(code);
    new vm.Script(code, {filename: file}); // compile only, as a launch pays for
  }
  const elapsedMs = Number(process.hrtime.bigint() - start) / 1e6;
  // Budget: 2000 ms on any CI machine. A healthy tree compiles this in a few hundred ms; the
  // budget exists to catch a 5-10x regression, not to micro-manage.
  assert.ok(elapsedMs < 2000, `renderer compile took ${Math.round(elapsedMs)} ms, over the 2000 ms cold-start budget`);
  // Size guard: the renderer stays under 2.5 MB of script (it totals about 2.2 MB today). The
  // guard catches growth, not the current state; the module diet (round 5) works this number down.
  assert.ok(bytes < 2500 * 1024, `renderer scripts total ${Math.round(bytes / 1024)} KB, over the 2.5 MB guard`);
});