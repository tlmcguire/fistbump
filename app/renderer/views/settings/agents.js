window.AgentSettings = {
  mount(api) {
    const form = document.getElementById("agent-connect");
    const name = document.getElementById("agent-name");
    const mode = document.getElementById("agent-mode");
    const workflowDetails = document.getElementById("agent-workflow-details");
    mode.addEventListener("change", () => { workflowDetails.hidden = mode.value !== "workflow"; });
    const list = document.getElementById("agent-connections");
    const status = document.getElementById("agent-status");
    const approvalHeader = document.getElementById("agent-approval-header");
    const approvalList = document.getElementById("agent-approvals");
    const approvalSummary = document.getElementById("agent-approval-summary");
    const refreshButton = document.getElementById("agent-approval-refresh");
    const submit = form.querySelector('[type="submit"]');
    if (!api?.agents) {
      form.hidden = approvalHeader.hidden = true;
      return () => {};
    }
    const request = window.FistBumpAPI.request;
    const inbox = document.getElementById("job-alert-inbox");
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
    const approvalActions = {import: "Add to catalog", import_and_save: "Add to catalog and save", save: "Save job", share_listing: "Share with the community", share_board: "Share company board", watch_board: "Add company board to watchlist", delete_records: "Permanently delete records"};

    const render = async () => {
      refreshApprovals();
      loadInboxSetting();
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
              el("p", {text: connection.workflow_access ? "Manage my job search" : labels[connection.mode]})),
            revoke);
        }));
      } catch (err) {
        status.textContent = err.message;
      }
    };

    const sendShare = async id => {
      const result = await request(() => api.agents.submitShare(id));
      window.Community?.rememberSubmission(result.relay);
      const subject = result.approval.action === "share_board" ? "Board" : "Listing";
      status.textContent = result.approval.relay_status === "known"
        ? `${subject} was already submitted.`
        : `${subject} sent for community review.`;
    };

    const showApproval = proposal => {
      const {el} = window.ResumeBuilder;
      const listing = proposal.listing;
      const deletion = proposal.deletion;
      const deletionRows = deletion?.jobs || (deletion?.application ? [deletion.application] : []);
      const share = proposal.action === "share_listing" || proposal.action === "share_board";
      const retry = share && proposal.decision === "approved";
      const dialog = el("dialog", {class: "ask agent-approval-dialog", "aria-label": "Review an agent proposal"});
      const message = el("p", {role: "status"});
      const close = el("button", {type: "button", autofocus: true, onclick: () => dialog.close()}, "Close");
      const decide = async decision => {
        close.disabled = approve.disabled = decline.disabled = true;
        try {
          const result = retry ? proposal : await request(() => api.agents.decide(proposal.approval_id, decision));
          dialog.close();
          if (share && result.decision === "approved") {
            status.textContent = "Sending for community review…";
            try {
              await sendShare(proposal.approval_id);
            } catch (err) {
              status.textContent = `Could not send the approved submission. ${err.message}`;
            }
          } else {
            status.textContent = result.decision === "declined" ? "Proposal declined."
              : deletion ? "Selected records deleted." : result.job_id ? "Job saved." : result.action === "watch_board" ? "Board added to your watchlist." : "Listing added to your catalog.";
          }
          if (result.action === "watch_board" && result.decision === "approved") window.dispatchEvent(new Event("fistbump:watchlist"));
          if (result.job_id || (deletion && result.decision === "approved")) window.dispatchEvent(new CustomEvent("fistbump:jobs", {detail: {}}));
          if (deletion && result.decision === "approved") window.dispatchEvent(new CustomEvent("fistbump:applications", {detail: {}}));
          await refreshApprovals();
        } catch (err) {
          message.textContent = err.message;
        } finally {
          close.disabled = approve.disabled = decline.disabled = false;
        }
      };
      const approve = el("button", {type: "button", class: "primary", onclick: () => decide("approve")}, retry ? "Retry submission" : share ? "Approve and send" : deletion ? "Permanently delete" : "Approve");
      const decline = el("button", {type: "button", onclick: () => decide("decline")}, "Decline");
      const facts = [
        ["Company", listing.company_name], [listing.board && !listing.external_id ? "Company board" : "Position", listing.position_title], ["Listing URL", listing.listing_url],
        ["Collection", listing.collection_name], ["Employer application", listing.apply_url], ["Company URL", listing.company_url],
        ["Source", listing.discovery_source || listing.source], ["Board", listing.board],
        ["Location", listing.location], ["Work mode", listing.work_mode], ["Closing date", listing.close_date],
      ].filter(([, value]) => value);
      dialog.append(
        el("h2", {text: approvalActions[proposal.action]}),
        el("p", {text: proposal.connection_name}),
        share ? el("p", {text: proposal.action === "share_board"
          ? "The community relay checks the public company board before sending it for review."
          : "The community review queue receives this public link and job details. Posting text stays private."}) : null,
        deletion ? el("p", {text: deletion.application
          ? "This removes the Tracker record. The saved job stays in Fistbump."
          : "This permanently deletes these jobs and any linked applications listed below."}) : null,
        deletion ? el("ul", {}, deletionRows.map(row => el("li", {text: [
          row.position_title, row.company_name, row.application_id ? `Application #${row.application_id}` : "",
        ].filter(Boolean).join(" · ")}))) : el("dl", {}, facts.flatMap(([label, value]) => [el("dt", {text: label}), el("dd", {text: value})])),
        listing.raw_text ? el("details", {}, el("summary", {text: "Listing text"}), el("p", {text: listing.raw_text})) : null,
        message, el("div", {class: "ask-actions"}, close, retry ? null : decline, approve),
      );
      dialog.addEventListener("cancel", event => { if (close.disabled) event.preventDefault(); });
      dialog.addEventListener("close", () => dialog.remove(), {once: true});
      document.body.append(dialog);
      dialog.showModal();
    };

    let approvalLoad = 0;
    const refreshApprovals = async () => {
      const latest = ++approvalLoad;
      refreshButton.disabled = true;
      try {
        const proposals = await request(() => api.agents.approvals());
        if (latest !== approvalLoad) return;
        const {el} = window.ResumeBuilder;
        approvalSummary.textContent = proposals.length ? "Review what the agent proposes to change." : "No pending proposals.";
        approvalList.replaceChildren(...proposals.map(proposal => el("div", {class: "setting"},
          el("div", {class: "setting-text"},
            el("span", {class: "setting-label", text: proposal.deletion ? approvalActions[proposal.action] : proposal.listing.position_title}),
            el("p", {text: [proposal.listing.company_name, proposal.connection_name, approvalActions[proposal.action]].join(" · ")})),
          el("button", {type: "button", onclick: () => showApproval(proposal)}, proposal.decision === "approved" ? "Retry submission" : "Review"))));
      } catch (err) {
        if (latest === approvalLoad) approvalSummary.textContent = err.message;
      } finally {
        if (latest === approvalLoad) refreshButton.disabled = false;
      }
    };
    refreshButton.addEventListener("click", refreshApprovals);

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
        const workflowAccess = mode.value === "workflow";
        const connection = await request(() => api.agents.create({
          name: name.value, mode: workflowAccess ? "automate" : mode.value, workflow_access: workflowAccess,
        }));
        form.reset();
        workflowDetails.hidden = true;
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
