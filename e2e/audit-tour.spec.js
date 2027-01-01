const { test, expect } = require('./fixtures');

// Audit tour: every main view, in day and night, must pass a contrast check (4.5:1, 3:1 for large
// text) and a console check (no page errors, no console errors). Fails, not just logs, on either.

const CONTRAST_JS = () => {
  const lum = color => {
    if (color.startsWith('oklab')) {
      //oklab L is perceptual lightness, roughly the cube root of relative luminance
      const m = color.match(/oklab\(([\d.]+)/); if (!m) return null;
      return Math.pow(parseFloat(m[1]), 3);
    }
    //color-mix() resolves to color(srgb r g b / a), whose channels are 0..1 rather than 0..255.
    const srgb = color.match(/^color\(srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)(?:\s*\/\s*([\d.]+))?\)$/);
    if (srgb) {
      if (srgb[4] !== undefined && Number(srgb[4]) < 0.5) return null;
      const v = srgb.slice(1, 4).map(Number).map(s => s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4));
      return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
    }
    const m = color.match(/\d+(?:\.\d+)?/g); if (!m) return null;
    const [r, g, b, a] = m.map(Number);
    if (a !== undefined && a < 0.5) return null;
    const v = [r, g, b].map(s => { s /= 255; return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4); });
    return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
  };
  const bgOf = el => {
    for (let n = el; n && n !== document.body; n = n.parentElement) {
      const bg = getComputedStyle(n).backgroundColor;
      if (bg && !bg.endsWith(', 0)') && bg !== 'rgba(0, 0, 0, 0)') return bg;
    }
    return getComputedStyle(document.body).backgroundColor;
  };
  const bad = [];
  document.querySelectorAll('body *').forEach(el => {
    if (el.tagName.toLowerCase() === 'use') return; //icon reference, no text of its own
    const hasDirectText = [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim());
    if (!hasDirectText) return; //decorative bars, dots, icons: no text to read
    const r = el.getBoundingClientRect();
    if (r.width === 0 || r.height === 0 || r.bottom < 0 || r.top > innerHeight) return;
    const cs = getComputedStyle(el);
    if (cs.visibility === 'hidden' || cs.display === 'none') return;
    const fg = lum(cs.color), bg = lum(bgOf(el));
    if (fg === null || bg === null) return;
    const ratio = (Math.max(fg, bg) + 0.05) / (Math.min(fg, bg) + 0.05);
    const size = parseFloat(cs.fontSize), large = size >= 24 || (size >= 18.66 && (cs.fontWeight === 'bold' || cs.fontWeight >= 700));
    if (ratio < (large ? 3 : 4.5)) {
      bad.push(`${el.tagName.toLowerCase()}.${(el.className.baseVal ?? el.className ?? '').toString().split(' ')[0]} "${el.textContent.trim().slice(0, 30)}" ${ratio.toFixed(2)} (${cs.color} on ${bgOf(el)})`);
    }
  });
  return [...new Set(bad)].slice(0, 25);
};

const VIEW_JS = async (window, name, route) => {
  await window.evaluate(r => window.App.go(r), route);
  await window.waitForTimeout(700);
  return window.evaluate(CONTRAST_JS);
};

test('audit tour: contrast and console clean in day and night', async ({ window }) => {
  const errors = [];
  window.on('pageerror', e => errors.push('pageerror: ' + e.message));
  window.on('console', m => { if (m.type() === 'error') errors.push('console: ' + m.text()); });
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', raw_text: 'Go, SQL' });
    await window.api.applications.create({ job_id: job.id, status: 'Applied' });
  });
  for (const mode of ['day', 'darker']) {
    await window.evaluate(m => { document.documentElement.classList.remove('day', 'darker'); document.documentElement.classList.add(m); }, mode);
    for (const [name, route] of [['home', 'home'], ['list', 'list'], ['tracker', 'tracker'], ['library', 'library'], ['resume', 'resume'], ['tailor', 'tailor'], ['search', 'jobs']]) {
      const bad = await VIEW_JS(window, name, route);
      if (bad.length) console.log(`BAD ${mode}/${name}:`, JSON.stringify(bad));
      expect(bad, `${mode}/${name} low-contrast`).toEqual([]);
    }
    // Settings is hash-routed inside Jobs (#/jobs/settings); tour its categories too.
    for (const category of ['appearance', 'ai', 'data', 'desktop']) {
      await window.evaluate(c => window.App.openSettings(c), category);
      await expect(window.locator('#settings-pane')).toBeVisible();
      await window.waitForTimeout(400);
      const bad = await window.evaluate(CONTRAST_JS);
      expect(bad, `${mode}/settings:${category} low-contrast`).toEqual([]);
    }
  }
  expect(errors, 'page/console errors').toEqual([]);
});
