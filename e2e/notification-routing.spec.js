const { test, expect } = require('./fixtures');

// Item 81: per-kind delivery. The Settings table writes one JSON setting; digest-mode kinds are held
// and sent as one notification at the digest window; off drops silently; reset restores today's behaviour.
const fire = (window, name, data) => window.evaluate(([name, data]) => {
  window.dispatchEvent(new CustomEvent('fistbump:events', { detail: { name, data } }));
}, [name, data]);
const notes = window => window.evaluate(() => window.__notifications || []);
const stored = window => window.evaluate(async () => (await window.FistBumpAPI.settings.get())['notifications.routing']);

test('the routing table saves rules, holds a digest, and resets to defaults', async ({ window }) => {
  await window.evaluate(() => { window.Prefs.set('notifyNewMatches', true); window.App.openSettings('desktop'); });
  const row = window.locator('#notify-mode-new-matches');
  await expect(row).toHaveValue('immediate');
  expect(await stored(window)).toBe('');

  // Digest: the run is held, not sent.
  await row.selectOption('digest');
  await expect.poll(() => stored(window)).toContain('"new-matches":{"mode":"digest"');
  await window.evaluate(() => window.Desktop.reloadRouting());
  await fire(window, 'saved-search-run', { id: 1, name: 'Boston', new_count: 2, at: '2026-01-01T00:00:00Z' });
  await window.waitForTimeout(300);
  expect((await notes(window)).length).toBe(0);
  const held = await window.evaluate(() => JSON.parse(localStorage.getItem('fistbump.notify-digest')));
  expect(held.length).toBe(1);

  // The window has passed (the held item is two days old): one notification goes out.
  await window.evaluate(() => {
    const items = JSON.parse(localStorage.getItem('fistbump.notify-digest'));
    items.forEach(i => { i.at -= 2 * 86400000; });
    localStorage.setItem('fistbump.notify-digest', JSON.stringify(items));
    return window.Desktop.flushDigest();
  });
  await window.waitForFunction(() => (window.__notifications || []).length === 1);
  expect((await notes(window))[0].title).toContain('2 new roles');

  // Off: nothing is sent and nothing is held.
  await row.selectOption('off');
  await expect(window.locator('#notify-sound-new-matches')).toBeDisabled();
  await expect.poll(() => stored(window)).toContain('"mode":"off"');
  await window.evaluate(() => window.Desktop.reloadRouting());
  await fire(window, 'saved-search-run', { id: 1, name: 'Boston', new_count: 1, at: '2026-01-02T00:00:00Z' });
  await window.waitForTimeout(300);
  expect((await notes(window)).length).toBe(1);

  // Reset to defaults: stored text is empty again and the kind is immediate.
  await window.locator('#notify-routing-reset').click();
  await expect.poll(() => stored(window)).toBe('');
  await expect(row).toHaveValue('immediate');
  await window.evaluate(() => window.Desktop.reloadRouting());
  await fire(window, 'saved-search-run', { id: 1, name: 'Boston', new_count: 3, at: '2026-01-03T00:00:00Z' });
  await window.waitForFunction(() => (window.__notifications || []).length === 2);
});

test('every routing row has labelled controls', async ({ window }) => {
  await window.evaluate(() => { window.App.openSettings('desktop'); });
  const rows = window.locator('#notify-routing-rows tr');
  await expect(rows).toHaveCount(await window.evaluate(() => window.NotifyRouting.KINDS.length));
  for (const select of await window.locator('#notify-routing-rows select').all()) {
    await expect(select).toHaveAttribute('aria-labelledby', /notify-row-.* notify-col-mode/);
  }
});
