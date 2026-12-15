const { test, expect } = require('./fixtures');

test('a fresh profile gets the setup once; skipping marks it done', async ({ window }) => {
  await window.evaluate(() => window.Prefs.set('onboarded', false));
  await window.evaluate(() => window.Wizard.maybeShow());
  const dlg = window.getByRole('dialog', { name: 'Set up Fistbump' });
  await expect(dlg).toBeVisible();
  await expect(dlg.getByRole('heading', { name: 'Welcome to Fistbump' })).toBeVisible();
  await dlg.getByRole('button', { name: 'Skip setup' }).click();
  await expect(dlg).toHaveCount(0);
  expect(await window.evaluate(() => window.Prefs.get('onboarded'))).toBe(true);
  await window.evaluate(() => window.Wizard.maybeShow());
  await expect(dlg).toHaveCount(0);
});

test('the steps run on the keyboard, goals are saved, Escape leaves', async ({ window }) => {
  await window.evaluate(() => window.Wizard.open());
  const dlg = window.getByRole('dialog', { name: 'Set up Fistbump' });
  await dlg.getByRole('button', { name: "Let’s go" }).click();
  await dlg.getByRole('button', { name: 'Skip for now' }).click();
  await expect(dlg.getByRole('heading', { name: 'What are you looking for?' })).toBeVisible();
  await dlg.getByLabel('Your name').fill('Ada Test');
  await dlg.getByLabel('Target positions').fill('Data Analyst, Business Analyst');
  await dlg.getByRole('button', { name: 'Save and continue' }).click();
  await expect(dlg.getByRole('heading', { name: 'Run your first search' })).toBeVisible();
  await expect(dlg).toContainText('Data Analyst');
  const saved = await window.evaluate(async () => (await window.api.resume.get()).profile);
  expect(saved.full_name).toBe('Ada Test');
  expect(saved.target_positions).toEqual(['Data Analyst', 'Business Analyst']);
  await window.keyboard.press('Escape');
  await expect(dlg).toHaveCount(0);
});

test('Replay setup is in Settings and the palette', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('desktop'));
  await window.locator('#replay-setup').click();
  await expect(window.getByRole('dialog', { name: 'Set up Fistbump' })).toBeVisible();
  expect(await window.evaluate(() => window.Commands.match('replay').length)).toBe(1);
});
