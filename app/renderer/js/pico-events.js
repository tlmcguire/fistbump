// Pico reacts to what is happening (item 115): an interview today or tomorrow, a weekly review that was written,
// and a run of weeks that met the goal. Each is a milestone card, so it shows once, follows the motion and sound
// settings, and stays away when "Pico" is set to Quiet (item 134). Lively also cheers a single week that met the goal.
window.PicoEvents = (() => {
  const day = d => d.toLocaleDateString("en-CA"); //YYYY-MM-DD on this computer's clock
  const interview = (apps, now = new Date()) => {
    const today = day(now);
    const next = new Date(now);
    next.setDate(next.getDate() + 1);
    const soon = (apps || []).filter(a => a.status === "Interviewing" && !a.archived_at &&
      (a.next_step_date === today || a.next_step_date === day(next)))
      .sort((a, b) => a.next_step_date.localeCompare(b.next_step_date))[0];
    if (!soon) return null;
    const isToday = soon.next_step_date === today;
    return {id: `interview-${soon.id}-${soon.next_step_date}`, pose: "14-writing.png",
      title: isToday ? "Interview today" : "Interview tomorrow", text: "Take a few minutes to read your prep notes."};
  };
  //A scheduled interview within two days (item 121). The id makes the card show once.
  const scheduled = next => {
    const i = next?.interview;
    if (!i || !(next.hours_left >= 0 && next.hours_left <= 48)) return null;
    return {id: `scheduled-${i.id}-${i.starts_at}`, pose: "14-writing.png", title: "Interview coming up",
      text: "Take a few minutes to read your prep notes."};
  };
  const streak = (goal, chat, now = new Date()) => {
    if (!goal?.goal || !goal.met || goal.streak < (chat === "lively" ? 1 : 2)) return null;
    const monday = new Date(now);
    monday.setDate(monday.getDate() - (monday.getDay() + 6) % 7);
    return {id: `goal-${day(monday)}`, pose: "07-results-found.png", title: "Weekly goal reached", text: "You met your goal. Nicely done."};
  };
  const digest = week => ({id: `digest-${week}`, pose: "07-results-found.png",
    title: "Your weekly review is ready", text: "See how the week went."});

  const say = event => event && window.UI?.milestone(event.id, event);
  async function check() {
    const api = window.FistBumpAPI;
    if (!api) return;
    const apps = await api.applications.list({}).catch(() => []);
    if (say(interview(apps))) return;
    const next = await api.interviews?.next().catch(() => null);
    if (say(scheduled(next))) return;
    const goal = await api.applications.goal?.().catch(() => null);
    say(streak(goal, window.Prefs?.get?.("picoChat")));
  }
  if (typeof window.addEventListener === "function") {
    window.addEventListener("fistbump:applications", () => check());
    window.addEventListener("fistbump:events", event => {
      if (event.detail?.name === "weekly_digest") say(digest(String(event.detail.data?.week || "")));
    });
    setTimeout(check, 4000); //after the first view has settled
  }
  return {interview, scheduled, streak, digest, check};
})();
