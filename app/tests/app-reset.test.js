const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const run = (file, globals) => vm.runInNewContext(
  fs.readFileSync(path.join(__dirname, "../renderer/js", file), "utf8"),
  globals,
);

class Control extends EventTarget {
  focus() { this.focused = true; }
  setAttribute() {}
}

test("reset requires the exact phrase, blocks duplicate submission, and displays a retryable error", async () => {
  const trigger = new Control();
  const dialog = new Control();
  const form = new Control();
  const input = new Control();
  const cancel = new Control();
  const submit = new Control();
  const status = new Control();
  const controls = { form, input, '[type="button"]': cancel, '[type="submit"]': submit, '[role="status"]': status };
  dialog.querySelector = selector => controls[selector];
  dialog.showModal = () => { dialog.open = true; };
  dialog.close = () => {
    dialog.open = false;
    dialog.dispatchEvent(new Event("close"));
  };
  const document = {
    getElementById: () => trigger,
    createElement: () => dialog,
    body: { append() {} },
  };
  const requests = [];
  let respond;
  run("app-reset.js", {
    document,
    window: { api: { app: { reset: phrase => {
      requests.push(phrase);
      return new Promise(resolve => { respond = resolve; });
    } } } },
  });

  const send = () => form.dispatchEvent(new Event("submit", { cancelable: true }));
  const type = value => {
    input.value = value;
    input.dispatchEvent(new Event("input"));
  };

  trigger.dispatchEvent(new Event("click"));
  assert.equal(submit.disabled, true);
  type("reset");
  send();
  assert.deepEqual(requests, []);
  cancel.dispatchEvent(new Event("click"));
  assert.equal(dialog.open, false);
  assert.equal(trigger.focused, true);

  trigger.dispatchEvent(new Event("click"));
  assert.equal(input.value, "");
  type("RESET");
  assert.equal(submit.disabled, false);
  send();
  send();
  assert.deepEqual(requests, ["RESET"]);
  assert.equal(dialog.dispatchEvent(new Event("cancel", { cancelable: true })), false);
  respond({ error: { message: "Keychain locked." } });
  await new Promise(setImmediate);
  assert.equal(status.textContent, "Keychain locked.");
  assert.equal(submit.disabled, false);
  assert.equal(cancel.disabled, false);
});

test("startup clears both storage scopes before confirming the reset and opening the app", async () => {
  const steps = [];
  const retry = new Control();
  const status = new Control();
  run("reset-start.js", {
    document: { querySelector: selector => selector === "button" ? retry : status },
    localStorage: { clear: () => steps.push("local") },
    sessionStorage: { clear: () => steps.push("session") },
    window: { api: { app: { finishReset: async () => {
      steps.push("finished");
      return { ok: true };
    } } } },
    location: { replace: page => steps.push(page) },
  });
  await new Promise(setImmediate);
  assert.deepEqual(steps, ["local", "session", "finished", "index.html"]);
});
