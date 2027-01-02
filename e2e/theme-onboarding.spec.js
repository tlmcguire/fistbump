const { test, expect } = require('./fixtures');

// First-run polish: every theme's onboarding path shows the setup dialog, and skipping marks it done.

const THEMES = [
  'classic', 'bubblegum', 'techno', 'cyber', 'retro', 'vaporwave', 'dracula', 'matcha',
  'midnight-gold', 'ocean-abyss', 'arcade', 'glass',
  'january', 'february', 'march', 'april', 'may', 'june', 'july', 'august',
  'september', 'october', 'november', 'december',
];

for (const theme of THEMES) {
  test(`onboarding works in the ${theme} theme`, async ({ window }) => {
    await window.evaluate(t => window.Prefs.set('theme', t), theme);
    await window.evaluate(() => window.Prefs.set('onboarded', false));
    await window.evaluate(() => window.Wizard.maybeShow());
    const dlg = window.getByRole('dialog', { name: 'Set up Fistbump' });
    await expect(dlg).toBeVisible();
    await expect(dlg.getByRole('heading', { name: 'Welcome to Fistbump' })).toBeVisible();
    await dlg.getByRole('button', { name: 'Skip setup' }).click();
    await expect(dlg).toHaveCount(0);
    expect(await window.evaluate(() => window.Prefs.get('onboarded'))).toBe(true);
  });
}
