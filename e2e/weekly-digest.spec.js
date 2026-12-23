const { test, expect } = require('./fixtures');

// Item 97: the weekly review. Opt-in switch, the card for the selected week, stored files, and the
// HTML and CSV the buttons hand over, with hostile company names kept inert.

const mondayOf = d => {
  const x = new Date(d);
  x.setUTCDate(x.getUTCDate() - ((x.getUTCDay() + 6) % 7));
  return x.toISOString().slice(0, 10);
};

test('the weekly review card, opt-in switch and files', async ({ window, harness }) => {
  const lastMonday = mondayOf(new Date(Date.now() - 7 * 86400000));
  await window.evaluate(async ({ lastMonday }) => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const a = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: '=HYPERLINK("http://evil.example","x")' });
    await window.api.applications.create({ job_id: a.id, status: 'Applied', date_applied: lastMonday });
    const b = await window.api.jobs.create({ source: 'manual', position_title: 'Designer', company_name: '<script>window.__pwned=1</script>' });
    await window.api.applications.create({ job_id: b.id, status: 'Applied', date_applied: lastMonday });
  }, { lastMonday });

  // Off by default.
  const list = await window.evaluate(() => window.api.digest.list());
  expect(list.enabled).toBe(false);
  expect(list.weeks).toEqual([]);

  await window.locator('#tab-settings').click();
  await window.getByRole('link', { name: 'Data and privacy' }).click();
  await expect(window.locator('#digest-enabled')).not.toBeChecked();

  // The card for last week shows the counts and a gentle note.
  const card = window.locator('#digest-card');
  await expect(card).toContainText('Applications sent');
  await expect(card.locator('tbody tr').first().locator('td').nth(1)).toHaveText('2');
  await expect(card).toContainText('HYPERLINK');
  await expect(card.locator('script')).toHaveCount(0);
  await expect(window.locator('#digest-open-html')).toBeEnabled();

  // The opt-in switch persists as a setting.
  await window.locator('#digest-enabled').check();
  await expect(window.locator('#digest-status')).toContainText('once each week');
  const settings = await window.evaluate(() => window.api.settings.get());
  expect(settings['digest.enabled']).toBe('on');

  // Saving the week stores both files and lists the week.
  await window.locator('#digest-save').click();
  await expect(window.locator('#digest-status')).toContainText('Saved in the digests folder');
  const after = await window.evaluate(() => window.api.digest.list());
  expect(after.weeks.length).toBe(1);
  const week = after.weeks[0].week;
  await expect(window.locator('#digest-week')).toContainText(week);

  // The generated documents are self-contained and safe.
  const full = await window.evaluate(w => window.api.digest.get(w, { files: true, lang: 'fr' }), week);
  expect(full.stored).toBe(true);
  expect(full.files.html).toContain('Bilan hebdomadaire');
  expect(full.files.html).not.toContain('<script');
  expect(full.files.html).not.toMatch(/(src|href)=|url\(|<link/);
  expect(full.files.csv).toContain("'=HYPERLINK");
  expect(full.files.csv).not.toMatch(/(^|,|\n)=HYPERLINK/);

  // The CSV button downloads the spreadsheet.
  const download = window.waitForEvent('download');
  await window.locator('#digest-download-csv').click();
  expect((await download).suggestedFilename()).toBe(`Fistbump-Weekly-Review-${week}.csv`);
});
