const { test, expect } = require('./fixtures');

test('dragging a file over the window shows a veil that names what the drop does', async ({ window }) => {
  const veilText = (name, type) => window.evaluate(([n, t]) => {
    const dt = new DataTransfer();
    dt.items.add(new File(['x'], n, { type: t }));
    document.body.dispatchEvent(new DragEvent('dragenter', { bubbles: true, cancelable: true, dataTransfer: dt }));
    return document.querySelector('.drop-veil')?.textContent || null;
  }, [name, type]);
  expect(await veilText('cv.pdf', 'application/pdf')).toBe('Drop to import your resume');
  await window.evaluate(() => document.body.dispatchEvent(new DragEvent('dragleave', { bubbles: true, dataTransfer: new DataTransfer() })));
  await window.evaluate(() => window.dispatchEvent(new Event('blur')));
  await expect(window.locator('.drop-veil')).toHaveCount(0);
  expect(await veilText('mail.eml', 'message/rfc822')).toBe('Drop to import job alerts');
  await window.evaluate(() => window.dispatchEvent(new Event('blur')));
  expect(await veilText('post.txt', 'text/plain')).toBe('Drop to paste a job posting');
  expect(await window.evaluate(() => getComputedStyle(document.querySelector('.drop-veil')).pointerEvents)).toBe('none');
});

test('double-clicking a row opens it, but not when the target is a control', async ({ window }) => {
  await window.evaluate(() => {
    window.__log = [];
    const row = document.createElement('div');
    row.id = 'dbl'; row.dataset.job = '1';
    row.innerHTML = '<button class="jl3-open">Open</button><span id="dbl-text">words</span><button id="dbl-other">Other</button>';
    row.style.cssText = 'position:fixed;left:50px;top:300px;z-index:50;background:#fff;color:#000;padding:20px';
    document.body.append(row);
    row.querySelector('.jl3-open').addEventListener('click', () => __log.push('open'));
  });
  await window.locator('#dbl-text').dblclick();
  await window.locator('#dbl-other').dblclick();
  expect(await window.evaluate(() => window.__log)).toEqual(['open']);
});

test('the drop veil is decoration with a live announcement, ignores text drags, warns on unsupported files and closes on Escape', async ({ window }) => {
  const drag = (kind, name, type) => window.evaluate(([k, n, t]) => {
    const dt = new DataTransfer();
    if (k === 'file') dt.items.add(new File(['x'], n, { type: t }));
    else dt.items.add('some words', 'text/plain');
    document.body.dispatchEvent(new DragEvent('dragenter', { bubbles: true, cancelable: true, dataTransfer: dt }));
  }, [kind, name, type]);
  await drag('text');
  await expect(window.locator('.drop-veil')).toHaveCount(0);
  await drag('file', 'cv.pdf', 'application/pdf');
  await expect(window.locator('.drop-veil')).toHaveAttribute('aria-hidden', 'true');
  await expect(window.locator('#drop-live')).toHaveText('Drop to import your resume');
  await expect(window.locator('body')).toHaveAttribute('data-drop-dest', 'resume');
  await window.keyboard.press('Escape');
  await expect(window.locator('.drop-veil')).toHaveCount(0);
  await drag('file', 'pic.png', 'image/png');
  await expect(window.locator('.drop-veil')).toContainText('Can’t import this kind of file');
  await window.keyboard.press('Escape');
});
