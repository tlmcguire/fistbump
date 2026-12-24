// Item 108: pipeline template stage sequences, shared by the tracker.
window.PipelineTemplates = {
  stages: ["Saved", "Applied", "Interviewing", "Offered", "Rejected"],
  firstStage: (stages) => (Array.isArray(stages) && stages.length ? stages[0] : null),
  isValidSequence: (stages) =>
    Array.isArray(stages) && stages.length > 0 &&
    stages.every((s) => window.PipelineTemplates.stages.includes(s)) &&
    new Set(stages).size === stages.length,
  stagesText: (stages) => (Array.isArray(stages) ? stages.join(" → ") : ""),
};
