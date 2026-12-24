const { test, expect } = require('./fixtures');

// Item 41: market-intelligence signals on the job page, from the bundled pack.
test('a software job shows market lines with source and vintage', async ({ window }) => {
  await window.evaluate(async () => {
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', location: 'Seattle', raw_text: 'Build APIs with go and kubernetes.' });
    window.__marketJob = job.id;
  });
  await window.evaluate(id => window.JobPage.open(id), await window.evaluate(() => window.__marketJob));
  await expect(window.locator('.job3-market-line').first()).toBeVisible({ timeout: 10000 });
  await expect(window.locator('.job3-market-line').first()).toContainText(/BLS OEWS|typically hire/);
});
