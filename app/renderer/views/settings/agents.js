window.AgentSettings = {
  mount(api) {
    const form = document.getElementById("agent-connect");
    const name = document.getElementById("agent-name");
    const mode = document.getElementById("agent-mode");
    const list = document.getElementById("agent-connections");
    const status = document.getElementById("agent-status");
    const activity = document.getElementById("settings-agent-activity");
    activity.disabled = !api?.agents?.activity;
    const submit = form.querySelector('[type="submit"]');
    if (!api?.agents) {
      form.hidden = true;
      document.getElementById("settings-open-approvals").disabled = true;
      return () => {};
    }
    const request = window.FistBumpAPI.request;
    document.getElementById("settings-open-approvals").addEventListener("click", () => window.AgentApprovals.open());
    const inbox = document.getElementById("job-alert-inbox");
    activity.addEventListener("click", async () => {
      const {el} = window.ResumeBuilder;
      const status = el("p", {role: "status", text: "Loading activity…"});
      const list = el("ul", {class: "approval-rows"});
      const close = el("button", {type: "button", onclick: () => dialog.close()}, "Close");
      const dialog = el("dialog", {class: "ask approval-inbox", "aria-label": "Agent activity"},
        el("h2", {text: "Agent activity"}), status, list, el("div", {class: "ask-actions"}, close));
      dialog.addEventListener("close", () => dialog.remove(), {once: true});
      document.body.append(dialog);
      dialog.showModal();
      try {
        const rows = await request(() => api.agents.activity());
        status.textContent = rows.length ? "" : "No agent activity yet.";
        list.replaceChildren(...rows.map(row => {
          const action = row.action.replace(" /v1/agent/", " ").replace("{id}", row.target_id ? `#${row.target_id}` : "").replaceAll("/", " · ");
          return el("li", {class: "approval-row"}, el("div", {}, el("strong", {text: row.connection_name}),
            el("p", {text: action})), el("div", {}, el("strong", {text: row.outcome}),
            el("p", {text: new Date(row.occurred_at).toLocaleString()})));
        }));
      } catch (error) {
        status.textContent = error.message;
      }
    });
    const loadInboxSetting = async () => {
      try {
        const settings = await request(() => api.settings.get());
        inbox.checked = settings["discovery.alert_inbox"] === "on";
        inbox.disabled = false;
      } catch (error) {
        status.textContent = error.message;
      }
    };
    inbox.addEventListener("change", async () => {
      const enabled = inbox.checked;
      inbox.disabled = true;
      try {
        await request(() => api.settings.put({"discovery.alert_inbox": enabled ? "on" : "off"}));
      } catch (error) {
        inbox.checked = !enabled;
        status.textContent = error.message;
      } finally {
        inbox.disabled = false;
      }
    });
    const labels = {search: "Search only", review: "Review first", automate: "Search, import, and save"};


    const capabilities = {
      jobs: ["Manage saved jobs", "Read, add, update, archive, or move saved jobs to Trash."],
      saved_searches: ["Manage saved searches and alerts", "Read, run, or change saved searches and read or dismiss alert links."],
      schedules: ["Manage search schedules", "Change schedules and read their results. Resume fit requires a separate permission."],
      fit: ["Check resume fit", "Compare jobs with your resume and see matched skills and supporting experience references."],
      semantic_search: ["Semantic search", "Search listings with a local semantic similarity signal. Read-only; needs an embedding model."],
      resume_read: ["Read resume", "Read your master resume, saved versions, contact details, and previews."],
      resume_edit: ["Edit resume", "Import and change your master resume and its saved versions."],
      tailor: ["Tailor resumes", "Read and change revisions and tailored resumes, including resume text."],
      drafts: ["Prepare applications", "Read and write application drafts, which may include details from your resume."],
      tracker: ["Manage Tracker", "Read and update applications, notes, follow-ups, and statuses."],
      calendar: ["Manage calendar", "Read and change local calendar events."],
      export: ["Export private files", "Get copies of resumes, applications, or calendar files."],
      delete_review: ["Request record deletion", "Propose permanent deletion of jobs or applications for your review."],
    };
    const scopeFields = selected => {
      const {el} = window.ResumeBuilder;
      const fields = el("fieldset", {class: "agent-scopes"},
        el("legend", {class: "visually-hidden", text: "Additional permissions"}));
      const inputs = Object.entries(capabilities).map(([value, [label, note]]) => {
        const input = el("input", {type: "checkbox", value, checked: selected.includes(value), "aria-label": label});
        fields.append(el("label", {class: "agent-scope-option"}, input,
          el("span", {}, el("strong", {text: label}), el("small", {text: note}))));
        return input;
      });
      return {fields, selected: () => inputs.filter(input => input.checked).map(input => input.value)};
    };
    const createScopes = scopeFields([]);
    document.getElementById("agent-scope-fields").append(createScopes.fields);

    const editScopes = (connection, trigger) => {
      const {el} = window.ResumeBuilder;
      const editor = scopeFields(connection.scopes || []);
      const message = el("p", {role: "status"});
      const save = el("button", {type: "submit", class: "primary"}, "Save permissions");
      const cancel = el("button", {type: "button", onclick: () => dialog.close()}, "Cancel");
      const form = el("form", {},
        el("h2", {text: `Permissions for ${connection.name}`}),
        el("p", {text: `Job source access · ${labels[connection.mode]}`}),
        editor.fields, message, el("div", {class: "ask-actions"}, cancel, save));
      const dialog = el("dialog", {class: "ask agent-permissions-dialog", "aria-label": "Edit agent permissions"}, form);
      dialog.addEventListener("close", () => {
        dialog.remove();
        trigger.focus();
      }, {once: true});
      dialog.addEventListener("cancel", event => {
        if (save.disabled) event.preventDefault();
      });
      form.addEventListener("submit", async event => {
        event.preventDefault();
        if (save.disabled) return;
        const scopes = editor.selected();
        save.disabled = cancel.disabled = editor.fields.disabled = true;
        try {
          await request(() => api.agents.updateScopes(connection.id, scopes));
          dialog.close();
          status.textContent = "Permissions saved.";
          await render({focusConnection: connection.id});
          window.AgentApprovals.refresh?.();
        } catch (error) {
          message.textContent = error.message;
          save.disabled = cancel.disabled = editor.fields.disabled = false;
        }
      });
      document.body.append(dialog);
      dialog.showModal();
    };

    const render = async ({focusConnection} = {}) => {
      loadInboxSetting();
      try {
        const connections = await request(() => api.agents.list());
        const {el} = window.ResumeBuilder;
        list.replaceChildren(...connections.map(connection => {
          const revoke = el("button", {type: "button"}, "Revoke");
          const edit = el("button", {type: "button", "aria-label": `Edit permissions for ${connection.name}`,
            "data-agent-edit": connection.id, onclick: () => editScopes(connection, edit)}, "Edit permissions");
          const granted = (connection.scopes || []).map(scope => capabilities[scope]?.[0]).filter(Boolean);
          revoke.addEventListener("click", async () => {
            revoke.disabled = true;
            try {
              await request(() => api.agents.revoke(connection.id));
              await render();
              window.AgentApprovals.refresh();
              status.textContent = "Connection revoked.";
            } catch (err) {
              status.textContent = err.message;
              revoke.disabled = false;
            }
          });
          return el("div", {class: "setting"},
            el("div", {class: "setting-text"},
              el("span", {class: "setting-label", text: connection.name}),
              el("p", {text: labels[connection.mode]}),
              granted.length ? el("p", {text: granted.join(" · ")}) : null,
              el("p", {text: connection.last_used_at
                ? `Last used ${new Date(connection.last_used_at).toLocaleString()}`
                : "Waiting for the first authenticated request."})),
            el("div", {class: "setting-actions"}, edit, revoke));
        }));
        if (focusConnection) list.querySelector(`[data-agent-edit="${focusConnection}"]`)?.focus();
      } catch (err) {
        status.textContent = err.message;
      }
    };

    const showSetup = (setup, token) => {
      const {el} = window.ResumeBuilder;
      const env = {FISTBUMP_AGENT_TOKEN: token};
      const configs = {
        opencode: {
          value: {mcp: {fistbump: {
            type: "local", command: [setup.command, ...setup.args], environment: env,
          }}},
          instructions: "Add the fistbump entry under mcp in your OpenCode settings.",
        },
        claude: {
          value: {mcpServers: {fistbump: {command: setup.command, args: setup.args, env}}},
          instructions: "Add the fistbump entry under mcpServers in Claude Desktop’s configuration, then restart Claude Desktop. For Indeed search, also enable Indeed in Claude’s Connectors menu.",
        },
      };
      const dialog = el("dialog", {class: "ask", "aria-label": "Agent connection details"});
      const client = el("select", {"aria-label": "Agent client"},
        el("option", {value: "opencode", text: "OpenCode"}),
        el("option", {value: "claude", text: "Claude Desktop"}));
      const instructions = el("p");
      const text = el("textarea", {readonly: true, rows: 10, spellcheck: false, "aria-label": "MCP configuration"});
      text.style.width = "100%";
      const renderConfig = () => {
        const config = configs[client.value];
        instructions.textContent = config.instructions;
        text.value = JSON.stringify(config.value, null, 2);
      };
      client.addEventListener("change", renderConfig);
      renderConfig();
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
        el("label", {}, "Agent client ", client), instructions,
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
        const connection = await request(() => api.agents.create({
          name: name.value, mode: mode.value, scopes: createScopes.selected(),
        }));
        form.reset();
        document.getElementById("agent-permissions").open = false;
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
