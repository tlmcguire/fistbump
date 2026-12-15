const { test, expect } = require('./fixtures');

// Item 32: native Anthropic and Gemini providers. Settings grows a provider picker; the
// backend then speaks each provider's own API (Anthropic Messages, Gemini generateContent)
// instead of the OpenAI shape. The e2e points the provider at a mock endpoint on loopback
// and checks the whole path: picker, save, status, test-connection, and the exact request
// shape the native adapter sent.

async function openSettings(window) {
  await window.locator('#tab-settings').click();
  await expect(window.locator('#settings-pane')).toBeVisible();
  // Settings shows one category at a time; the search filter brings the AI section forward.
  await window.locator('#settings-search').fill('remote provider');
  await expect(window.locator('#ai-provider')).toBeVisible();
}

test('anthropic: picker, save, and a native Messages-API connection', async ({ window }) => {
  const mock = await window.evaluate(() => window.api.ai.mockProvider('anthropic'));

  await openSettings(window);
  await window.locator('#ai-provider').selectOption('anthropic');
  // The hint names the real Anthropic address and model shape; an empty address is filled in.
  await expect(window.locator('#ai-provider-hint')).toContainText('api.anthropic.com/v1');
  await expect(window.locator('#ai-base-url')).toHaveValue('https://api.anthropic.com/v1');

  await window.locator('#ai-base-url').fill(mock.base_url);
  await window.locator('#ai-model').fill('claude-test');
  await window.locator('#ai-key').fill('sk-e2e-mock-key');
  await window.locator('#ai-save-remote').click();
  await expect(window.locator('#ai-status')).toContainText(/saved/i);

  const st = await window.evaluate(() => window.api.ai.status());
  expect(st.remote.provider).toBe('anthropic');
  expect(st.remote.configured).toBe(true);

  const r = await window.evaluate(() => window.api.ai.test('remote'));
  expect(r.ok).toBe(true);

  // The adapter spoke the Messages API: key in a header, system text lifted out of the messages.
  const reqs = await window.evaluate(() => window.api.ai.mockRequests('anthropic'));
  expect(reqs.length).toBeGreaterThanOrEqual(1);
  const last = reqs[reqs.length - 1];
  expect(last.path).toBe('/v1/messages');
  expect(last['x-api-key']).toBe('sk-e2e-mock-key');
  expect(last['anthropic-version']).toBeTruthy();
  expect(last.body.model).toBe('claude-test');
  expect(typeof last.body.system).toBe('string');
  expect(last.body.messages).toHaveLength(1);
  expect(last.body.messages[0].role).toBe('user');
});

test('gemini: picker, save, and a native generateContent connection', async ({ window }) => {
  const mock = await window.evaluate(() => window.api.ai.mockProvider('gemini'));

  await openSettings(window);
  await window.locator('#ai-provider').selectOption('gemini');
  await expect(window.locator('#ai-provider-hint')).toContainText('generativelanguage.googleapis.com/v1beta');

  await window.locator('#ai-base-url').fill(mock.base_url);
  await window.locator('#ai-model').fill('gemini-test');
  await window.locator('#ai-key').fill('sk-e2e-mock-key');
  await window.locator('#ai-save-remote').click();
  await expect(window.locator('#ai-status')).toContainText(/saved/i);

  const st = await window.evaluate(() => window.api.ai.status());
  expect(st.remote.provider).toBe('gemini');
  expect(st.remote.configured).toBe(true);

  const r = await window.evaluate(() => window.api.ai.test('remote'));
  expect(r.ok).toBe(true);

  // The adapter spoke generateContent: model in the path, key in a header, system as an instruction.
  const reqs = await window.evaluate(() => window.api.ai.mockRequests('gemini'));
  expect(reqs.length).toBeGreaterThanOrEqual(1);
  const last = reqs[reqs.length - 1];
  expect(last.path).toMatch(/^\/v1beta\/models\/gemini-test:generateContent$/);
  expect(last['x-goog-api-key']).toBe('sk-e2e-mock-key');
  expect(last.body.systemInstruction.parts[0].text).toBeTruthy();
  expect(last.body.contents.map(c => c.role)).toEqual(['user']);
});