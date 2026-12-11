window.AgentSettings = {
  mount(api) {
    const form = document.getElementById("agent-connect");
    const name = document.getElementById("agent-name");
    const mode = document.getElementById("agent-mode");
    const list = document.getElementById("agent-connections");
    const status = document.getElementById("agent-status");
    const submit = form.querySelector('[type="submit"]');
    if (!api?.agents) {
      form.hidden = true;
      return () => {};
    }
    const request = window.FistBumpAPI.request;

    const render = async () => {
      try {
        const connections = await request(() => api.agents.list());
        const {el} = window.ResumeBuilder;
        list.replaceChildren(...connections.map(connection => {
          const revoke = el("button", {type: "button"}, "Revoke");
          revoke.addEventListener("click", async () => {
            revoke.disabled = true;
            try {
              await request(() => api.agents.revoke(connection.id));
              await render();
              status.textContent = "Connection revoked.";
            } catch (err) {
              status.textContent = err.message;
              revoke.disabled = false;
            }
          });
          return el("div", {class: "setting"},
            el("div", {class: "setting-text"},
              el("span", {class: "setting-label", text: connection.name}),
              el("p", {text: connection.mode === "automate" ? "Search, import, and save" : "Search only"})),
            revoke);
        }));
      } catch (err) {
        status.textContent = err.message;
      }
    };

    const showSetup = (setup, token) => {
      const {el} = window.ResumeBuilder;
      const localConfig = {
        mcp: {fistbump: {
          type: "local",
          command: [setup.command, ...setup.args],
          environment: {FISTBUMP_AGENT_TOKEN: token},
        }},
      };
      const dialog = el("dialog", {class: "ask", "aria-label": "Agent connection details"});
      const text = el("textarea", {readonly: true, rows: 10, spellcheck: false, "aria-label": "OpenCode MCP config"});
      text.value = JSON.stringify(localConfig, null, 2);
      text.style.width = "100%";
      const copied = el("p", {role: "status"});
      const copy = el("button", {type: "button", onclick: async () => {
        try {
          await navigator.clipboard.writeText(text.value);
          copied.textContent = "Configuration copied.";
        } catch {
          text.focus();
          text.select();
          copied.textContent = "Copy the selected configuration.";
        }
      }}, "Copy configuration");
      const done = el("button", {type: "button", onclick: () => dialog.close()}, "Done");
      dialog.append(
        el("h2", {text: "Connect your agent"}),
        el("p", {text: "Add this MCP entry to OpenCode. For another client, use the first command item as the executable, the remaining items as arguments, and the same environment variable."}),
        el("p", {text: "This token is shown once. Keep it in your agent’s local configuration."}),
        text, copied, el("div", {class: "ask-actions"}, copy, done),
      );
      dialog.addEventListener("close", () => {
        text.value = "";
        dialog.remove();
        submit.focus();
      }, {once: true});
      document.body.append(dialog);
      dialog.showModal();
    };

    form.addEventListener("submit", async event => {
      event.preventDefault();
      submit.disabled = true;
      status.textContent = "";
      try {
        const setup = await request(() => api.agents.setup());
        const connection = await request(() => api.agents.create({name: name.value, mode: mode.value}));
        form.reset();
        showSetup(setup, connection.token);
        await render();
      } catch (err) {
        status.textContent = err.message;
      } finally {
        submit.disabled = false;
      }
    });
    return render;
  },
};
