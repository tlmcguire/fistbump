const { test, expect } = require('./fixtures');

// Item 15: new-match notifications ride the event bus (item 14) and are deduped
// per search per run. The harness records what the shell was asked to notify,
// so the trigger and the dedupe are both observable from the page.
test('a saved-search run with new roles notifies once per run', async ({ window }) => {
  // Turn the kind on — the same pref the Settings toggle writes.
  await window.evaluate(() => { window.Prefs.set('notifyNewMatches', true); });

  const fire = at => window.evaluate(at => {
    window.dispatchEvent(new CustomEvent('fistbump:events', {
      detail: { name: 'saved-search-run', data: { id: 7, name: 'Boston roles', new_count: 3, changed_count: 0, at } },
    }));
  }, at);
  const notes = () => window.evaluate(() => window.__notifications || []);

  await fire('2026-01-01T00:00:00Z');
  await window.waitForFunction(() => (window.__notifications || []).length === 1);
  const first = await notes();
  expect(first[0].title).toContain('3 new roles');
  expect(first[0].title).toContain('saved search');
  expect(first[0].body).toContain('Boston roles');

  // The same run again (a replay of the event): the dedupe holds.
  await fire('2026-01-01T00:00:00Z');
  await window.waitForTimeout(300);
  expect((await notes()).length).toBe(1);

  // A different run (a different timestamp) notifies again.
  await fire('2026-01-02T00:00:00Z');
  await window.waitForFunction(() => (window.__notifications || []).length === 2);

  // A run that found nothing new says nothing.
  await window.evaluate(() => {
    window.dispatchEvent(new CustomEvent('fistbump:events', {
      detail: { name: 'saved-search-run', data: { id: 7, name: 'Boston roles', new_count: 0, at: '2026-01-03T00:00:00Z' } },
    }));
  });
  await window.waitForTimeout(300);
  expect((await notes()).length).toBe(2);

  // With the kind turned off, nothing is said.
  await window.evaluate(() => { window.Prefs.set('notifyNewMatches', false); });
  await fire('2026-01-04T00:00:00Z');
  await window.waitForTimeout(300);
  expect((await notes()).length).toBe(2);
});

// The test button in Settings proves the whole path without waiting for a match.
test('the settings test button sends one notification', async ({ window }) => {
  await window.evaluate(() => { window.App.openSettings('desktop'); });
  await window.locator('#pref-notify-test').click();
  await window.waitForFunction(() => (window.__notifications || []).length === 1);
  const notes = await window.evaluate(() => window.__notifications);
  expect(notes[0].title).toBe('Fistbump test');
  expect(notes[0].body).toBe('Notifications are working.');
});