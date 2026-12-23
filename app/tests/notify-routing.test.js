const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const load = () => {
  const window = {};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, "../renderer/js/notify-routing.js"), "utf8"), {window});
  return window.NotifyRouting;
};
const R = load();
const at = (d, h, m = 0) => new Date(2026, 0, d, h, m).getTime(); //local time, so the tests hold in any zone

const rig = (rulesText = "", start = at(5, 10)) => {
  const sent = [];
  let clock = start;
  const mem = new Map();
  const state = {rules: R.parseRules(rulesText), sounds: 0};
  const router = R.create({
    now: () => clock,
    deliver: (title, body) => { sent.push({title, body}); },
    sound: () => { state.sounds++; },
    storage: {getItem: k => mem.get(k) ?? null, setItem: (k, v) => mem.set(k, v)},
    getRules: () => state.rules,
  });
  return {router, sent, state, mem, tick: ms => { clock += ms; }, set: ms => { clock = ms; }};
};

test("defaults send everything at once with no sound (today's behaviour)", async () => {
  const {router, sent, state} = rig("");
  for (const k of R.KINDS) assert.equal(await router.send(k.id, "t", "b"), "sent");
  assert.equal(sent.length, R.KINDS.length);
  assert.equal(state.sounds, 0);
  assert.equal(R.serializeRules(R.parseRules("")), "");
});

test("immediate sends now and plays the sound only when asked", async () => {
  const {router, sent, state} = rig('{"kinds":{"interview":{"mode":"immediate","sound":true}}}');
  assert.equal(await router.send("interview", "Interview today", "Acme"), "sent");
  assert.equal(await router.send("new-matches", "3 new", ""), "sent");
  assert.equal(sent.length, 2);
  assert.equal(state.sounds, 1);
});

test("off drops silently", async () => {
  const {router, sent, mem} = rig('{"kinds":{"new-matches":{"mode":"off","sound":true}}}');
  assert.equal(await router.send("new-matches", "x", "y"), "dropped");
  assert.equal(sent.length, 0);
  assert.equal(mem.size, 0);
});

test("digest holds until the window, then sends one notification", async () => {
  const {router, sent, set} = rig('{"digest_at":"09:00","kinds":{"new-matches":{"mode":"digest","sound":false}}}', at(5, 10));
  assert.equal(await router.send("new-matches", "2 new roles", "A"), "held");
  assert.equal(await router.send("new-matches", "1 new role", "B"), "held");
  assert.equal(await router.flush(), 0);               //10:00, the window was 09:00 today: next is tomorrow
  assert.equal(sent.length, 0);
  set(at(6, 8, 59));
  assert.equal(await router.flush(), 0);
  assert.equal(sent.length, 0);
  set(at(6, 9, 0));
  assert.equal(await router.flush(), 2);
  assert.equal(sent.length, 1);
  assert.equal(sent[0].title, "2 updates from Fistbump");
  assert.match(sent[0].body, /New roles from scheduled searches: 2/);
  assert.equal(await router.flush(), 0);               //nothing is said twice
  assert.equal(sent.length, 1);
});

test("a lone held item goes out as itself, and its sound follows its kind", async () => {
  const {router, sent, state, set} = rig('{"kinds":{"new-matches":{"mode":"digest","sound":true}}}', at(5, 8));
  await router.send("new-matches", "1 new role", "A");
  set(at(5, 9, 5));
  assert.equal(await router.flush(), 1);
  assert.deepEqual(sent, [{title: "1 new role", body: "A"}]);
  assert.equal(state.sounds, 1);
});

test("a held digest survives a restart through storage", async () => {
  const first = rig('{"kinds":{"new-matches":{"mode":"digest","sound":false}}}', at(5, 10));
  await first.router.send("new-matches", "t", "b");
  const again = R.create({
    now: () => at(6, 9, 30),
    deliver: (t, b) => first.sent.push({title: t, body: b}),
    storage: {getItem: k => first.mem.get(k) ?? null, setItem: (k, v) => first.mem.set(k, v)},
    getRules: () => first.state.rules,
  });
  assert.equal(again.held().length, 1);
  assert.equal(await again.flush(), 1);
  assert.equal(first.sent.length, 1);
  assert.equal(again.held().length, 0);
});

test("a kind turned off while held is dropped at the window", async () => {
  const r = rig('{"kinds":{"new-matches":{"mode":"digest","sound":false}}}', at(5, 10));
  await r.router.send("new-matches", "t", "b");
  r.state.rules = R.parseRules('{"kinds":{"new-matches":{"mode":"off","sound":false}}}');
  r.set(at(6, 9, 1));
  assert.equal(await r.router.flush(), 0);
  assert.equal(r.sent.length, 0);
  assert.equal(r.router.held().length, 0);
});

test("the held list is capped and garbled storage is ignored", async () => {
  const r = rig('{"kinds":{"new-matches":{"mode":"digest","sound":false}}}');
  for (let i = 0; i < R.MAX_HELD + 25; i++) await r.router.send("new-matches", "t" + i, "");
  assert.equal(r.router.held().length, R.MAX_HELD);
  r.mem.set(R.HELD_KEY, "not json");
  assert.equal(r.router.held().length, 0);
});

test("nextWindow is the next local HH:MM after a moment", () => {
  assert.equal(R.nextWindow(at(5, 8), "09:00"), at(5, 9));
  assert.equal(R.nextWindow(at(5, 9), "09:00"), at(6, 9));
  assert.equal(R.nextWindow(at(5, 23, 59), "00:00"), at(6, 0));
});

test("parse falls back to defaults on bad text; serialize keeps only changes", () => {
  assert.deepEqual(JSON.parse(JSON.stringify(R.parseRules("{nope"))), {digestAt: "09:00", kinds: {}});
  const rules = R.parseRules('{"digest_at":"25:00","kinds":{"BAD":{"mode":"off"},"a":{"mode":"later"},"ok":{"mode":"off"}}}');
  assert.equal(rules.digestAt, "09:00");
  assert.deepEqual(Object.keys(rules.kinds), ["ok"]);
  rules.kinds.x = {mode: "immediate", sound: false};
  assert.deepEqual(JSON.parse(R.serializeRules(rules)), {kinds: {ok: {mode: "off", sound: false}}});
  rules.digestAt = "07:30";
  assert.equal(JSON.parse(R.serializeRules(rules)).digest_at, "07:30");
});
