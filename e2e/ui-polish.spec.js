const { test, expect } = require('./fixtures');

// UI polish pins: placeholders that fit their inputs, counts that read right in the singular,
// and titles that say their whole self on hover when the column ellipsizes them.

// The placeholder is measured with a hidden span in the input's own font: if it is wider than
// the space the input gives it, the gray hint gets cut mid-word.
const placeholderFits = window => window.evaluate(() => {
  const bad = [];
  const span = document.createElement('span');
  span.style.cssText = 'position:absolute;visibility:hidden;white-space:pre;';
  document.body.append(span);
  for (const inp of document.querySelectorAll('input[placeholder], textarea[placeholder]')) {
    if (inp.clientWidth < 40 || inp.offsetParent === null) continue; // hidden panels are not on screen
    const cs = getComputedStyle(inp);
    span.style.font = cs.font;
    span.style.letterSpacing = cs.letterSpacing;
    span.textContent = inp.placeholder;
    const icon = inp.parentElement && getComputedStyle(inp.parentElement).position === 'relative' && inp.parentElement.querySelector('svg') ? 26 : 0;
    const avail = inp.clientWidth - (parseFloat(cs.paddingLeft) || 0) - (parseFloat(cs.paddingRight) || 0) - icon;
    if (span.getBoundingClientRect().width > avail + 1) bad.push(inp.placeholder);
  }
  span.remove();
  return bad;
});

test('placeholders fit their inputs at a normal window', async ({ window }) => {
  await window.setViewportSize({ width: 1280, height: 800 });
  for (const [name, open] of [['tracker', () => window.App.go('tracker')], ['resume', () => window.App.go('resume')], ['saved', () => { location.hash = '#/list'; }]]) {
    await window.evaluate(`(${open.toString()})()`);
    await window.waitForTimeout(600);
    expect(await placeholderFits(window), `${name} clips a placeholder`).toEqual([]);
  }
});

test('an empty tailored library has one clear next step', async ({ window }) => {
  await window.evaluate(() => { location.hash = '#/library'; });
  await expect(window.locator('.lib3-none')).toBeVisible();
  await expect(window.locator('#view-library')).toHaveClass(/lib3-empty-library/);
  await expect(window.locator('.lib3-preview')).toBeHidden();
  await expect(window.locator('.lib3-none')).toContainText('Go to your jobs');
});

test('standalone table and switch controls meet the 24px target floor', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Designer', company_name: 'Acme' });
    await window.api.applications.create({ job_id: job.id, status: 'Applied' });
  });
  await window.evaluate(() => window.App.go('tracker'));
  const sort = window.locator('.tr3-table .sort-button').first();
  await expect(sort).toBeVisible();
  expect((await sort.boundingBox()).height).toBeGreaterThanOrEqual(24);
  await window.evaluate(() => window.App.openSettings('appearance'));
  const toggle = window.locator('#pref-high-contrast');
  await expect(toggle).toBeVisible();
  expect((await toggle.boundingBox()).height).toBeGreaterThanOrEqual(24);
});

test('the intel digest counts in the singular when there is one', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.jobs.create({ source: 'pasted', position_title: 'Data Engineer', company_name: 'Acme Robotics', location: 'Remote', work_mode: 'Remote', raw_text: 'Role\n\n- SQL' });
    window.App.go('intelligence');
  });
  await window.waitForSelector('#int3-digest');
  const labels = await window.locator('#int3-digest').evaluate(el => [...el.querySelectorAll('span.ink-2')].map(s => s.textContent));
  expect(labels).toContain('new job');
  expect(labels).not.toContain('new jobs');
});

test('an ellipsized job title still says its whole self on hover', async ({ window }) => {
  const title = 'Full-Stack Software Engineer, Signals and Data Platforms';
  await window.evaluate(async t => {
    await window.api.jobs.create({ source: 'pasted', position_title: t, company_name: 'Zscaler International Holdings', location: 'San Jose, CA', work_mode: 'Hybrid', raw_text: 'Role\n\n- SQL' });
    location.hash = '#/list';
  }, title);
  await window.waitForSelector('.jl3-row .jl3-main b');
  expect(await window.locator('.jl3-row .jl3-main b').first().getAttribute('title')).toBe(title);
});
