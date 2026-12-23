// Item 102: AI trainer gig detection. Pure helper; no model calls.
window.Item102 = (() => {
  const isAITrainer = t => /train ai|rate conversations/i.test(t);
  return { isAITrainer };
})();
