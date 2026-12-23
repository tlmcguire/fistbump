const { test, expect } = require('./fixtures');

// Item 57: inside quiet hours non-urgent notifications wait and go out as one digest; urgent kinds bypass.
test('quiet hours hold notifications, send one digest after, and let urgent kinds through', async ({ window }) => {
  const notes = () => window.evaluate(() => window.__notifications || []);
  const fire = (id, at) => window.evaluate(([id, at]) => {
    window.dispatchEvent(new CustomEvent('fistbump:events', {
      detail: { name: 'saved-search-run', data: { id, name: `Search ${id}`, new_count: 2, at } },
    }));
  }, [id, at]);

  // a window that contains the current time
  await window.evaluate(() => {
    const t = d => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
    const now = new Date();
    const start = new Date(now.getTime() - 60 * 60000);
    const end = new Date(now.getTime() + 60 * 60000);
    window.Prefs.set('notifyNewMatches', true);
    window.Prefs.set('quietStart', t(start));
    window.Prefs.set('quietEnd', t(end));
    window.Prefs.set('quietUrgent', 'interview');
    window.Prefs.set('quietHours', true);
  });

  await fire(1, '2026-01-01T00:00:00Z');
  await fire(2, '2026-01-01T01:00:00Z');
  await window.waitForTimeout(400);
  expect((await notes()).length).toBe(0); // nothing fired inside quiet hours

  // quiet hours end: one digest for both, not two pings
  await window.evaluate(() => window.Prefs.set('quietHours', false));
  await window.waitForFunction(() => (window.__notifications || []).length === 1);
  const digest = (await notes())[0];
  expect(digest.title).toBe('2 updates while you were away');
  await window.waitForTimeout(300);
  expect((await notes()).length).toBe(1);

  // back in quiet hours, a kind marked always-urgent goes through at once
  await window.evaluate(() => { window.Prefs.set('quietUrgent', 'interview,matches'); window.Prefs.set('quietHours', true); });
  await fire(3, '2026-01-02T00:00:00Z');
  await window.waitForFunction(() => (window.__notifications || []).length === 2);
  expect((await notes())[1].title).toContain('2 new roles');
});

test('Settings lists the quiet hours controls and the urgent kinds', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('desktop'));
  await expect(window.locator('#pref-quiet-hours')).toBeVisible();
  await expect(window.locator('#quiet-urgent input[data-kind="interview"]')).toBeChecked();
  await window.locator('#quiet-urgent input[data-kind="matches"]').check();
  expect(await window.evaluate(() => window.Prefs.get('quietUrgent'))).toBe('interview,matches');
});
