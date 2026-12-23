// Item 47: the person's own skill aliases, as pure helpers the Settings view uses and the unit
// tests can load on their own. An alias is a word a posting uses that means a skill the resume
// already shows ("our CMS" for Contentful), so a posting that says the alias closes the gap.
// The backend merges these into the skill dictionary (built-in spellings win a collision); these
// helpers keep the map clean and within limits so a bad entry never reaches the settings.
// Deterministic, no model, nothing leaves the machine.
window.SkillAliases = (() => {
  const MAX_ALIASES = 200;
  const MAX_LEN = 80;

  const clean = value => String(value == null ? "" : value).trim();

  // normalize returns a copy of map with blanks dropped and both sides trimmed. It never enforces
  // the caps, so a stored map reads back exactly as it is.
  const normalize = map => {
    const out = {};
    for (const [rawAlias, rawSkill] of Object.entries(map || {})) {
      const alias = clean(rawAlias), skill = clean(rawSkill);
      if (alias && skill) out[alias] = skill;
    }
    return out;
  };

  // add validates one pair against the limits and returns {map} with the alias merged, or {error}
  // naming what is wrong. An alias already present is overwritten with the new skill.
  const add = (map, rawAlias, rawSkill) => {
    const alias = clean(rawAlias), skill = clean(rawSkill);
    if (!alias || !skill) return {error: "Enter both a word a posting uses and the skill it means."};
    if (alias.length > MAX_LEN || skill.length > MAX_LEN) return {error: "An alias or its skill is too long."};
    const next = normalize(map);
    if (!next[alias] && Object.keys(next).length >= MAX_ALIASES) return {error: "At most 200 aliases."};
    next[alias] = skill;
    return {map: next};
  };

  // remove returns a copy of map without the alias.
  const remove = (map, rawAlias) => {
    const alias = clean(rawAlias);
    const next = {...(map || {})};
    delete next[alias];
    return next;
  };

  return {normalize, add, remove, MAX_ALIASES, MAX_LEN};
})();