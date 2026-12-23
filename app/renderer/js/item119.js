// Item 119: Structured cover-letter blocks. Pure helper; no model calls.
window.Item119 = (() => {
  const orderBlocks = b => b.slice().sort((a,b) => ({greeting:0,pitch:1,evidence:2,close:3}[a] - {greeting:0,pitch:1,evidence:2,close:3}[b]));
  return { orderBlocks };
})();
