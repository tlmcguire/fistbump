// Round 5: the skill chips on the intelligence overview are clickable — resolve a red gap
// ("I have this" adds the skill to the resume, "I am working on this" tracks it as Learning)
// and undo any of it ("Undo" untracks, "Remove from resume" takes it off the profile).
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const read = rel => fs.readFileSync(path.join(__dirname, '..', 'renderer', rel), 'utf8');

test('every skill chip opens a menu: claims on gaps, undo on claimed or tracked rows', () => {
  const src = read('views/intelligence/intelligence.js');
  assert.ok(src.includes('row.menu ? tagMenu(row)'), 'bars() should render an interactive chip when a row carries a menu');
  assert.ok(src.includes('"I have this"') && src.includes('"I am working on this"'), 'gap rows should offer both claims');
  assert.ok(src.includes('status: "learning"'), '"working on this" should track the skill as learning');
  assert.ok(src.includes('{label: "Undo"') && src.includes('untrackSkill'), 'tracked rows should offer an undo');
  assert.ok(src.includes('{label: "Remove from resume"') && src.includes('unclaimSkill'), 'have rows should offer removing the claim');
});

test('"I have this" adds the skill to the resume profile without duplicating it', () => {
  const src = read('views/intelligence/intelligence.js');
  assert.ok(/const claimSkill[\s\S]{0,200}resume\.get\(\)/.test(src), 'claimSkill should read the current profile first');
  assert.ok(/claimSkill[\s\S]{0,500}putProfile/.test(src), 'claimSkill should write the profile back');
  assert.ok(src.includes('.toLowerCase() === name.toLowerCase()'), 'an existing skill (any casing) should not be added twice');
});

test('undo removes the skill from the profile, or untracks it by its stored id', () => {
  const src = read('views/intelligence/intelligence.js');
  assert.ok(/const unclaimSkill[\s\S]{0,300}\.filter\(s =>/.test(src), 'unclaimSkill should filter the skill out of the profile');
  assert.ok(/const untrackSkill[\s\S]{0,300}data\?\.tracked/.test(src), 'untrackSkill should find the tracked skill in the loaded overview');
  assert.ok(/untrackSkill[\s\S]{0,300}deleteSkill\(tracked\.id\)/.test(src), 'untrackSkill should delete it by id');
});

test('the tag menu hides without display:flex and the chip button keeps its pill look', () => {
  const css = read('styles/intelligence.css');
  assert.ok(css.includes('.int3-tag-menu[hidden] { display: none; }'), 'the hidden attribute must win over the menu display:flex');
  assert.ok(css.includes('button.int3-tag { height: auto; border: 0;'), 'base.css gives every button a height and border; the chip must shed them');
  assert.ok(css.includes('.int3-tag-cell { position: relative;'), 'the menu anchors to the chip cell');
});