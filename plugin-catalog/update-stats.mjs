// Builds stats.json for the app: GitHub stars for each plugin's repository.
// Installs come from the community relay's opt-in, anonymous tally (plugin ID and version only).
// If the relay cannot be reached, the previous install counts are kept.
// Usage: GITHUB_TOKEN=... node update-stats.mjs [existing-stats.json] > stats.json
import { readFileSync, existsSync } from "node:fs";

const catalog = JSON.parse(readFileSync(new URL("./catalog.json", import.meta.url), "utf8"));
const previous = process.argv[2] && existsSync(process.argv[2]) ? JSON.parse(readFileSync(process.argv[2], "utf8")) : { plugins: {} };
const headers = { Accept: "application/vnd.github+json", "User-Agent": "fistbump-plugin-stats" };
if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`;

const relay = (process.env.FISTBUMP_RELAY_URL || "https://fistbump-relay.tymcg.workers.dev").replace(/\/$/, "");
let tally = {};
try {
  const res = await fetch(`${relay}/v1/plugin-installs`, { headers: { "User-Agent": "fistbump-plugin-stats" } });
  if (res.ok) tally = (await res.json()).plugins || {};
} catch {}
const stars = new Map();
const out = {};
for (const plugin of catalog.plugins) {
  const [, owner, repo] = new URL(plugin.homepage).pathname.split("/");
  const key = `${owner}/${repo}`;
  if (!stars.has(key)) {
    const res = await fetch(`https://api.github.com/repos/${key}`, { headers });
    stars.set(key, res.ok ? (await res.json()).stargazers_count : null);
  }
  const old = previous.plugins?.[plugin.id] || {};
  const entry = {};
  const count = stars.get(key) ?? old.stars;
  if (Number.isInteger(count)) entry.stars = count;
  const installs = tally[plugin.id]?.installs ?? old.installs;
  if (Number.isInteger(installs)) entry.installs = installs;
  out[plugin.id] = entry;
}
console.log(JSON.stringify({ schema_version: 1, plugins: out }, null, 2));
