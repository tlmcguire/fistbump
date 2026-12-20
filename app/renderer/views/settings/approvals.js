// The review queue is available from any view. Connection setup remains in Settings.
window.AgentApprovals = {
  mount(api) {
    if (!api?.agents?.approvals) return;
    const {el} = window.DomHelpers;
    const request = window.FistBumpAPI.request;
    const badgeButton = document.getElementById("nav-approvals");
    const count = document.getElementById("nav-approval-count");
    const summary = el("p", {role: "status"});
    const status = el("p", {role: "status"});
    const list = el("ul", {class: "approval-rows"});
    const closeInbox = el("button", {type: "button", autofocus: true, onclick: () => inbox.close()}, "Close");
    const refreshButton = el("button", {type: "button", onclick: () => refreshApprovals()}, "Refresh");
    const inbox = el("dialog", {class: "ask approval-inbox", "aria-labelledby": "approval-inbox-title"},
      el("h2", {id: "approval-inbox-title", text: "Agent approvals"}), summary, list, status,
      el("div", {class: "ask-actions"}, refreshButton, closeInbox));
    document.body.append(inbox);
    badgeButton.hidden = false;

    const approvalActions = {import: "Add to catalog", import_and_save: "Add to catalog and save", save: "Save job", share_listing: "Share with the community", share_board: "Share company board", watch_board: "Add company board to watchlist", delete_records: "Permanently delete records"};

    const sendShare = async id => {
      const result = await request(() => api.agents.submitShare(id));
      window.Community?.rememberSubmission(result.relay);
      const subject = result.approval.action === "share_board" ? "Board" : "Listing";
      status.textContent = result.approval.relay_status === "known"
        ? `${subject} was already submitted.`
        : `${subject} sent for community review.`;
    };

    const listingFacts = listing => [
      ["Company", listing.company_name], [listing.board && !listing.external_id ? "Company board" : "Position", listing.position_title], ["Listing URL", listing.listing_url],
      ["Collection", listing.collection_name], ["Employer application", listing.apply_url], ["Company URL", listing.company_url],
      ["Source", listing.discovery_source || listing.source], ["Board", listing.board],
      ["Location", listing.location], ["Work mode", listing.work_mode], ["Closing date", listing.close_date],
    ].filter(([, value]) => value);
    const listingDetails = listing => el("dl", {}, listingFacts(listing).flatMap(([label, value]) =>
      [el("dt", {text: label}), el("dd", {text: value})]));
    const sourceText = listing => listing.raw_text ? el("details", {},
      el("summary", {text: "Listing text"}), el("p", {text: listing.raw_text})) : null;

    const showApproval = (proposal, trigger) => {
      const {el} = window.DomHelpers;
      const listing = proposal.listing || {};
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
      dialog.append(
        el("h2", {text: approvalActions[proposal.action]}),
        el("p", {text: [proposal.connection_name, proposal.expires_at ? `Expires ${new Date(proposal.expires_at).toLocaleString()}` : ""].filter(Boolean).join(" · ")}),
        share ? el("p", {text: proposal.action === "share_board"
          ? "The community relay checks the public company board before sending it for review."
          : "The community review queue receives this public link and job details. Posting text stays private."}) : null,
        deletion ? el("p", {text: deletion.application
          ? "This removes the Tracker record. The saved job stays in Fistbump."
          : "This permanently deletes these jobs and any linked applications listed below."}) : null,
        deletion ? el("ul", {}, deletionRows.map(row => el("li", {text: [
          row.position_title, row.company_name, row.application_id ? `Application #${row.application_id}` : "",
        ].filter(Boolean).join(" · ")}))) : listingDetails(listing),
        sourceText(listing),
        message, el("div", {class: "ask-actions"}, close, retry ? null : decline, approve),
      );
      dialog.addEventListener("cancel", event => { if (close.disabled) event.preventDefault(); });
      dialog.addEventListener("close", () => {
        dialog.remove();
        if (trigger.isConnected) trigger.focus();
        else closeInbox.focus();
      }, {once: true});
      document.body.append(dialog);
      dialog.showModal();
    };

    const showBatch = (proposals, trigger) => {
      let working = false;
      const feedback = el("p", {role: "status"});
      const rows = proposals.map(proposal => {
        const listing = proposal.listing;
        const label = `${listing.position_title} · ${listing.company_name}`;
        const checkbox = el("input", {type: "checkbox", "aria-label": `Select ${label}`});
        const result = el("span", {class: "hint"});
        return {
          proposal, checkbox, result,
          element: el("li", {class: "approval-batch-item"},
            el("label", {}, checkbox, el("strong", {text: label})),
            el("span", {class: "hint", text: approvalActions[proposal.action]}), result,
            el("details", {}, el("summary", {text: "Review details"}), listingDetails(listing), sourceText(listing))),
        };
      });
      const sync = () => {
        const selected = rows.filter(row => !row.done && row.checkbox.checked).length;
        approve.disabled = decline.disabled = working || selected === 0;
        selectAll.disabled = working || rows.every(row => row.done);
        close.disabled = working;
        rows.forEach(row => { row.checkbox.disabled = working || Boolean(row.done); });
        approve.textContent = selected ? `Approve ${selected}` : "Approve selected";
        decline.textContent = selected ? `Decline ${selected}` : "Decline selected";
      };
      const decide = async decision => {
        if (working) return;
        const selected = rows.filter(row => !row.done && row.checkbox.checked);
        if (!selected.length) return;
        working = true;
        sync();
        let completed = 0;
        let jobsChanged = false;
        for (const row of selected) {
          try {
            const result = await request(() => api.agents.decide(row.proposal.approval_id, decision));
            row.done = true;
            row.checkbox.checked = false;
            row.result.textContent = result.decision === "declined" ? "Declined" : result.job_id ? "Added and saved" : "Added to catalog";
            jobsChanged ||= Boolean(result.job_id);
            completed++;
          } catch (error) {
            row.result.textContent = error.message;
          }
        }
        feedback.textContent = completed === selected.length
          ? `${completed} ${decision === "approve" ? "approved" : "declined"}.`
          : `${completed} of ${selected.length} completed. Review the results below each job.`;
        if (jobsChanged) window.dispatchEvent(new CustomEvent("fistbump:jobs", {detail: {}}));
        working = false;
        sync();
        await refreshApprovals();
      };
      const approve = el("button", {type: "button", class: "primary", onclick: () => decide("approve")});
      const decline = el("button", {type: "button", onclick: () => decide("decline")});
      const close = el("button", {type: "button", autofocus: true, onclick: () => dialog.close()}, "Close");
      const selectAll = el("button", {type: "button", onclick: () => {
        const undecided = rows.filter(row => !row.done);
        const selected = undecided.some(row => !row.checkbox.checked);
        undecided.forEach(row => { row.checkbox.checked = selected; });
        sync();
      }}, "Select or clear all");
      const dialog = el("dialog", {class: "ask approval-inbox approval-batch-dialog", "aria-label": "Review job imports"},
        el("h2", {text: "Review job imports"}),
        el("p", {text: `${proposals[0].connection_name} · ${proposals.length} awaiting review`}),
        selectAll, el("ul", {class: "approval-rows"}, rows.map(row => row.element)),
        feedback, el("div", {class: "ask-actions"}, close, decline, approve));
      rows.forEach(row => row.checkbox.addEventListener("change", sync));
      dialog.addEventListener("cancel", event => { if (working) event.preventDefault(); });
      dialog.addEventListener("close", () => {
        dialog.remove();
        if (trigger.isConnected) trigger.focus();
        else closeInbox.focus();
      }, {once: true});
      sync();
      document.body.append(dialog);
      dialog.showModal();
    };

    let revision = 0;
    let previousKey;
    let pendingCount = 0;
    const refreshApprovals = async () => {
      const current = ++revision;
      refreshButton.disabled = true;
      try {
        const countOnly = !inbox.open && api.agents.approvalCount;
        const response = await request(() => countOnly ? api.agents.approvalCount() : api.agents.approvals());
        if (current !== revision) return;
        const updatedCount = countOnly ? response.count : response.length;
        if (updatedCount !== pendingCount) {
          const increased = updatedCount > pendingCount;
          pendingCount = updatedCount;
          const label = pendingCount === 1 ? "1 proposal to review" : `${pendingCount} proposals to review`;
          count.textContent = pendingCount > 99 ? "99+" : pendingCount;
          count.hidden = !pendingCount;
          badgeButton.setAttribute("aria-label", pendingCount ? `Agent approvals, ${label}` : "Agent approvals");
          window.dispatchEvent(new Event("fistbump:approvals"));
          if (increased && window.Prefs.get("notifyAgentApprovals")) {
            if (window.Desktop?.notifyKind) window.Desktop.notifyKind("agent-approvals", "Fistbump agent approvals", label);
            else window.api?.desktop?.notify?.("Fistbump agent approvals", label)?.catch(() => {});
          }
        }
        if (countOnly) return;
        const proposals = response;
        summary.textContent = pendingCount ? (pendingCount === 1 ? "1 proposal to review" : `${pendingCount} proposals to review`) : "No proposals waiting for review.";
        // Preserve focus when a background refresh returns the same proposals.
        const key = JSON.stringify(proposals.map(({approval_id, decision}) => [approval_id, decision]));
        if (key === previousKey) return;
        previousKey = key;
        const focused = document.activeElement?.dataset.approvalId;
        const groups = new Map();
        for (const proposal of proposals) {
          const id = proposal.batch_id ? `batch-${proposal.batch_id}` : String(proposal.approval_id);
          if (!groups.has(id)) groups.set(id, []);
          groups.get(id).push(proposal);
        }
        list.replaceChildren(...Array.from(groups, ([id, group]) => {
          const [proposal] = group;
          const listing = proposal.listing || {};
          const action = approvalActions[proposal.action];
          const isBatch = Boolean(proposal.batch_id);
          const button = el("button", {type: "button", "data-approval-id": id,
            onclick: () => isBatch ? showBatch(group, button) : showApproval(proposal, button)},
          isBatch ? "Review group" : proposal.decision === "approved" ? "Retry submission" : "Review");
          const title = isBatch ? `${group.length} ${group.length === 1 ? "job" : "jobs"} to review` : listing.position_title || action;
          const detail = isBatch ? proposal.connection_name : [listing.company_name, proposal.connection_name, listing.position_title && action].filter(Boolean).join(" · ");
          return el("li", {class: "approval-row"},
            el("div", {}, el("strong", {text: title}), el("p", {text: detail})), button);
        }));
        if (focused) {
          const button = [...list.querySelectorAll("button")].find(button => button.dataset.approvalId === focused);
          (button || closeInbox).focus();
        }
      } catch (error) {
        if (current === revision) summary.textContent = `Could not refresh approvals. ${error.message}`;
      } finally {
        if (current === revision) refreshButton.disabled = false;
      }
    };
    let returnFocus;
    const open = () => {
      if (inbox.open) return;
      returnFocus = document.activeElement;
      status.textContent = "";
      summary.textContent = "Checking for proposals…";
      inbox.showModal();
      refreshApprovals();
    };
    inbox.addEventListener("close", () => {
      revision++;
      refreshButton.disabled = false;
      previousKey = undefined;
      list.replaceChildren();
      if (returnFocus?.isConnected) returnFocus.focus();
      else badgeButton.focus();
    });
    badgeButton.addEventListener("click", open);
    window.addEventListener("focus", refreshApprovals);
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) refreshApprovals();
    });
    setInterval(() => {
      if ((!document.hidden || window.Prefs.get("notifyAgentApprovals")) && !refreshButton.disabled) refreshApprovals();
    }, 15_000);
    Object.assign(this, {open, refresh: refreshApprovals, count: () => pendingCount});
    refreshApprovals();
  },
};
