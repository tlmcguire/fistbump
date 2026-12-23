const { test, expect } = require('./fixtures');

// Theme auto-scheduling (item 71). The page's clock is faked (page.clock) so the switch at the boundary,
// and the catch-up after sleep, can be watched without waiting for evening.
const evening = new Date(2026, 11, 19, 18, 58, 0); // local time, two minutes before night starts
const schedule = { themeSchedule: 'times', dayTheme: 'matcha', nightTheme: 'dracula', dayStart: '07:00', nightStart: '19:00' };

async function openAt(page, harness, time, prefs) {
  await page.clock.install({ time });
  await page.addInitScript(saved => {
    localStorage.setItem('fistbump.prefs', JSON.stringify({ onboarded: true, ...saved }));
  }, prefs);
  await page.goto(harness.url, { waitUntil: 'domcontentloaded' });
}

const theme = page => page.evaluate(() => document.documentElement.dataset.theme);

test('the night theme comes in at the set time, live, with no reload', async ({ page, harness }) => {
  await openAt(page, harness, evening, { ...schedule, reduceMotion: 'on' });
  await expect.poll(() => theme(page)).toBe('matcha');
  expect(await page.evaluate(() => document.documentElement.classList.contains('day'))).toBe(true);
  await page.evaluate(() => { window.__sameDocument = true; });

  await page.clock.fastForward('02:30');

  await expect.poll(() => theme(page)).toBe('dracula');
  const after = await page.evaluate(() => ({
    period: document.documentElement.dataset.period,
    day: document.documentElement.classList.contains('day'),
    vt: document.documentElement.dataset.vt ?? null, //Reduce motion: no view transition was started
    same: window.__sameDocument === true,
  }));
  expect(after).toEqual({ period: 'night', day: false, vt: null, same: true });
});

test('after sleeping through the morning, the day theme is back as soon as the window is seen again', async ({ page, harness }) => {
  await openAt(page, harness, new Date(2026, 11, 19, 23, 0, 0), schedule);
  await expect.poll(() => theme(page)).toBe('dracula');
  // the computer sleeps: the wall clock moves on, but no timer runs
  await page.clock.setSystemTime(new Date(2026, 11, 20, 8, 30, 0));
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
  await expect.poll(() => theme(page)).toBe('matcha');
});

test('Settings > Appearance sets the schedule, and a manual theme pick turns it off and says so', async ({ page, harness }) => {
  await openAt(page, harness, new Date(2026, 11, 19, 10, 0, 0), {});
  await page.evaluate(() => window.App.openSettings('appearance'));
  const panel = page.locator('#theme-schedule-panel');
  await expect(panel).toBeHidden();

  await page.locator('.st3-themeSchedule-row button[data-value="times"]').click();
  await expect(panel).toBeVisible();
  await page.locator('#pref-day-theme').selectOption('matcha');
  await page.locator('#pref-night-theme').selectOption('dracula');
  await expect(page.locator('#theme-schedule-status')).toHaveText('Day theme now, until 19:00.');
  await expect.poll(() => theme(page)).toBe('matcha');

  await page.locator('#pref-night-start').fill('09:30');
  await page.locator('#pref-night-start').dispatchEvent('change');
  await expect.poll(() => theme(page)).toBe('dracula');
  await expect(page.locator('#theme-schedule-status')).toHaveText('Night theme now, until 07:00.');

  await page.locator('.st3-swatch[data-theme="cyber"]').click();
  expect(await page.evaluate(() => window.Prefs.get('themeSchedule'))).toBe('off');
  await expect.poll(() => theme(page)).toBe('cyber');
  await expect(panel).toBeHidden();
  await expect(page.locator('#theme-schedule-status')).toContainText('because you picked a theme by hand');
  await expect(page.locator('.st3-themeSchedule-row button[data-value="off"]')).toHaveAttribute('aria-checked', 'true');
});
