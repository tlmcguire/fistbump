const { test: base, expect } = require('@playwright/test');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { startHarness } = require('./harness');

// Each test gets a fresh fistbump-core backend with its own temporary data folder.
const test = base.extend({
  harness: async ({}, use) => {
    const dataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'fistbump-e2e-'));
    const harness = await startHarness(dataDir);
    await use(harness);
    await harness.close();
    // Windows can hold the database file for a moment after the process exits; retry the cleanup.
    for (let attempt = 0; ; attempt++) {
      try { fs.rmSync(dataDir, { recursive: true, force: true }); break; } catch (err) {
        if (attempt >= 20 || !['EBUSY', 'EPERM', 'ENOTEMPTY'].includes(err.code)) throw err;
        await new Promise(resolve => setTimeout(resolve, 100));
      }
    }
  },
  window: async ({ page, harness }, use) => {
    // the first-run setup is its own spec; every other test starts past it
    await page.addInitScript(() => {
      try { const k = 'fistbump.prefs'; const v = JSON.parse(localStorage.getItem(k) || '{}'); if (v.onboarded === undefined) { v.onboarded = true; localStorage.setItem(k, JSON.stringify(v)); } } catch {}
    });
    await page.goto(harness.url, { waitUntil: 'domcontentloaded' });
    await use(page);
  },
});

module.exports = { test, expect };
