const { test, expect } = require('./fixtures');

// The settings pane changes category the way an Apple pane does: the new groups settle in as one
// arrival rather than swapping instantly. Reduced motion keeps the switch instant, like everything.
const openSettings = async window => {
  await window.evaluate(() => { location.hash = '#/jobs/settings/appearance'; });
  await window.locator('#set-appearance').waitFor();
};

test('a category switch settles the new groups in, and reduced motion keeps it instant', async ({ window }) => {
  await openSettings(window);
  //the pane marks each switch so the groups can settle in as one arrival
  await window.locator('.st3-jump a[href="#/jobs/settings/layout"]').click();
  await expect(window.locator('#set-layout')).toBeVisible();
  const entered = await window.evaluate(() => {
    const pane = document.getElementById('settings-pane');
    const group = document.getElementById('set-layout').closest('.settings-group');
    return { cls: pane.className, anim: getComputedStyle(group).animationName };
  });
  expect(entered.cls).toContain('cat-enter');
  expect(entered.anim).not.toBe('none');
  //the class is a moment's thing: the pane rests afterwards
  await window.waitForTimeout(900);
  expect(await window.evaluate(() => document.getElementById('settings-pane').className)).not.toContain('cat-enter');
  //under Reduce motion the switch is instant: the class may mark the switch, but nothing moves
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'on'));
  await window.waitForFunction(() => document.documentElement.classList.contains('reduce-motion'));
  await window.locator('.st3-jump a[href="#/jobs/settings/desktop"]').click();
  await expect(window.locator('#set-keys')).toBeVisible();
  const quiet = await window.evaluate(() => {
    const group = document.getElementById('set-keys').closest('.settings-group');
    return getComputedStyle(group).animationName;
  });
  expect(quiet).toBe('none');
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'off'));
});