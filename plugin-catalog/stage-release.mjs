// Update the catalog working tree from a publisher's staged manifest.
import {readFileSync, writeFileSync} from "node:fs";

const file = process.argv[2];
if (!file || process.argv.length !== 3) {
  throw new Error("Usage: node stage-release.mjs path/to/plugin.json");
}

const manifest = JSON.parse(readFileSync(file, "utf8"));
const versionPattern = /^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$/;
if (typeof manifest.id !== "string" || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(manifest.id) ||
    manifest.id.length > 64 || !versionPattern.test(manifest.version)) {
  throw new Error("The manifest needs a valid plugin ID and numeric version.");
}

const path = new URL("./catalog.json", import.meta.url);
const catalog = JSON.parse(readFileSync(path, "utf8"));
const index = catalog.plugins.findIndex(plugin => plugin.id === manifest.id);
if (index >= 0) {
  const previous = catalog.plugins[index];
  const version = value => value.split(".").reduce((total, component) => total * 1_000_000n + BigInt(component), 0n);
  if (version(manifest.version) <= version(previous.version)) {
    throw new Error(`Version must be newer than ${previous.version}.`);
  }
  if (manifest.publisher !== previous.publisher) {
    throw new Error("Publisher transfers require a manual catalog edit.");
  }
  catalog.plugins[index] = manifest;
} else {
  catalog.plugins.push(manifest);
}

writeFileSync(path, JSON.stringify(catalog, null, 2) + "\n");
process.stdout.write(`Staged ${manifest.id} ${manifest.version} for catalog review.\n`);
