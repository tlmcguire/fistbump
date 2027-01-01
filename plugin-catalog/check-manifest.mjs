#!/usr/bin/env node
// Checks one plugin manifest against the same rules the catalog and the app's importer use.
//   node plugin-catalog/check-manifest.mjs path/to/plugin.json [more.json ...]
// Exits 1 and prints every problem if any file is not a valid manifest.
import { readFileSync } from "node:fs";

const schema = JSON.parse(readFileSync(new URL("./schema.json", import.meta.url), "utf8"));
export const pluginSchema = schema.properties.plugins.items;

const typeOf = v => (Array.isArray(v) ? "array" : v === null ? "null" : Number.isInteger(v) ? "integer" : typeof v);

// A small validator for the JSON Schema keywords schema.json uses.
export function validate(value, rule, at = "manifest") {
  const errors = [];
  const bad = msg => errors.push(`${at}: ${msg}`);
  if ("const" in rule && value !== rule.const) bad(`must be ${JSON.stringify(rule.const)}`);
  if (rule.enum && !rule.enum.includes(value)) bad(`must be one of ${rule.enum.map(v => JSON.stringify(v)).join(", ")}`);
  if (rule.type) {
    const t = typeOf(value);
    if (!(t === rule.type || (rule.type === "number" && t === "integer"))) { bad(`must be ${rule.type}, got ${t}`); return errors; }
  }
  if (typeof value === "string") {
    if (rule.minLength !== undefined && value.trim().length < rule.minLength) bad("is empty");
    if (rule.maxLength !== undefined && value.length > rule.maxLength) bad(`is longer than ${rule.maxLength} characters`);
    if (rule.pattern && !new RegExp(rule.pattern).test(value)) bad(`does not match ${rule.pattern}`);
  }
  if (typeof value === "number") {
    if (rule.minimum !== undefined && value < rule.minimum) bad(`is below ${rule.minimum}`);
    if (rule.maximum !== undefined && value > rule.maximum) bad(`is above ${rule.maximum}`);
  }
  if (Array.isArray(value)) {
    if (rule.minItems !== undefined && value.length < rule.minItems) bad(`needs at least ${rule.minItems} item(s)`);
    if (rule.maxItems !== undefined && value.length > rule.maxItems) bad(`has more than ${rule.maxItems} items`);
    if (rule.items) value.forEach((item, i) => errors.push(...validate(item, rule.items, `${at}[${i}]`)));
  }
  if (value && typeof value === "object" && !Array.isArray(value)) {
    for (const key of rule.required || []) if (!(key in value)) bad(`is missing "${key}"`);
    for (const [key, v] of Object.entries(value)) {
      if (rule.properties?.[key]) errors.push(...validate(v, rule.properties[key], `${at}.${key}`));
      else if (rule.additionalProperties === false) bad(`has an unknown field "${key}"`);
    }
    if (rule.oneOf) {
      const hits = rule.oneOf.filter(opt => (opt.required || []).every(k => k in value)).length;
      if (hits !== 1) bad(`must have exactly one of ${rule.oneOf.map(o => o.required.join("/")).join(" or ")}`);
    }
  }
  return errors;
}

const compareVersions = (a, b) => {
  const x = a.split(".").map(Number), y = b.split(".").map(Number);
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i];
  return 0;
};

export function checkManifest(manifest) {
  const errors = validate(manifest, pluginSchema);
  const ids = new Set();
  for (const c of Array.isArray(manifest.commands) ? manifest.commands : []) {
    if (!c || typeof c !== "object") continue; //the schema reports the malformed entry
    if (ids.has(c.id)) errors.push(`manifest.commands: duplicate command id "${c.id}"`);
    ids.add(c.id);
  }
  const widgetIds = new Set();
  for (const [i, widget] of (Array.isArray(manifest.widgets) ? manifest.widgets : []).entries()) {
    const at = `manifest.widgets[${i}]`;
    if (!widget || typeof widget !== "object") continue; //the schema reports the malformed entry
    if (widgetIds.has(widget.id)) errors.push(`${at}: duplicate widget id "${widget.id}"`);
    widgetIds.add(widget.id);
    if (widget.type === "note" && typeof widget.text !== "string") errors.push(`${at}.text is required for a note widget`);
    if (widget.type === "note" && Array.isArray(widget.items) && widget.items.length) errors.push(`${at}.items is only for links and stats`);
    if ((widget.type === "links" || widget.type === "stats") && widget.text) errors.push(`${at}.text is only for note widgets`);
    if ((widget.type === "links" || widget.type === "stats") && (!Array.isArray(widget.items) || !widget.items.length)) {
      errors.push(`${at}.items needs at least one item for a ${widget.type} widget`);
    }
    for (const [j, item] of (Array.isArray(widget.items) ? widget.items : []).entries()) {
      if (!item || typeof item !== "object") continue; //the schema reports the malformed entry
      if (widget.type === "links" && !item.view) errors.push(`${at}.items[${j}].view is required for a link`);
      if (widget.type === "links" && item.value) errors.push(`${at}.items[${j}].value is only for stats`);
      if (widget.type === "stats" && typeof item.value !== "string") errors.push(`${at}.items[${j}].value is required for a statistic`);
      if (widget.type === "stats" && item.view) errors.push(`${at}.items[${j}].view is only for links`);
    }
  }
  if ((!Array.isArray(manifest.commands) || !manifest.commands.length)
    && (!Array.isArray(manifest.widgets) || !manifest.widgets.length)) {
    errors.push("manifest: needs at least one command or Home widget");
  }
  const { min_app_version: min, max_app_version: max } = manifest;
  if (min && max && compareVersions(min, max) > 0) errors.push("manifest: min_app_version is above max_app_version");
  if (JSON.stringify(manifest).length > 16 * 1024) errors.push("manifest: larger than 16 KiB, the importer's limit");
  return errors;
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const files = process.argv.slice(2);
  if (!files.length) { console.error("usage: check-manifest.mjs plugin.json [more.json ...]"); process.exit(2); }
  let failed = false;
  for (const file of files) {
    let errors;
    try { errors = checkManifest(JSON.parse(readFileSync(file, "utf8"))); }
    catch (e) { errors = [`${e.message}`]; }
    if (errors.length) { failed = true; console.error(`${file}\n  ${errors.join("\n  ")}`); }
    else console.log(`${file}: ok`);
  }
  process.exit(failed ? 1 : 0);
}
