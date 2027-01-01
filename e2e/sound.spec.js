const { test, expect } = require('./fixtures');

test('sound cues stay off until switched on, small-action ticks need their own switch', async ({ window }) => {
  const r = await window.evaluate(() => {
    const out = {};
    window.Prefs.set('soundCues', false); window.Prefs.set('soundCuesFine', false);
    out.off = [window.Sound.allowed('done'), window.Sound.allowed('tick')];
    window.Prefs.set('soundCues', true);
    out.milestonesOnly = [window.Sound.allowed('done'), window.Sound.allowed('ready'), window.Sound.allowed('tick'), window.Sound.allowed('saved')];
    window.Prefs.set('soundCuesFine', true);
    out.both = [window.Sound.allowed('tick'), window.Sound.allowed('rejected')];
    document.documentElement.classList.add('reduce-motion');
    out.reduced = window.Sound.allowed('done');
    document.documentElement.classList.remove('reduce-motion');
    // plugin cues are validated
    let bad = 0;
    for (const args of [['Bad Name', [[440, 0, .1]]], ['ok', []], ['ok', [[20, 0, .1]]], ['ok', [[440, 0, 5]]]]) {
      try { window.Sound.register(...args); } catch (e) { if (e.name === 'TypeError') bad++; }
    }
    out.bad = bad;
    window.Sound.register('plugin-ding', [[660, 0, .1]], { fine: true });
    out.plugin = [window.Sound.allowed('plugin-ding'), 'plugin-ding' in window.Sound.CUES];
    window.Prefs.set('soundCues', false); window.Prefs.set('soundCuesFine', false);
    return out;
  });
  expect(r.off).toEqual([false, false]);
  expect(r.milestonesOnly).toEqual([true, true, false, false]);
  expect(r.both).toEqual([true, true]);
  expect(r.reduced).toBe(false);
  expect(r.bad).toBe(4);
  expect(r.plugin).toEqual([true, true]);
});

test('the Settings switch for small actions is wired to its preference', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('appearance'));
  const sw = window.locator('#pref-sound-cues-fine');
  await expect(sw).not.toBeChecked();
  //the pane settles before a forced click on the visually-hidden switch can land
  await window.waitForTimeout(500);
  await sw.check({ force: true });
  expect(await window.evaluate(() => window.Prefs.get('soundCuesFine'))).toBe(true);
});
