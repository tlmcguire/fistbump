// Captures real screenshots of each official plugin's commands in the command palette.
// Usage: node scripts/plugin-previews.js   (needs `npm run build:go` first)
// Writes plugin-catalog/previews/<id>.jpg and the copies the app bundles.
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { chromium } = require('@playwright/test');
const { startHarness } = require('../e2e/harness');

const ROOT = path.join(__dirname, '..');
const catalog = JSON.parse(fs.readFileSync(path.join(ROOT, 'plugin-catalog', 'catalog.json'), 'utf8'));
const QUERY = { 'quick-navigation': 'quick', 'remote-search': 'remote', 'security-search': 'security' };
const OUT = [path.join(ROOT, 'plugin-catalog', 'previews'), path.join(ROOT, 'backend', 'internal', 'plugins', 'previews')];

(async () => {
  const browser = await chromium.launch({ channel: 'chrome' });
  for (const plugin of catalog.plugins) {
    const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'fistbump-previews-'));
    const harness = await startHarness(dataDir);
    try {
      const page = await browser.newPage({ viewport: { width: 960, height: 540 }, colorScheme: 'dark' });
      await page.goto(harness.url, { waitUntil: 'domcontentloaded' });
      await page.evaluate(({ id, version }) => window.api.plugins.install({ id, version }), plugin);
      await page.reload({ waitUntil: 'domcontentloaded' });
      await page.waitForSelector('.bottombar');
      await page.keyboard.press('Control+p');
      await page.waitForSelector('dialog.command-dialog[open]');
      await page.fill('dialog.command-dialog input', QUERY[plugin.id] || plugin.name.toLowerCase());
      await page.waitForSelector('dialog.command-dialog .command-options button');
      await page.waitForTimeout(400);
      const shot = await page.screenshot({ type: 'jpeg', quality: 80 });
      if (shot.length > 128 * 1024) throw new Error(`${plugin.id} preview is ${shot.length} bytes`);
      for (const dir of OUT) fs.writeFileSync(path.join(dir, path.basename(plugin.image)), shot);
      console.log(`${plugin.id}: ${shot.length} bytes`);
      await page.close();
    } finally {
      await harness.close();
      fs.rmSync(dataDir, { recursive: true, force: true });
    }
  }
  await browser.close();
})().catch((error) => { console.error(error); process.exit(1); });
