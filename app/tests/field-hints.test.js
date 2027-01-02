// Round 5: every text-ish input box in the resume builder's field lists carries gray hint
// text, so an empty box always shows an example. Selects, checkboxes and month pickers are
// exempt (they always show a value or have a built-in format hint).
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const src = fs.readFileSync(path.join(__dirname, '..', 'renderer', 'views', 'resume-builder', 'resume-builder.js'), 'utf8');

// Pull a `const NAME = [ ... ];` literal out by bracket matching, then evaluate it (pure data).
function fieldList(name) {
  const start = src.indexOf(`const ${name} = [`);
  assert.ok(start >= 0, `${name} should exist in resume-builder.js`);
  const open = src.indexOf('[', start);
  let i = open, depth = 0;
  for (; i < src.length; i++) {
    if (src[i] === '[') depth++;
    else if (src[i] === ']') { depth--; if (!depth) break; }
  }
  return vm.runInNewContext(`(${src.slice(open, i + 1)})`);
}

const HINTED = new Set(['text', 'email', 'tel', 'url', 'list', 'textarea', 'number']);

test('every text-ish resume-builder field has a placeholder hint', () => {
  for (const name of ['PROFILE_FIELDS', 'EXPERIENCE_FIELDS', 'EDUCATION_FIELDS']) {
    for (const f of fieldList(name)) {
      const type = f.type || 'text';
      if (!HINTED.has(type)) continue;
      assert.ok(f.placeholder && f.placeholder.trim(), `${name}: ${f.name} (${type}) needs gray hint text`);
    }
  }
});

test('the email hint looks like an address', () => {
  const email = fieldList('PROFILE_FIELDS').find(f => f.name === 'email');
  assert.ok(email.placeholder.includes('@'), 'the email placeholder should be an example address');
});
test('the phone hint contains a complete ten-digit example', () => {
  const phone = fieldList('PROFILE_FIELDS').find(f => f.name === 'phone');
  const digits = phone.placeholder.replace(/\D/g, '');
  assert.equal(digits.length, 10, 'the phone placeholder should contain a complete ten-digit example');
});