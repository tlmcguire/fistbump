import { readFileSync, existsSync, statSync } from "node:fs";
import { execFileSync } from "node:child_process";

const catalog = JSON.parse(readFileSync(new URL("./catalog.json", import.meta.url), "utf8"));
const previous = process.argv[2]
  ? JSON.parse(execFileSync("git", ["show", `${process.argv[2]}:catalog.json`], {encoding: "utf8"}))
  : {plugins: []};
const byID = new Map(previous.plugins.map(plugin => [plugin.id, plugin]));
const seen = new Set();

const compareVersion = (a, b) => {
  const first = a.split(".").map(Number);
  const second = b.split(".").map(Number);
  for (let i = 0; i < first.length; i++) {
    if (first[i] !== second[i]) return first[i] - second[i];
  }
  return 0;
};

for (const plugin of catalog.plugins) {
  if (seen.has(plugin.id)) throw new Error(`Duplicate plugin ID: ${plugin.id}`);
  seen.add(plugin.id);
  if (!plugin.homepage || !plugin.min_app_version) throw new Error(`${plugin.id} needs homepage and min_app_version`);
  if (plugin.image) {
    const file = new URL(`./${plugin.image}`, import.meta.url);
    if (!existsSync(file)) throw new Error(`Missing preview image: ${plugin.image}`);
    if (statSync(file).size > 128 * 1024) throw new Error(`Preview image is over 128 KiB: ${plugin.image}`);
  }
  if (plugin.max_app_version && compareVersion(plugin.min_app_version, plugin.max_app_version) > 0) {
    throw new Error(`${plugin.id}: min_app_version is above max_app_version`);
  }
  const commands = new Set();
  for (const command of Array.isArray(plugin.commands) ? plugin.commands : []) {
    if (!command || typeof command !== "object") continue;
    if (commands.has(command.id)) throw new Error(`Duplicate command ID: ${plugin.id}/${command.id}`);
    commands.add(command.id);
  }
  const widgets = new Set();
  for (const widget of Array.isArray(plugin.widgets) ? plugin.widgets : []) {
    if (!widget || typeof widget !== "object") continue;
    if (widgets.has(widget.id)) throw new Error(`Duplicate widget ID: ${plugin.id}/${widget.id}`);
    widgets.add(widget.id);
  }
  if (!commands.size && !widgets.size) throw new Error(`${plugin.id} needs a command or Home widget`);
  const old = byID.get(plugin.id);
  if (!old) continue;
  const changed = JSON.stringify(plugin) !== JSON.stringify(old);
  if (changed && compareVersion(plugin.version, old.version) <= 0) {
    throw new Error(`Bump the version of changed plugin ${plugin.id}`);
  }
}
