const { test, expect } = require('./fixtures');

const openHome = async window => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
  });
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  await window.locator('.home3-week').waitFor();
};

const openLayoutSettings = async window => {
  await window.evaluate(() => { location.hash = '#/jobs/settings/layout'; });
  await window.locator('#layout-widgets').waitFor();
};

test('an optional widget can be added, resized, and removed', async ({ window }) => {
  await openHome(window);
  await openLayoutSettings(window);
  await window.locator('#layout-widgets button', { hasText: 'Add Quick actions' }).click();
  //The preference must restore the widget after a fresh startup, not only in this session.
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  const widget = window.locator('[data-card="quick-actions"]');
  await expect(widget).toBeVisible();
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
  await widget.locator('.home3-badge.scale-up').click();
  await expect(widget).toHaveAttribute('data-scale', '1.125');
  const saved = await window.evaluate(() => JSON.parse(localStorage.getItem('fistbump.prefs')).homeLayout);
  expect(saved.scales['quick-actions']).toBe(1.125);
  await openLayoutSettings(window);
  await window.locator('#layout-widgets button', { hasText: 'Remove Quick actions' }).click();
  await window.evaluate(() => window.App.go('home'));
  await expect(window.locator('[data-card="quick-actions"]')).toHaveCount(0);
});

test('the in-app SDK builds a Home widget without a full reload', async ({ window }) => {
  await openHome(window);
  await window.evaluate(() => {
    window.sdkWidgetOff = window.Fistbump.widgets.add({
      id: 'sdk-note', label: 'SDK note',
      build: () => {
        const section = document.createElement('section');
        section.className = 'paper';
        section.textContent = 'SDK widget body';
        return section;
      },
    });
  });
  const widget = window.locator('[data-card="sdk-note"]');
  await expect(widget).toHaveCount(1);
  await expect(widget).toContainText('SDK widget body');
  await window.evaluate(() => window.sdkWidgetOff());
  await expect(widget).toHaveCount(0);
});

test('dragging shows a destination and Escape hides it', async ({ window }) => {
  await openHome(window);
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
  const from = window.locator('.home3-grid > [data-card="matches"]');
  const to = window.locator('.home3-grid > [data-card="pipe"]');
  await from.scrollIntoViewIfNeeded();
  const a = await from.boundingBox();
  const b = await to.boundingBox();
  await window.mouse.move(a.x + a.width / 2, a.y + 24);
  await window.mouse.down();
  await window.mouse.move(a.x + a.width / 2, a.y + 40, { steps: 3 });
  await window.mouse.move(b.x + b.width / 2, b.y + b.height / 3, { steps: 8 });
  const zone = window.locator('.home3-drop-zone');
  await expect(zone).toBeVisible();
  await expect(zone).toContainText('Drop');
  await window.keyboard.press('Escape');
  await window.mouse.up();
  await expect(zone).toBeHidden();
});

test('a declarative plugin widget renders only its bounded content', async ({ window }) => {
  await openHome(window);
  await window.evaluate(() => {
    window.HomeWidgets.syncPlugins([{ enabled: true, manifest: {
      id: 'demo', name: 'Demo',
      widgets: [{ id: 'links', label: 'Demo links', type: 'links', items: [{ label: 'Open tracker', view: 'tracker' }] }],
    } }]);
    window.HomeWidgets.enable('plugin-demo-links');
  });
  const widget = window.locator('[data-card="plugin-demo-links"]');
  await expect(widget).toBeVisible();
  await expect(widget).toContainText('Demo links');
  await expect(widget.getByRole('button', { name: 'Open tracker' })).toBeVisible();
  await window.evaluate(() => window.HomeWidgets.syncPlugins([]));
  await expect(widget).toHaveCount(0);
});
