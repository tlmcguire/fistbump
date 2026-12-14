#!/usr/bin/env node
// Refreshes backend/internal/fx/fx.json with the latest ECB reference rates, one rate per
// currency against the US dollar. The table ships with the app and is only ever refreshed here,
// at build or release time: a search never touches the network, and converted figures stay
// deterministic.
//
// Security hardening, mirroring update-cost-data.js:
//   - HTTPS-only rate source
//   - the answer must have the documented shape, with plausible rates
const fs = require('node:fs');
const path = require('node:path');

const filePath = path.join(__dirname, '..', 'backend', 'internal', 'fx', 'fx.json');
const API = 'https://api.frankfurter.app/latest?base=USD';

async function main() {
  const url = new URL(API);
  if (url.protocol !== 'https:') throw new Error('refusing a non-HTTPS rate source');
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 30_000);
  let doc;
  try {
    const res = await fetch(url, { signal: controller.signal });
    if (!res.ok) throw new Error(`rate source answered ${res.status}`);
    doc = await res.json();
  } finally {
    clearTimeout(timer);
  }
  if (!doc || doc.base !== 'USD' || typeof doc.date !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(doc.date)) {
    throw new Error('rate source answered an unexpected shape');
  }
  const rates = { USD: 1 };
  for (const [code, rate] of Object.entries(doc.rates || {})) {
    if (!/^[A-Z]{3}$/.test(code)) throw new Error(`unexpected currency code ${code}`);
    if (!Number.isFinite(rate) || rate <= 0 || rate > 50_000) throw new Error(`implausible rate for ${code}: ${rate}`);
    rates[code] = rate;
  }
  fs.writeFileSync(filePath, `${JSON.stringify({ updated: doc.date, rates }, null, 2)}\n`);
  console.log(`fx.json refreshed: ${Object.keys(rates).length - 1} currencies at ${doc.date}`);
}

main().catch(err => {
  console.error(`update-fx-data: ${err.message}`);
  process.exit(1);
});