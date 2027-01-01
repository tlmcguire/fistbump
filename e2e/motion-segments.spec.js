const { test, expect } = require('./fixtures');

// The motion language pins: the selection pill slides between segments and jumps under Reduce motion,
// the omnibox suggestions settle in, and both obey the motion settings the way everything else does.
test('segment selection slides its pill, and reduced motion turns the slide into a jump', async ({ window }) => {
  await window.evaluate(async () => {
    await window.FistBumpAPI.jobs.create({ source: 'pasted', position_title: 'Data Analyst', company_name: 'Tidewater', location: 'Remote', work_mode: 'Remote', raw_text: 'Role\n\n- SQL' });
    location.hash = '#/list';
  });
  await window.waitForSelector('.jl3-stages .seg-marker');
  await window.waitForFunction(() => !document.querySelector('.jl3-stages .seg-marker')?.classList.contains('seg-marker-init'));
  const marker = window.locator('.jl3-stages .seg-marker');
  //with motion on, the pill travels
  const duration = await marker.evaluate(el => getComputedStyle(el).transitionDuration);
  expect(duration).not.toBe('0s');
  await window.evaluate(() => {
    const marker = document.querySelector('.jl3-stages .seg-marker');
    window.__segMarker = marker;
    window.__segTransitionStarts = 0;
    marker.addEventListener('transitionstart', event => {
      if (event.propertyName === 'transform') window.__segTransitionStarts++;
    });
  });
  const before = await marker.evaluate(el => el.style.transform);
  expect(before).toContain('translate');
  await window.locator('.jl3-stages button').nth(1).click();
  await window.waitForFunction(() => window.__segTransitionStarts > 0);
  expect(await marker.evaluate(el => el === window.__segMarker)).toBe(true);
  await expect.poll(() => window.locator('.jl3-stages button[aria-selected="true"]').evaluate(el => getComputedStyle(el).color)).toBe('rgb(21, 26, 74)');
  //the pill carries the selected paper: the selected button gives its own background up (the swap
  //eases like every other button, so let it settle before reading it)
  await window.waitForTimeout(400);
  const selectedBg = await window.locator('.jl3-stages button[aria-selected="true"]').evaluate(el => getComputedStyle(el).backgroundColor);
  expect(selectedBg).toBe('rgba(0, 0, 0, 0)');

  //with Reduce motion the same pill exists but does not travel
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'on'));
  await window.waitForFunction(() => document.documentElement.classList.contains('reduce-motion'));
  await expect(marker).toBeVisible();
  expect(await marker.evaluate(el => getComputedStyle(el).transitionDuration)).toBe('0s');
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'off'));
});

test('intel selection keeps its pill and label visible while it travels', async ({ window }) => {
  await window.evaluate(() => { location.hash = '#/intelligence'; });
  await window.waitForSelector('.int3 .jl3-stages .seg-marker');
  await window.waitForFunction(() => !document.documentElement.dataset.vt && !document.querySelector('.int3 .jl3-stages .seg-marker')?.classList.contains('seg-marker-init'));
  const marker = window.locator('.int3 .jl3-stages .seg-marker');
  await window.evaluate(() => {
    const marker = document.querySelector('.int3 .jl3-stages .seg-marker');
    window.__intelMarker = marker;
    window.__intelTransitionStarts = 0;
    marker.addEventListener('transitionstart', event => {
      if (event.propertyName === 'transform') window.__intelTransitionStarts++;
    });
  });
  await window.locator('.int3 .jl3-stages button').nth(1).click();
  await window.waitForFunction(() => window.__intelTransitionStarts > 0);
  expect(await marker.evaluate(el => el === window.__intelMarker)).toBe(true);
  await expect.poll(() => window.locator('.int3 .jl3-stages button[aria-selected="true"]').evaluate(el => getComputedStyle(el).color)).toBe('rgb(21, 26, 74)');
});

test('the omnibox suggestions settle in under the bar', async ({ window }) => {
  await window.evaluate(async () => {
    await window.FistBumpAPI.jobs.create({ source: 'pasted', position_title: 'Data Analyst', company_name: 'Tidewater', location: 'Remote', work_mode: 'Remote', raw_text: 'Role\n\n- SQL' });
  });
  await window.locator('#omnibox-input').fill('tide');
  await window.waitForSelector('#omnibox-panel:not([hidden])');
  const name = await window.locator('#omnibox-panel').evaluate(el => getComputedStyle(el).animationName);
  expect(name).not.toBe('none');
});
