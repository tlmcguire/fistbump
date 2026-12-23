const { test, expect } = require('./fixtures');

// Text size scales the whole page from one root value. Each choice sets it, and at the largest scale no main
// view may run wider than the window.
const SCALES = { small: 0.9, default: 1, large: 1.15, larger: 1.3 };

test('each text size sets the root scale and persists', async ({ window }) => {
  for (const [size, scale] of Object.entries(SCALES)) {
    await window.evaluate(s => window.Prefs.set('textSize', s), size);
    const root = await window.evaluate(() => ({
      zoom: parseFloat(getComputedStyle(document.documentElement).zoom),
      scale: parseFloat(document.documentElement.style.getPropertyValue('--text-scale')),
      stored: JSON.parse(localStorage.getItem('fistbump.prefs')).textSize,
    }));
    expect(root).toEqual({ zoom: scale, scale, stored: size });
  }
});

test('Settings > Appearance shows the preview line and follows the choice', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('appearance'));
  const select = window.locator('#pref-text-size');
  await select.selectOption('larger');
  await expect(window.locator('#text-size-pct')).toHaveText('130%');
  await expect(window.locator('.text-size-preview span')).toBeVisible();
  expect(await window.evaluate(() => document.documentElement.dataset.textSize)).toBe('larger');
  await select.selectOption('default');
  await expect(window.locator('#text-size-pct')).toHaveText('100%');
  expect(await window.evaluate(() => document.documentElement.dataset.textSize)).toBeUndefined();
});

test('no key view overflows sideways at the largest text size', async ({ window }) => {
  await window.setViewportSize({ width: 1200, height: 760 });
  await window.evaluate(async () => {
    await window.api.jobs.create({ source: 'pasted', position_title: 'Full-Stack Software Engineer, Signals', company_name: 'Zscaler',
      location: 'San Jose, CA', work_mode: 'Hybrid', raw_text: 'Role\n\nRequirements:\n- Experience with SQL' });
    window.Prefs.set('textSize', 'larger');
  });
  const open = {
    home: () => window.App.go('home'),
    find: () => window.App.openTab('tab-find'),
    tracker: () => window.App.go('tracker'),
    settings: () => window.App.openSettings('appearance'),
  };
  const over = [];
  for (const name of Object.keys(open)) {
    await window.evaluate(n => ({
      home: () => window.App.go('home'), find: () => window.App.openTab('tab-find'),
      tracker: () => window.App.go('tracker'), settings: () => window.App.openSettings('appearance'),
    })[n](), name);
    await window.waitForTimeout(700);
    const extra = await window.evaluate(() => {
      const wide = [...document.querySelectorAll('.app *')].filter(n => n.offsetParent && n.getBoundingClientRect().right > innerWidth + 1 && n.getBoundingClientRect().width > 0);
      return { page: document.documentElement.scrollWidth - innerWidth, first: wide[0]?.className || wide[0]?.tagName || '' };
    });
    if (process.env.TEXT_SCALE_SHOTS) await window.screenshot({ path: `${process.env.TEXT_SCALE_SHOTS}/${name}.png` });
    if (extra.page > 0 || extra.first) over.push(`${name}: page +${extra.page}px, first past the edge: ${extra.first}`);
  }
  expect(over).toEqual([]);
});
