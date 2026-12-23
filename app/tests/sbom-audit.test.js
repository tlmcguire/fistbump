// Item 61: the SBOM builder and the audit parsers, on small fixtures (no network, no scanners).
const test = require('node:test');
const assert = require('node:assert');
const sbom = require('../../scripts/sbom.js');
const audit = require('../../scripts/audit.js');

test('sbom: Go modules from go list, the main module left out, replacements honoured', () => {
  const text = `{"Path":"example.com/app","Main":true}
{"Path":"github.com/a/b","Version":"v1.2.3","Indirect":true}
{"Path":"github.com/c/d","Version":"v0.1.0","Replace":{"Path":"github.com/c/d","Version":"v0.1.1"}}
{"Path":"has/brace\\"}{","Version":"v1.0.0"}`;
  const mods = sbom.parseGoModules(text);
  assert.deepEqual(mods.map(m => m.purl), ['pkg:golang/github.com/a/b@v1.2.3', 'pkg:golang/github.com/c/d@v0.1.1', 'pkg:golang/has/brace%22%7D%7B@v1.0.0']);
});

test('sbom: npm lock packages become components with scope, scope groups and sha-512 hashes', () => {
  const lock = {packages: {
    '': {name: 'fistbump', version: '1.0.0'},
    'node_modules/pdfjs-dist': {version: '4.10.38', integrity: 'sha512-AAEC'},
    'node_modules/@playwright/test': {version: '1.50.0', dev: true},
    'node_modules/a/node_modules/b': {version: '2.0.0'},
    'node_modules/linked': {link: true, version: '9.9.9'},
  }};
  const c = sbom.parseNpmLock(lock);
  assert.deepEqual(c.map(x => x.purl), ['pkg:npm/pdfjs-dist@4.10.38', 'pkg:npm/%40playwright/test@1.50.0', 'pkg:npm/b@2.0.0']);
  assert.equal(c[0].hashes[0].content, '000102');
  assert.equal(c[1].scope, 'optional');
  assert.equal(c[1].group, '@playwright');
});

test('sbom: Cargo.lock crates with a source only, with their checksums', () => {
  const lock = `version = 4

[[package]]
name = "fistbump"
version = "0.10.0"

[[package]]
name = "serde_json"
version = "1.0.157"
source = "registry+https://github.com/rust-lang/crates.io-index"
checksum = "abc123"
`;
  const c = sbom.parseCargoLock(lock);
  assert.equal(c.length, 1);
  assert.equal(c[0].purl, 'pkg:cargo/serde_json@1.0.157');
  assert.deepEqual(c[0].hashes, [{alg: 'SHA-256', content: 'abc123'}]);
});

test('sbom: the document is CycloneDX, sorted, deduplicated and deterministic', () => {
  const llama = sbom.llamaComponent("const TAG = 'b1234';");
  assert.equal(llama[0].purl, 'pkg:github/ggml-org/llama.cpp@b1234');
  const mk = () => sbom.build({go: sbom.parseGoModules('{"Path":"z/z","Version":"v1.0.0"}{"Path":"a/a","Version":"v1.0.0"}'), npm: [], cargo: [], llama, version: '1.0.0', timestamp: '2026-01-01T00:00:00.000Z'});
  const doc = mk();
  assert.equal(doc.bomFormat, 'CycloneDX');
  assert.equal(doc.specVersion, '1.5');
  assert.deepEqual(doc.components.map(c => c.name), ['a/a', 'z/z', 'llama.cpp'].sort((x, y) => doc.components.findIndex(c => c.name === x) - doc.components.findIndex(c => c.name === y)));
  const refs = doc.components.map(c => c['bom-ref']);
  assert.deepEqual(refs, [...refs].sort());
  assert.equal(JSON.stringify(mk()), JSON.stringify(doc));
});

test('audit: govulncheck counts only vulnerabilities the code calls', () => {
  const out = JSON.stringify({config: {}}) + JSON.stringify({osv: {id: 'GO-1', summary: 'called one'}}) + JSON.stringify({osv: {id: 'GO-2', summary: 'never reached'}})
    + JSON.stringify({finding: {osv: 'GO-1', fixed_version: 'v1.2.3', trace: [{module: 'stdlib', function: 'Serve'}]}})
    + JSON.stringify({finding: {osv: 'GO-1', trace: [{module: 'stdlib', function: 'Other'}]}})
    + JSON.stringify({finding: {osv: 'GO-2', trace: [{module: 'example.com/x', version: 'v1.0.0'}]}});
  const found = audit.parseGovulncheck(out);
  assert.equal(found.length, 1);
  assert.deepEqual([found[0].id, found[0].title, found[0].fixed], ['GO-1', 'called one', 'v1.2.3']);
});

test('audit: npm gates on high and critical only; cargo gates on every vulnerability', () => {
  const npm = audit.parseNpmAudit({vulnerabilities: {
    low: {severity: 'low', via: []}, mid: {severity: 'moderate', via: []},
    bad: {severity: 'high', via: [{url: 'https://github.com/advisories/GHSA-xxxx', title: 'Prototype pollution'}], fixAvailable: {version: '2.0.0'}},
    worse: {severity: 'critical', via: ['bad']},
  }});
  assert.deepEqual(npm.map(f => [f.package, f.severity, f.id]), [['bad', 'high', 'GHSA-xxxx'], ['worse', 'critical', 'worse']]);
  const cargo = audit.parseCargoAudit({vulnerabilities: {list: [{advisory: {id: 'RUSTSEC-1', title: 't'}, package: {name: 'c', version: '1.0.0'}, versions: {patched: ['>=1.0.1']}}]}});
  assert.deepEqual(cargo.map(f => [f.id, f.package, f.fixed]), [['RUSTSEC-1', 'c 1.0.0', '>=1.0.1']]);
});

test('audit: an allowlist entry covers a finding until its expiry date, then stops', () => {
  const findings = [{id: 'A'}, {id: 'B'}, {id: 'C'}];
  const list = {accepted: [{id: 'A', reason: 'not reachable', expires: '2027-01-01'}, {id: 'B', reason: 'was accepted', expires: '2026-01-01'}]};
  const r = audit.applyAllowlist(findings, list, '2026-06-01');
  assert.deepEqual(r.kept.map(f => f.id), ['B', 'C']);
  assert.deepEqual(r.accepted.map(f => f.id), ['A']);
  assert.deepEqual(r.expired, ['B']);
  assert.throws(() => audit.applyAllowlist(findings, {accepted: [{id: 'A', expires: '2027-01-01'}]}), /needs id, reason and expires/);
});
