const { test, expect } = require('./fixtures');

// Item 65: the jobs list can toggle its pay column between raw numbers and the compact
// salary-breakdown diagram, the same Sankey family as the tracker's comparison dialog.

const seed = window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: '<PII type="EMAIL" id="24"/>', summary: 'Analyst.' });
  await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', pay_min: 150000, pay_max: 150000 });
  await window.api.jobs.create({ source: 'manual', position_title: 'Data Analyst', company_name: 'Bloomberry', pay_min: 120000, pay_max: 120000 });
});

const openList = async window => {
  await window.evaluate(() => { window.App.go('list'); });
  await window.waitForSelector('.jl3-row');
};

test('comp diagram toggle swaps raw pay numbers for the breakdown diagram', async ({ window }) => {
  await seed(window);
  await openList(window);
  await expect(window.locator('.jl3-mini')).toHaveCount(0);
  await expect(window.locator('.jl3-pay').first()).toContainText('$');

  const toggle = window.locator('button.jl3-quick', { hasText: 'Comp diagram' });
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-pressed', 'true');
  await expect(window.locator('.jl3-mini')).toHaveCount(2);
  const labels = await window.locator('.jl3-mini')
    .evaluateAll(els => els.map(e => e.getAttribute('aria-label')));
  expect(labels.some(l => l && l.includes('gross $150,000'))).toBe(true);
  expect(labels.some(l => l && l.includes('gross $120,000'))).toBe(true);

  await toggle.click();
  await expect(window.locator('.jl3-mini')).toHaveCount(0);
  await expect(window.locator('.jl3-pay').first()).toContainText('$');
});

test('the toggle remembers its state across navigation', async ({ window }) => {
  await seed(window);
  await openList(window);
  await window.locator('button.jl3-quick', { hasText: 'Comp diagram' }).click();
  await expect(window.locator('.jl3-mini')).toHaveCount(2);
  await window.evaluate(() => { window.App.go('home'); });
  await openList(window);
  await expect(window.locator('.jl3-mini')).toHaveCount(2);
});