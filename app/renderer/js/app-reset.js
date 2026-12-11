(() => {
  const trigger = document.getElementById("app-reset");
  const reset = window.api?.app?.reset;
  if (!trigger || !reset) return;

  trigger.hidden = false;
  const dialog = document.createElement("dialog");
  dialog.className = "ask reset-dialog";
  dialog.setAttribute("aria-labelledby", "reset-title");
  dialog.setAttribute("aria-describedby", "reset-description reset-exports");
  dialog.innerHTML = `
    <form>
      <h2 id="reset-title">Reset Fistbump?</h2>
      <p id="reset-description">This permanently deletes your resumes, jobs, applications, saved searches, history, preferences, saved API credentials, connected calendars, and downloaded models from Fistbump. The app will restart with default settings.</p>
      <p id="reset-exports">Files you exported outside the app are kept.</p>
      <div class="reset-confirmation">
        <label for="reset-phrase">Type RESET to confirm.</label>
        <input id="reset-phrase" autocomplete="off" autocapitalize="off" spellcheck="false">
      </div>
      <p class="reset-status" role="status"></p>
      <div class="ask-actions">
        <button type="button" autofocus>Cancel</button>
        <button type="submit" class="danger-solid" disabled>Reset and restart</button>
      </div>
    </form>`;
  document.body.append(dialog);

  const form = dialog.querySelector("form");
  const input = dialog.querySelector("input");
  const cancel = dialog.querySelector('[type="button"]');
  const submit = dialog.querySelector('[type="submit"]');
  const status = dialog.querySelector('[role="status"]');
  let busy = false;
  const sync = () => {
    cancel.disabled = input.disabled = busy;
    submit.disabled = busy || input.value !== "RESET";
  };

  trigger.addEventListener("click", () => {
    input.value = "";
    status.textContent = "";
    sync();
    dialog.showModal();
  });
  input.addEventListener("input", sync);
  cancel.addEventListener("click", () => dialog.close());
  dialog.addEventListener("cancel", event => {
    if (busy) event.preventDefault();
  });
  dialog.addEventListener("close", () => trigger.focus());
  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (busy || input.value !== "RESET") return;
    const phrase = input.value;
    busy = true;
    sync();
    status.textContent = "Restarting Fistbump…";
    try {
      const result = await reset(phrase);
      if (result?.ok !== true) throw new Error(result?.error?.message || "Could not reset Fistbump.");
    } catch (err) {
      status.textContent = err.message || "Could not reset Fistbump.";
      busy = false;
      sync();
      input.focus();
    }
  });
})();
