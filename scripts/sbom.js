#!/usr/bin/env node
// Writes a CycloneDX 1.5 software bill of materials for everything Fistbump ships or builds from:
// the Go backend modules, the JavaScript packages (package-lock.json), the Rust crates (Cargo.lock) and the
// pinned llama.cpp server. It reads the lockfiles and `go list`, so it needs only Node and Go and runs the same
// on a clean machine and in CI. The output is deterministic: the same lockfiles give the same bytes, so a diff
// between two releases is a real change. Set SOURCE_DATE_EPOCH to stamp a fixed time.
//
//   node scripts/sbom.js [--out dist/sbom.cdx.json] [--version 0.10.0]
'use strict';
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');

const root = path.join(__dirname, '..');

const encodePath = p => p.split('/').map(encodeURIComponent).join('/');
const component = ({type = 'library', name, version, purl, scope, hashes, group, licenses}) => {
  const c = {type, 'bom-ref': purl, name, version, purl};
  if (group) c.group = group;
  if (scope) c.scope = scope;
  if (hashes && hashes.length) c.hashes = hashes;
  if (licenses && licenses.length) c.licenses = licenses;
  return c;
};

// `go list -m -json all` prints concatenated JSON objects, one per module.
function parseGoModules(text) {
  const mods = [];
  let depth = 0, start = -1;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '"') { // skip strings, which may contain braces
      i++;
      while (i < text.length && text[i] !== '"') i += text[i] === '\\' ? 2 : 1;
    } else if (ch === '{') { if (depth++ === 0) start = i; }
    else if (ch === '}' && --depth === 0) mods.push(JSON.parse(text.slice(start, i + 1)));
  }
  return mods.filter(m => !m.Main && m.Version).map(m => {
    const r = m.Replace || m;
    return component({name: m.Path, version: r.Version || m.Version, scope: 'required',
      purl: `pkg:golang/${encodePath(m.Path)}@${encodeURIComponent(r.Version || m.Version)}`});
  });
}

// package-lock.json (lockfileVersion 2 or 3): every path under node_modules is one installed package.
function parseNpmLock(lock) {
  const out = [];
  for (const [key, p] of Object.entries(lock.packages || {})) {
    if (!key || p.link || !p.version) continue;
    const name = p.name || key.slice(key.lastIndexOf('node_modules/') + 'node_modules/'.length);
    const hashes = [];
    const m = /^sha512-(.+)$/.exec(p.integrity || '');
    if (m) hashes.push({alg: 'SHA-512', content: Buffer.from(m[1], 'base64').toString('hex')});
    const scoped = name.startsWith('@') ? name.split('/') : null;
    out.push(component({name: scoped ? scoped[1] : name, group: scoped ? scoped[0] : undefined, version: p.version, hashes,
      scope: p.dev || p.optional ? 'optional' : 'required',
      purl: `pkg:npm/${scoped ? `${encodeURIComponent(scoped[0])}/${encodeURIComponent(scoped[1])}` : encodeURIComponent(name)}@${p.version}`}));
  }
  return out;
}

// Cargo.lock: [[package]] tables. The workspace's own crate has no source, so it is left out.
function parseCargoLock(text) {
  const out = [];
  for (const block of text.split(/^\[\[package\]\]\s*$/m).slice(1)) {
    const field = k => (new RegExp(`^${k} = "([^"]*)"`, 'm').exec(block) || [])[1];
    const name = field('name'), version = field('version'), source = field('source'), sum = field('checksum');
    if (!name || !version || !source) continue;
    out.push(component({name, version, scope: 'required', hashes: sum ? [{alg: 'SHA-256', content: sum}] : [],
      purl: `pkg:cargo/${encodeURIComponent(name)}@${version}`}));
  }
  return out;
}

// The llama.cpp release the build downloads is pinned by tag in scripts/fetch-llama-server.js.
function llamaComponent(fetchScript) {
  const tag = /const TAG = '([^']+)'/.exec(fetchScript)?.[1];
  if (!tag) return [];
  return [component({type: 'application', name: 'llama.cpp', version: tag, scope: 'required', purl: `pkg:github/ggml-org/llama.cpp@${tag}`})];
}

function build({go, npm, cargo, llama, version, timestamp}) {
  const seen = new Set();
  const components = [...go, ...npm, ...cargo, ...llama].filter(c => !seen.has(c['bom-ref']) && seen.add(c['bom-ref']))
    .sort((a, b) => a['bom-ref'] < b['bom-ref'] ? -1 : a['bom-ref'] > b['bom-ref'] ? 1 : 0);
  return {
    bomFormat: 'CycloneDX', specVersion: '1.5', version: 1,
    metadata: {timestamp, component: {type: 'application', name: 'Fistbump', version, 'bom-ref': 'fistbump'},
      tools: {components: [{type: 'application', name: 'scripts/sbom.js'}]}},
    components,
  };
}

function generate({version} = {}) {
  const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'));
  const goOut = execFileSync('go', ['list', '-m', '-json', 'all'], {cwd: path.join(root, 'backend'), encoding: 'utf8', maxBuffer: 64 << 20});
  const epoch = process.env.SOURCE_DATE_EPOCH;
  return build({
    go: parseGoModules(goOut),
    npm: parseNpmLock(JSON.parse(fs.readFileSync(path.join(root, 'package-lock.json'), 'utf8'))),
    cargo: parseCargoLock(fs.readFileSync(path.join(root, 'src-tauri', 'Cargo.lock'), 'utf8')),
    llama: llamaComponent(fs.readFileSync(path.join(__dirname, 'fetch-llama-server.js'), 'utf8')),
    version: version || pkg.version,
    timestamp: new Date(epoch ? Number(epoch) * 1000 : Date.now()).toISOString(),
  });
}

module.exports = {parseGoModules, parseNpmLock, parseCargoLock, llamaComponent, build, generate};

if (require.main === module) {
  const args = process.argv.slice(2);
  const opt = name => { const i = args.indexOf(name); return i >= 0 ? args[i + 1] : undefined; };
  const out = path.resolve(root, opt('--out') || 'dist/sbom.cdx.json');
  const bom = generate({version: opt('--version')});
  fs.mkdirSync(path.dirname(out), {recursive: true});
  fs.writeFileSync(out, JSON.stringify(bom, null, 2) + '\n');
  const by = t => bom.components.filter(c => c.purl.startsWith(`pkg:${t}/`)).length;
  console.log(`SBOM: ${bom.components.length} components (go ${by('golang')}, npm ${by('npm')}, cargo ${by('cargo')}) -> ${path.relative(root, out)}`);
}
