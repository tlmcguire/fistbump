// Item 72: the duplicate-application guard. Asks the local backend whether an earlier
// application looks like this job (same company, same role under Sr./Senior and punctuation
// folding) and phrases the answer. It only ever informs: nothing here blocks an action, and a
// failed lookup is silent.
window.DupGuard = (() => {
  const {el} = window.DomHelpers;

  const shortDate = iso => {
    if (!iso) return "";
    const d = new Date(/^\d{4}-\d{2}-\d{2}$/.test(iso) ? `${iso}T12:00` : iso);
    return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString(window.I18n?.locale() || undefined, {month: "short", day: "numeric"});
  };

  // The matches for a job, newest first; [] on any failure.
  const find = async jobId => {
    try {
      const res = await window.FistBumpAPI.jobs.similarApplications(jobId);
      return Array.isArray(res?.matches) ? res.matches : [];
    } catch {
      return [];
    }
  };

  // One sentence about the newest match. The English text is the i18n key.
  const sentence = match => {
    const company = match.company_name || "this company";
    const when = shortDate(match.date_applied);
    return when ? `You applied to a similar role at ${company} on ${when}` : `You applied to a similar role at ${company}`;
  };

  const open = match => window.App.ensure("tracker").then(() => window.Tracker.open(match.application_id));

  // A notice element: the sentence plus a link to the earlier application.
  const notice = (match, cls = "dupe-note") => el("p", {class: cls, role: "status"},
    el("span", {text: sentence(match)}), " ",
    el("button", {type: "button", class: "btn btn-text dupe-open", text: "Open that application", onclick: () => open(match)}));

  // A short-lived, non-modal notice for the moment someone marks a job Applied.
  const warn = async jobId => {
    const [match] = await find(jobId);
    if (!match) return null;
    const node = el("div", {class: "undo-toast dupe-toast", role: "status"},
      el("span", {text: sentence(match)}),
      el("button", {type: "button", class: "undo-button", text: "Open that application", onclick: () => { node.remove(); open(match); }}));
    document.querySelector(".dupe-toast")?.remove();
    document.body.append(node);
    setTimeout(() => node.remove(), 9000);
    return node;
  };

  return {find, sentence, notice, warn};
})();
