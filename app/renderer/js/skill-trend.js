// Item 106: rows for the intelligence page's skill-gap trend: the skills missing most often, month by month.
window.SkillTrend = (() => {
  const rows = (trend, limit = 5) => {
    const months = (trend || []).map(m => m.month);
    const totals = new Map();
    for (const m of trend || []) {
      for (const [skill, n] of Object.entries(m.skills || {})) totals.set(skill, (totals.get(skill) || 0) + n);
    }
    const skills = [...totals].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).slice(0, limit);
    return {months, skills: skills.map(([name, total]) => ({name, total, counts: trend.map(m => m.skills[name] || 0)}))};
  };
  return {rows};
})();
