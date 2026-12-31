// Saved answers (item 54): reusable answers to common application questions. Editing the wording saves a new
// version and keeps the old ones. A Q&A draft whose question matches a saved answer starts from that answer.
window.Answers = (() => {
  const api = () => window.FistBumpAPI;
  const el = (tag, props = {}, ...kids) => {
    const node = document.createElement(tag);
    for (const [k, v] of Object.entries(props)) {
      if (k === "text") node.textContent = v;
      else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
      else if (v === true) node.setAttribute(k, "");
      else if (v !== false && v != null) node.setAttribute(k, v);
    }
    node.append(...kids.flat().filter(Boolean));
    return node;
  };
  const splitTags = text => text.split(",").map(t => t.trim()).filter(Boolean);
  const when = iso => { try { return new Date(iso).toLocaleDateString(window.I18n?.locale?.() || undefined, {dateStyle: "medium"}); } catch { return ""; } };

  const mount = host => {
    const status = el("p", {class: "setting-status", role: "status"});
    const say = (text, bad = false) => { status.textContent = text; status.classList.toggle("is-error", bad); };
    const list = el("div", {class: "answers-list"});

    const form = (initial, submitLabel, onSubmit, onCancel) => {
      const question = el("input", {type: "text", maxlength: "300", "aria-label": "Question", placeholder: "Question, for example: Do you need visa sponsorship?"});
      const tags = el("input", {type: "text", "aria-label": "Tags", placeholder: "Tags, separated by commas (visa, availability)"});
      const body = el("textarea", {rows: "4", "aria-label": "Answer", placeholder: "Your answer"});
      question.value = initial.question || "";
      tags.value = (initial.tags || []).join(", ");
      body.value = initial.body || "";
      const save = el("button", {type: "button", class: "primary", text: submitLabel, onclick: async () => {
        try { await onSubmit({question: question.value, tags: splitTags(tags.value), body: body.value}); }
        catch (error) { say(error.message, true); }
      }});
      return el("div", {class: "answers-form"}, question, tags, body,
        el("div", {class: "answers-actions"}, save, onCancel ? el("button", {type: "button", class: "quiet", text: "Cancel", onclick: onCancel}) : null));
    };

    const card = a => {
      const view = el("div", {class: "answers-card"});
      const draw = (full = a) => {
        const history = el("details", {class: "answers-history"}, el("summary", {text: `History (${full.version} ${full.version === 1 ? "version" : "versions"})`}));
        history.addEventListener("toggle", async () => {
          if (!history.open || history.dataset.loaded) return;
          history.dataset.loaded = "1";
          try {
            const detail = await api().answers.get(a.id);
            history.append(el("ul", {class: "answers-versions"}, detail.versions.map(v => el("li", {},
              el("span", {class: "answers-vmeta", text: `v${v.version} · ${when(v.created_at)}`}),
              el("span", {class: "answers-vbody", text: v.body}),
              v.version === detail.version ? null : el("button", {type: "button", class: "quiet", text: "Restore", onclick: () => edit(detail, v.body)})))));
          } catch (error) { say(error.message, true); }
        });
        let armed = false;
        const del = el("button", {type: "button", class: "quiet", text: "Delete", onclick: async () => {
          if (!armed) { armed = true; del.textContent = "Confirm delete"; return; }
          try { await api().answers.delete(a.id); await load(); } catch (error) { say(error.message, true); armed = false; del.textContent = "Delete"; }
        }});
        view.replaceChildren(
          el("strong", {text: full.question}),
          full.tags.length ? el("p", {class: "answers-tags"}, full.tags.map(t => el("span", {class: "answers-tag", text: t}))) : null,
          el("p", {class: "answers-body", text: full.body}),
          el("div", {class: "answers-actions"}, el("button", {type: "button", text: "Edit", onclick: () => edit(full)}), del),
          history);
      };
      const edit = (full, restoreBody) => {
        view.replaceChildren(form({...full, body: restoreBody ?? full.body}, "Save as new version", async values => {
          const saved = await api().answers.update(a.id, values);
          say(saved.version > full.version ? `Saved as version ${saved.version}. The earlier wording is kept in History.` : "Saved.");
          await load();
        }, () => draw(full)));
      };
      draw();
      return view;
    };

    const adding = el("div", {class: "answers-add"});
    const openAdd = () => {
      adding.replaceChildren(form({}, "Save answer", async values => {
        await api().answers.create(values);
        adding.replaceChildren();
        say("Saved. Draft answers that ask a matching question will start from it.");
        await load();
      }, () => adding.replaceChildren()));
      adding.querySelector("input")?.focus();
    };

    const load = async () => {
      try {
        const answers = await api().answers.list();
        list.replaceChildren(...(answers.length
          ? answers.map(card)
          : [el("p", {class: "hint", text: "No saved answers yet. Add the ones you write again and again: why this company, visa status, availability."})]));
      } catch (error) { say(error.message, true); }
    };

    host.replaceChildren(
      el("div", {class: "setting"}, el("div", {class: "setting-text"},
        el("span", {class: "setting-label", text: "Answers to common questions"}),
        el("p", {text: "Write an answer once. When a draft asks a matching question, it starts from your saved wording. Edits are kept as versions, and answers are included in your backup."})),
        el("button", {type: "button", id: "answers-add", text: "Add answer", onclick: openAdd})),
      adding, list, status);
    load();
  };

  let started = false;
  const start = async () => {
    if (started) return;
    started = true;
    //the e2e harness installs window.api a moment after the page scripts run
    for (let i = 0; i < 100 && !(window.api?.answers && window.FistBumpAPI?.answers); i++) await new Promise(r => setTimeout(r, 50));
    const host = document.getElementById("answers-settings");
    if (host && window.FistBumpAPI?.answers) mount(host);
  };
  window.addEventListener("DOMContentLoaded", start);
  if (document.readyState !== "loading") start();
  return {mount};
})();
