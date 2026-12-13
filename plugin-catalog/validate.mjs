import { readFileSync } from "node:fs";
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
  const commands = new Set();
  for (const command of plugin.commands) {
    if (commands.has(command.id)) throw new Error(`Duplicate command ID: ${plugin.id}/${command.id}`);
    commands.add(command.id);
  }
  const old = byID.get(plugin.id);
  if (!old) continue;
  const changed = JSON.stringify(plugin) !== JSON.stringify(old);
  if (changed && compareVersion(plugin.version, old.version) <= 0) {
    throw new Error(`Bump the version of changed plugin ${plugin.id}`);
  }
}
