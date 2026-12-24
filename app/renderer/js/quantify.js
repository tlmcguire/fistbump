// Item 113: bullets with no number get placeholder phrases to fill in. Nothing is invented: every figure is
// typed by the user, and a bullet cannot be saved while a [placeholder] is still in it.
window.Quantify = (() => {
  const NUMBER = /\d|\b(one|two|three|four|five|six|seven|eight|nine|ten|dozens?|hundreds?|thousands?|millions?|half|doubled|tripled)\b/i;
  const IDEAS = [
    [/\b(reduc|cut|lower|decreas|sav)/i, "by [percent]%, saving [hours or dollars] a [period]"],
    [/\b(improv|increas|grew|boost|optimi|accelerat|speed)/i, "by [percent]% over [period]"],
    [/\b(led|managed|mentor|train|coordinat|supervis)/i, "across a team of [number]"],
    [/\b(support|resolv|handl|triag|respond|review)/i, "handling [number] requests a [period]"],
    [/\b(built|develop|design|creat|implement|launch|ship|deploy|automat)/i, "used by [number] users"],
  ];
  const needs = text => Boolean(String(text || "").trim()) && !NUMBER.test(text);
  const ideas = text => {
    if (!needs(text)) return [];
    const found = IDEAS.filter(([re]) => re.test(text)).map(([, idea]) => idea);
    return found.length ? found : ["for [number] people, systems or projects"];
  };
  const withIdea = (text, idea) => `${String(text).trim().replace(/[.\s]+$/, "")}, ${idea}`;
  const unfilled = text => /\[[^\]]*(percent|number|period|hours or dollars)[^\]]*\]/i.test(String(text || ""));
  return {needs, ideas, withIdea, unfilled};
})();
