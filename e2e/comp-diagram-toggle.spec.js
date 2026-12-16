const { test, expect } = require('./fixtures');

// Item 65: in the Find tab, a result's detail pane carries a compensation toggle on the
// pay fact — the raw numbers or the salary-breakdown diagram, built from the deduction
// assumptions the compare dialog last remembered.

const posting = n => ({
  source: 'greenhouse', board: 'acme', external_id: String(2000 + n), id: undefined,
  position_title: `Data Engineer ${n}`, company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid',
  pay_min: 120000, pay_max: 150000, updated_at: new Date().toISOString(),
  raw_text: `Data Engineer ${n}\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes\n`,
  listing_url: `https://boards.greenhouse.io/acme/jobs/${2000 + n}`,
});
const result = postings => ({ postings, matched: postings.length, boards_searched: 1, boards_total: 1, postings_scanned: postings.length, errors: [] });

// The search backend is the real one, but the boards are the internet, so the answers are staged.
async function stageSearch(window, rows) {
  await window.evaluate(initial => {
    window.__answers = [initial];
    window.api.connectors.search = () => Promise.resolve(window.__answers.shift());
  }, rows);
}

async function openResult(window, pay) {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    localStorage.setItem('fistbump.compare.deductions', JSON.stringify({ tax_percent: 30, retirement_percent: 6 }));
  });
  await stageSearch(window, result([pay]));
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');
  await window.locator('#result-list .result-open').first().click();
  await expect(window.locator('#job-title')).toHaveText(pay.position_title);
}

test('the pay fact toggles between raw numbers and the breakdown diagram', async ({ window }) => {
  await openResult(window, posting(1));

  // raw numbers first; the diagram is built but hidden until the toggle is pressed
  const glance = window.locator('#job-glance');
  await expect(glance.locator('.glance-pay')).toContainText('$120k');
  await expect(glance.locator('.glance-comp')).toHaveCount(1);
  await expect(glance.locator('.glance-comp')).toBeHidden();

  const toggle = glance.locator('.glance-comp-toggle');
  await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-pressed', 'true');
  await expect(toggle).toHaveText('Numbers');
  await expect(glance.locator('.glance-pay-raw')).toBeHidden();
  await expect(glance.locator('.glance-comp')).toBeVisible();

  // midpoint of the $120k–$150k range is the gross; the remembered deductions draw as flows
  const block = glance.locator('.glance-comp .sankey-block');
  await expect(block).toContainText('Gross $135,000');
  await expect(block.locator('.sankey-svg')).toHaveCount(1);
  await expect(block.locator('.sk-ribbon-deduct')).toHaveCount(2); // tax and retirement
  await expect(block).toContainText('Net (est.) $86,400');

  await toggle.click();
  await expect(glance.locator('.glance-pay-raw')).toBeVisible();
  await expect(glance.locator('.glance-comp')).toBeHidden();
  await expect(toggle).toHaveText('Diagram');
});

test('no toggle when the posting lists no pay', async ({ window }) => {
  const noPay = posting(2);
  delete noPay.pay_min;
  delete noPay.pay_max;
  await openResult(window, noPay);
  await expect(window.locator('#job-glance .glance-comp-toggle')).toHaveCount(0);
  await expect(window.locator('#job-glance .glance-comp')).toHaveCount(0);
});