// Item 129: interview journal outcomes, shared by the job page.
window.Journal = {
  outcomes: [
    ["advanced", "Advanced"],
    ["rejected", "Rejected"],
    ["no_response", "No response"],
    ["withdrawn", "Withdrawn"],
    ["other", "Other"],
  ],
  isOutcome: (value) => window.Journal.outcomes.some(([v]) => v === value),
  label: (value) => window.Journal.outcomes.find(([v]) => v === value)?.[1] || value,
};
