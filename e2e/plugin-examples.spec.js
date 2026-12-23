const path = require('node:path');
const { test, expect } = require('./fixtures');

const dir = name => path.join(__dirname, '..', 'plugins-example', name, 'plugin.json');

// Item 62: the sample plugins import from their JSON, add working palette commands, and remove cleanly.
test('example plugins import, run from the palette, and remove', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('plugins'));
  const input = window.locator('input[aria-label="Import local plugin manifest"]');
  await input.setInputFiles(dir('daily-review'));
  await expect(window.getByRole('button', { name: 'Disable Daily review shortcuts' })).toBeVisible();
  await input.setInputFiles(dir('contract-presets'));
  await expect(window.getByRole('button', { name: 'Disable Contract and part-time presets' })).toBeVisible();
  await expect(window.locator('.plugin-tag.local').first()).toHaveText('Local import');

  await window.keyboard.press('Control+p');
  const palette = window.getByRole('dialog', { name: 'Command palette' });
  await expect(palette).toBeVisible();
  await palette.locator('input').fill('Load part-time');
  await palette.getByRole('button', { name: /Load part-time filters/ }).click();
  await expect(palette).toBeHidden();
  await expect(window.locator('#search-employment-type')).toHaveValue('part_time');

  await window.keyboard.press('Control+p');
  await palette.locator('input').fill('application tracker');
  await palette.getByRole('button', { name: /Check the application tracker/ }).click();
  await expect(palette).toBeHidden();
  await expect(window.locator('#view-tracker')).toBeVisible();

  // removing a plugin takes its commands out of the palette
  await window.evaluate(async () => {
    await window.api.plugins.remove('daily-review');
    await window.api.plugins.remove('contract-presets');
  });
  await window.keyboard.press('Control+p');
  await palette.locator('input').fill('Load part-time');
  await expect(palette.getByRole('button', { name: /Load part-time filters/ })).toHaveCount(0);
});
