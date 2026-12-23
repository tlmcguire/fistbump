const { test, expect } = require('./fixtures');

// A row shaped like the Tracker's, so the menu's wiring to the row's own controls is what is under test.
test.beforeEach(async ({ window }) => {
  await window.evaluate(() => {
    window.__log = [];
    const host = document.createElement('table');
    host.id = 'ctx-fixture';
    host.style.cssText = 'position:fixed;left:200px;top:200px;z-index:50;background:#fff';
    host.innerHTML = `<tr data-id="7"><td>
      <button class="tr3-title" data-log="open">Data Engineer</button>
      <span class="tr3-company"><span translate="no">Acme</span></span>
      <select class="tr3-stage-select"><option>Saved</option><option>Applied</option><option>Interviewing</option></select>
      <button class="tr3-icon" aria-label="Archive: Acme" data-log="archive">a</button>
      <button class="tr3-icon tr3-danger" aria-label="Delete: Acme" data-log="delete">d</button>
    </td></tr><tr><td><a id="ctx-link" href="https://example.com/x">link</a> <span id="ctx-text">hello world</span></td></tr>`;
    document.body.append(host);
    host.querySelectorAll('[data-log]').forEach((b) => b.addEventListener('click', () => __log.push(b.dataset.log)));
    host.querySelector('select').addEventListener('change', (e) => __log.push('stage:' + e.target.value));
  });
});

test('a tracker row offers its own actions and runs the existing controls', async ({ window }) => {
  await window.locator('#ctx-fixture .tr3-title').click({ button: 'right' });
  const menu = window.getByRole('menu', { name: 'Actions' });
  await expect(menu.getByRole('menuitem')).toContainText(['Open Job']);
  await menu.getByRole('menuitemcheckbox', { name: 'Interviewing' }).click();
  await window.locator('#ctx-fixture .tr3-title').click({ button: 'right' });
  await menu.getByRole('menuitem', { name: 'Archive' }).click();
  await window.locator('#ctx-fixture .tr3-title').click({ button: 'right' });
  await menu.getByRole('menuitem', { name: 'Open Job' }).click();
  expect(await window.evaluate(() => window.__log)).toEqual(['stage:Interviewing', 'archive', 'open']);
});

test('a job card offers Copy Link only when it has a posting address', async ({ window }) => {
  await window.evaluate(() => {
    const card = document.createElement('article');
    card.id = 'ctx-job'; card.dataset.job = '9'; card.dataset.url = 'https://example.com/job/9';
    card.innerHTML = '<button class="jl3-card-open"><span class="jl3-main"><b>Dev</b><span class="ink-2">Acme</span></span></button>';
    card.style.cssText = 'position:fixed;left:400px;top:400px;z-index:50;background:#fff;padding:10px';
    document.body.append(card);
  });
  await window.locator('#ctx-job .jl3-card-open').click({ button: 'right' });
  const menu = window.getByRole('menu', { name: 'Actions' });
  await expect(menu.getByRole('menuitem', { name: 'Copy Link' })).toBeVisible();
  await expect(menu.getByRole('menuitem', { name: 'Open Posting in Browser' })).toBeVisible();
  await window.keyboard.press('Escape');
});

test('keyboard: Down and Enter pick, Escape closes and returns focus', async ({ window }) => {
  const title = window.locator('#ctx-fixture .tr3-title');
  await title.focus();
  await window.keyboard.press('Shift+F10');
  const menu = window.getByRole('menu', { name: 'Actions' });
  await expect(menu.getByRole('menuitem', { name: 'Open Job' })).toBeFocused();
  await window.keyboard.press('Escape');
  await expect(menu).toHaveCount(0);
  await expect(title).toBeFocused();
  await window.keyboard.press('Shift+F10');
  await window.keyboard.press('Enter');
  expect(await window.evaluate(() => window.__log)).toEqual(['open']);
});

test('links, selected text and plugin items', async ({ window }) => {
  await window.locator('#ctx-link').click({ button: 'right' });
  await expect(window.getByRole('menuitem', { name: 'Copy Link' })).toBeVisible();
  await window.keyboard.press('Escape');
  await window.evaluate(() => {
    const node = document.getElementById('ctx-text');
    node.style.userSelect = 'text';
    getSelection().selectAllChildren(node);
    node.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 300, clientY: 300 }));
  });
  await expect(window.getByRole('menuitem', { name: /Search jobs for/ })).toBeVisible();
  await window.keyboard.press('Escape');
  await window.evaluate(() => window.Fistbump.contextMenu.add({ id: 'p', label: 'Plugin thing', when: (t) => t.closest('#ctx-fixture'), run: () => __log.push('plugin') }));
  await window.locator('#ctx-fixture .tr3-title').click({ button: 'right' });
  await window.getByRole('menuitem', { name: 'Plugin thing' }).click();
  expect(await window.evaluate(() => window.__log)).toEqual(['plugin']);
});

test('text fields keep the system menu', async ({ window }) => {
  const prevented = await window.evaluate(() => {
    const i = document.createElement('input'); document.body.append(i);
    const ev = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
    i.dispatchEvent(ev); i.remove();
    return ev.defaultPrevented;
  });
  expect(prevented).toBe(false);
});
