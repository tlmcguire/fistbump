const { test, expect } = require('./fixtures');

// The seamlessness pins: the bar's active pill slides between items instead of popping, a page
// change settles in over a bar that holds still (no sideways slide), and every piece of it
// obeys the motion settings the way everything else does.
test('the nav pill slides between items, and reduced motion turns the slide into a jump', async ({ window }) => {
  await window.waitForSelector('.bottombar-nav .nav-marker');
  const marker = window.locator('.bottombar-nav .nav-marker');
  //with motion on, the pill travels and carries the full active item
  expect(await marker.evaluate(el => getComputedStyle(el).transitionDuration)).not.toBe('0s');
  //the old per-item dot is gone: one marker for the whole bar
  expect(await window.locator('#nav-home').evaluate(el => getComputedStyle(el, '::after').content)).toBe('none');
  await window.evaluate(() => {
    const marker = document.querySelector('.bottombar-nav .nav-marker');
    window.__navMarker = marker;
    window.__navTransitionStarts = 0;
    document.addEventListener('animationstart', event => {
      if (event.pseudoElement === '::view-transition-group(navmarker)' && event.animationName.includes('view-transition-group-anim-navmarker')) window.__navTransitionStarts++;
    }, true);
  });
  const before = await marker.evaluate(el => el.style.transform);
  expect(before).toContain('translateX');
  const pill = await marker.evaluate(el => ({width: el.style.width, height: el.style.height}));
  const active = await window.locator('.bottombar-nav [aria-current="page"]').evaluate(el => ({width: `${el.offsetWidth}px`, height: `${el.offsetHeight}px`}));
  expect(pill).toEqual(active);
  await window.locator('#nav-resume').click();
  await window.waitForFunction(() => window.__navTransitionStarts > 0);
  expect(await marker.evaluate(el => el === window.__navMarker)).toBe(true);
  expect(await marker.evaluate(el => getComputedStyle(el).zIndex)).toBe('0');
  await window.waitForFunction(() => !document.documentElement.dataset.vt);
  expect(await window.locator('.bottombar-nav').evaluate(el => el.classList.contains('nav-still') || el.classList.contains('nav-capture-done'))).toBe(false);
  //with Reduce motion the same pill exists but does not travel
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'on'));
  await window.waitForFunction(() => document.documentElement.classList.contains('reduce-motion'));
  expect(await marker.evaluate(el => getComputedStyle(el).transitionDuration)).toBe('0s');
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'off'));
});

test('the nav pill follows translated labels', async ({ window }) => {
  await window.waitForSelector('.bottombar-nav .nav-marker');
  await window.evaluate(() => window.I18n.change('es'));
  await window.waitForFunction(() => {
    const nav = document.querySelector('.bottombar-nav');
    const active = nav?.querySelector('.bar-item[aria-current="page"]');
    const marker = nav?.querySelector('.nav-marker');
    if (!active || !marker) return false;
    const a = active.getBoundingClientRect(), m = marker.getBoundingClientRect();
    return Math.abs(a.x - m.x) < 1 && Math.abs(a.width - m.width) < 1;
  });
  const aligned = await window.evaluate(() => {
    const active = document.querySelector('.bottombar-nav .bar-item[aria-current="page"]');
    const marker = document.querySelector('.bottombar-nav .nav-marker');
    const a = active.getBoundingClientRect(), m = marker.getBoundingClientRect();
    return Math.abs(a.x - m.x) < 1 && Math.abs(a.width - m.width) < 1;
  });
  expect(aligned).toBe(true);
  await window.evaluate(() => window.I18n.change('en'));
});

test('a page change settles in over a bar that holds still', async ({ window }) => {
  await window.evaluate(() => {
    window.__vtLog = [];
    new MutationObserver(records => {
      for (const r of records) if (r.attributeName === 'data-vt') window.__vtLog.push(document.documentElement.dataset.vt);
    }).observe(document.documentElement, { attributes: true, attributeFilter: ['data-vt'] });
  });
  //the bar carries its own transition name (navbar), so it stays put while the page settles
  expect(await window.locator('.bottombar').evaluate(el => getComputedStyle(el).viewTransitionName)).toBe('navbar');
  //the settle, not a slide: the incoming page fades and rises a few pixels, nothing travels sideways
  const motion = await window.evaluate(() => {
    const sheet = [...document.styleSheets].flatMap(s => { try { return [...s.cssRules]; } catch { return []; } });
    const rule = sheet.find(r => r.selectorText?.includes('[data-vt="route"]') && r.selectorText.includes('view-transition-new'));
    const key = sheet.find(r => r.name === 'route-in');
    return { rule: !!rule, keyframes: key ? key.cssText : '' };
  });
  expect(motion.rule).toBe(true);
  expect(motion.keyframes).toContain('translateY(8px)');
  expect(motion.keyframes).not.toContain('translateX');
  //every view change runs the transition
  await window.locator('#nav-resume').click();
  await window.waitForTimeout(700);
  expect(await window.evaluate(() => window.__vtLog)).toContain('route');
  await window.locator('#nav-home').click();
  await window.waitForTimeout(700);
  expect(await window.evaluate(() => window.__vtLog.filter(v => v === 'route').length)).toBeGreaterThanOrEqual(2);
  //the attribute is cleaned up afterwards
  await window.waitForFunction(() => !('vt' in document.documentElement.dataset));
  //under Reduce motion the glide is skipped entirely: the page simply changes
  await window.evaluate(() => { window.Prefs.set('reduceMotion', 'on'); window.__vtLog = []; });
  await window.waitForFunction(() => document.documentElement.classList.contains('reduce-motion'));
  await window.locator('#nav-calendar').click();
  await window.waitForTimeout(500);
  expect(await window.evaluate(() => window.__vtLog)).toEqual([]);
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'off'));
});