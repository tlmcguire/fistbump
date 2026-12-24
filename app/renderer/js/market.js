// Item 41: market-intelligence signals. Pure line builders + one fetch.
// All figures come from the bundled pack (source + vintage labeled); no model calls.
window.Market = (() => {
  const lines = (sig) => {
    if (!sig || !sig.mapped) return [];
    return [sig.seasonality, sig.demand, sig.compensation].filter(Boolean);
  };
  async function signals(title, text, location, skills) {
    return window.FistBumpAPI.market.signals({title, text, location, skills});
  }
  return {lines, signals};
})();
