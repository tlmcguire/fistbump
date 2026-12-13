// The relay against a pretend GitHub and pretend job boards: nothing leaves the test.
import test from "node:test";
import assert from "node:assert/strict";
import relay, { scrub, words, likeness, readReport, readBoards, readListing, issueBody, publishListings, safeHttpsUrl, siteFromUrl, isLikelyTyposquat } from "../src/index.js";

//a KV namespace in memory
const kv = () => {
  const m = new Map();
  return {
    get: async (k, type) => (m.has(k) ? (type === "json" ? JSON.parse(m.get(k)) : m.get(k)) : null),
    put: async (k, v) => { m.set(k, v); },
    delete: async k => { m.delete(k); },
    list: async ({ prefix }) => ({ keys: [...m.keys()].filter(k => k.startsWith(prefix)).map(name => ({ name })) }),
    m,
  };
};

const env = () => ({ REPO: "owner/app", GITHUB_TOKEN: "t", RATE_SALT: "s", RELAY: kv() });

//routes fetch to handlers by "METHOD path-prefix"
function fakeFetch(routes) {
  const calls = [];
  globalThis.fetch = async (url, init = {}) => {
    const u = new URL(url);
    const key = `${init.method || "GET"} ${u.host}${u.pathname}`;
    calls.push({ key, url: String(url), body: init.body ? JSON.parse(init.body) : null });
    for (const [prefix, handler] of Object.entries(routes)) {
      if (key.startsWith(prefix)) {
        const [status, body] = handler(u, init);
        return new Response(JSON.stringify(body), { status });
      }
    }
    return new Response("{}", { status: 404 });
  };
  return calls;
}

const post = (path, body) => new Request(`https://relay.test${path}`, { method: "POST", body: JSON.stringify(body), headers: { "cf-connecting-ip": "1.2.3.4" } });

test("personal details are scrubbed before anything is sent", () => {
  const out = scrub("Mail me at ada@example.com or +1 (555) 123-4567, file in /Users/ada/Desktop", 500);
  assert.ok(!out.includes("ada@example.com"));
  assert.ok(!out.includes("555"));
  assert.ok(out.includes("/Users/[name]/Desktop"));
});

test("reports that say the same thing in other words look alike", () => {
  const a = words("Search results never load when I search for designer jobs");
  const b = words("search results won't load for designer");
  const c = words("The resume PDF export has the wrong font");
  assert.ok(likeness(a, b) > 0.62);
  assert.ok(likeness(a, c) < 0.25);
});

test("a report is read with limits and a known kind", () => {
  const r = readReport({ kind: "nope", title: "x".repeat(500), details: "d", app: { version: "0.5.0", os: "macOS" }, same_as: -3 });
  assert.equal(r.kind, "bug");
  assert.equal(r.title.length, 120);
  assert.equal(r.sameAs, null);
  assert.match(issueBody({ ...r, fingerprint: "f" }), /Fistbump 0\.5\.0 on macOS/);
});

test("a new report becomes an issue labelled as from the app", async () => {
  const calls = fakeFetch({
    "GET api.github.com/search/issues": () => [200, { items: [] }],
    "POST api.github.com/repos/owner/app/issues": () => [201, { number: 7, html_url: "https://github.com/owner/app/issues/7" }],
  });
  const e = env();
  const res = await relay.fetch(post("/v1/reports", { kind: "bug", title: "Tracker dates do not save", details: "I pick a date and it goes back", app: { version: "0.5.0", os: "macOS" } }), e);
  assert.equal(res.status, 201);
  assert.deepEqual(await res.json(), { status: "created", number: 7, url: "https://github.com/owner/app/issues/7" });
  const created = calls.find(c => c.key === "POST api.github.com/repos/owner/app/issues");
  assert.deepEqual(created.body.labels, ["from-the-app", "bug"]);

  //sent twice by mistake: the same issue, not a second one
  const again = await relay.fetch(post("/v1/reports", { kind: "bug", title: "Tracker dates do not save", details: "I pick a date and it goes back", app: {} }), e);
  assert.equal((await again.json()).status, "added");
  assert.equal(calls.filter(c => c.key === "POST api.github.com/repos/owner/app/issues").length, 1);
});

test("a report like an open issue is added to it instead of filed again", async () => {
  const calls = fakeFetch({
    "GET api.github.com/search/issues": () => [200, { items: [{ number: 3, title: "Search results never load for designer", body: "search results never load", html_url: "u3", comments: 1 }] }],
    "POST api.github.com/repos/owner/app/issues/3/comments": () => [201, {}],
    "POST api.github.com/repos/owner/app/issues/3/reactions": () => [201, {}],
  });
  const res = await relay.fetch(post("/v1/reports", { title: "Search results never load", details: "search results never load for designer jobs", app: {} }), env());
  assert.deepEqual(await res.json(), { status: "added", number: 3, url: "u3" });
  assert.ok(calls.some(c => c.key === "POST api.github.com/repos/owner/app/issues/3/comments"));
  assert.ok(!calls.some(c => c.key === "POST api.github.com/repos/owner/app/issues"));
});

test("too many reports from one place in an hour are turned away", async () => {
  fakeFetch({ "GET api.github.com/search/issues": () => [200, { items: [] }], "POST api.github.com/repos/owner/app/issues": () => [201, { number: 1, html_url: "u" }] });
  const e = env();
  let last;
  for (let i = 0; i < 7; i++) last = await relay.fetch(post("/v1/reports", { title: `Problem number ${i} here`, details: `details for problem ${i} xyz${i}`, app: {} }), e);
  assert.equal(last.status, 429);
});

test("shared boards are checked against the board itself and queued once", async () => {
  fakeFetch({
    "GET api.github.com/repos/owner/app/contents/data/community-boards.json": () => [200, { content: btoa(JSON.stringify({ version: 1, boards: [{ ats: "greenhouse", token: "knownco" }] })), sha: "x" }],
    "GET boards-api.greenhouse.io/v1/boards/stripe/jobs": () => [200, { jobs: [{ id: 101 }] }],
    "GET boards-api.greenhouse.io/v1/boards/stripe": () => [200, { name: "Stripe" }],
    "GET boards-api.greenhouse.io/v1/boards/ghostco/jobs": () => [200, { jobs: [] }],
    "GET boards-api.greenhouse.io/v1/boards/ghostco": () => [200, { name: "Ghost Co" }],
    "GET boards-api.greenhouse.io/v1/boards/nosuch": () => [404, {}],
  });
  assert.deepEqual(readBoards({ boards: ["greenhouse:Stripe", "bad entry", "workday:x", "greenhouse:stripe"] }), [{ ats: "greenhouse", token: "stripe" }]);
  const e = env();
  const res = await relay.fetch(post("/v1/boards", { boards: ["greenhouse:stripe", "greenhouse:knownco", "greenhouse:knownc0", "greenhouse:ghostco", "greenhouse:nosuch"] }), e);
  assert.deepEqual(await res.json(), {
    queued: ["greenhouse:stripe"],
    known: ["greenhouse:knownco"],
    not_found: ["greenhouse:knownc0", "greenhouse:ghostco", "greenhouse:nosuch"],
  });
  assert.equal(JSON.parse(e.RELAY.m.get("board:greenhouse:stripe")).company, "Stripe");
  const again = await relay.fetch(post("/v1/boards", { boards: ["greenhouse:stripe"] }), e);
  assert.deepEqual((await again.json()).known, ["greenhouse:stripe"]);
});

test("shared listings cannot claim evergreen and auto-discover an active ATS board", async () => {
  fakeFetch({
    "GET api.github.com/repos/owner/app/contents/data/community-boards.json": () => [200, {
      content: btoa(JSON.stringify({ version: 1, boards: [] })),
      sha: "boards",
    }],
    "GET boards-api.greenhouse.io/v1/boards/newco/jobs": () => [200, { jobs: [{ id: 101 }] }],
    "GET boards-api.greenhouse.io/v1/boards/newco": () => [200, { name: "New Co" }],
    "GET api.github.com/repos/owner/app/contents/data/community-listings.json": () => [200, {
      content: btoa(JSON.stringify({ version: 1, listings: [] })),
      sha: "listings",
    }],
  });
  const e = env();
  const response = await relay.fetch(post("/v1/listings", {
    company_name: "New Co",
    position_title: "Backend Engineer",
    listing_url: "https://boards.greenhouse.io/newco/jobs/101",
    raw_text: "A standard backend engineering role with responsibilities and qualifications.",
    closes_at: (() => {
      const future = new Date();
      future.setUTCDate(future.getUTCDate() + 150);
      return future.toISOString().slice(0, 10);
    })(),
    evergreen: true,
  }), e);

  assert.equal(response.status, 201);
  const result = await response.json();
  assert.equal(result.discovered_board, "greenhouse:newco");
  assert.equal(result.listing.evergreen, undefined);
  const expectedExpiry = new Date(`${new Date().toISOString().slice(0, 10)}T00:00:00.000Z`);
  expectedExpiry.setUTCDate(expectedExpiry.getUTCDate() + 45);
  assert.equal(result.listing.expires_at, expectedExpiry.toISOString().slice(0, 10));
  assert.equal(JSON.parse(e.RELAY.m.get("board:greenhouse:newco")).company, "New Co");
});

test("an elapsed explicit close date rejects shared listings", async () => {
  const yesterday = new Date();
  yesterday.setUTCDate(yesterday.getUTCDate() - 1);
  const closesAt = yesterday.toISOString().slice(0, 10);
  const response = await relay.fetch(post("/v1/listings", {
    company_name: "Example Co",
    position_title: "Backend Engineer",
    raw_text: "A standard backend engineering role with responsibilities and qualifications.",
    closes_at: closesAt,
  }), env());

  assert.equal(response.status, 400);
  assert.equal((await response.json()).error.code, "listing_expired");
});

test("listing deadline survives scrubbing and takes precedence over a later supplied date", () => {
  const listing = readListing({ raw_text: "Application deadline: 2026-12-03", closes_at: "2026-12-19" });
  assert.equal(listing.closes_at, "2026-12-03");
  assert.equal(safeHttpsUrl("https://bit.ly./abc", 100), "");
  assert.deepEqual(readBoards({ boards: ["greenhouse:login", "lever:token:extra"] }), []);
});

test("oversized relay submissions are rejected before calling GitHub", async () => {
  const calls = fakeFetch({});
  const response = await relay.fetch(post("/v1/listings", { raw_text: "x".repeat(200 * 1024) }), env());
  assert.equal(response.status, 400);
  assert.equal(calls.length, 0);
});

test("publication retries rejected writes and PR creation without losing or duplicating entries", async () => {
  const e = env();
  const id = "test-id";
  const raw_text = "é".repeat(20_000);
  for (const key of [id, "second", "third", "fourth"]) {
    e.RELAY.m.set(`listing:${key}`, JSON.stringify({ id: key, company_name: "Example", raw_text }));
  }
  let stored;
  let rejectWrite = true;
  let rejectPr = true;
  const calls = fakeFetch({
    "GET api.github.com/repos/owner/app/git/ref/heads/community-listings": () => [200, {}],
    "GET api.github.com/repos/owner/app/contents/data/community-listings.json": () => stored ? [200, stored] : [404, {}],
    "PUT api.github.com/repos/owner/app/contents/data/community-listings.json": (_url, init) => {
      if (rejectWrite) return [422, {}];
      stored = { content: JSON.parse(init.body).content, sha: "updated" };
      return [200, stored];
    },
    "GET api.github.com/repos/owner/app/pulls": () => [200, []],
    "GET api.github.com/repos/owner/app/compare": () => [200, { ahead_by: 1 }],
    "POST api.github.com/repos/owner/app/pulls": () => [rejectPr ? 422 : 201, {}],
    "GET api.github.com/repos/owner/app": () => [200, { default_branch: "main" }],
  });

  await assert.rejects(publishListings(e), /422/);
  assert.equal(e.RELAY.m.size, 4);
  rejectWrite = false;
  await assert.rejects(publishListings(e), /422/);
  assert.equal(e.RELAY.m.size, 4);
  rejectPr = false;
  await publishListings(e);
  assert.equal(e.RELAY.m.size, 0);
  assert.equal(calls.filter(call => call.key.startsWith("PUT ")).length, 2);
  const file = JSON.parse(Buffer.from(stored.content, "base64").toString("utf8"));
  assert.equal(file.listings.length, 4);
  assert.equal(file.listings[0].raw_text, raw_text);
});

test("a community catalog over the inline response limit is read by blob SHA", async () => {
  const calls = fakeFetch({
    "GET api.github.com/repos/owner/app/contents/data/community-listings.json": () =>
      [200, { type: "file", sha: "catalog-sha", encoding: "none", content: "" }],
    "GET api.github.com/repos/owner/app/git/blobs/catalog-sha": () =>
      [200, { encoding: "base64", content: btoa(JSON.stringify({ version: 1, listings: [] })) }],
  });
  const response = await relay.fetch(new Request("https://relay.test/v1/listings"), env());
  assert.equal(response.status, 200);
  assert.deepEqual(await response.json(), { version: 1, listings: [] });
  assert.equal(calls.length, 2);
});

test("metadata-only sharing omits text, rejects private URLs, and queues one listing without discovering a board", async () => {
  const calls = fakeFetch({
    "GET api.github.com/repos/owner/app/contents/data/community-listings.json": () => [200, {
      content: btoa(JSON.stringify({ version: 1, listings: [] })), sha: "listings",
    }],
  });
  const e = env();
  const listing = {
    metadata_only: true, company_name: "New Co", position_title: "Engineer",
    listing_url: "https://boards.greenhouse.io/newco/jobs/101",
    company_url: "https://example.org/other",
    raw_text: "Private description that must stay off the public catalog.",
  };
  const rejected = await relay.fetch(post("/v1/listings", { ...listing, listing_url: listing.listing_url + "?token=secret" }), e);
  assert.equal(rejected.status, 400);
  const response = await relay.fetch(post("/v1/listings", listing), e);
  assert.equal(response.status, 201);
  const body = await response.json();
  assert.equal(body.listing.raw_text, "");
  assert.equal(body.listing.company_url, "");
  assert.equal(body.listing.metadata_only, true);
  assert.equal(body.discovered_board, undefined);
  assert.equal(calls.length, 1);
  assert.equal([...e.RELAY.m.keys()].filter(key => key.startsWith("listing:")).length, 1);
  const duplicate = await relay.fetch(post("/v1/listings", listing), e);
  assert.deepEqual(await duplicate.json(), { status: "known", id: body.id });
});

test("plugin installs are counted anonymously, only for catalog plugins", async () => {
  fakeFetch({ "GET raw.githubusercontent.com/tlmcguire/fistbump-plugins/main/catalog.json": () => [200, { plugins: [{ id: "quick-navigation" }] }] });
  const e = env();
  const post = body => relay.fetch(new Request("https://r/v1/plugin-installs", { method: "POST", body: JSON.stringify(body) }), e);
  assert.equal((await (await post({ plugin_id: "quick-navigation", version: "1.1.0" })).json()).status, "counted");
  assert.equal((await (await post({ plugin_id: "quick-navigation", version: "1.1.0" })).json()).status, "counted");
  assert.equal((await (await post({ plugin_id: "made-up", version: "1.0.0" })).json()).status, "ignored");
  assert.equal((await post({ plugin_id: "Bad Id", version: "1" })).status, 422);
  const counts = await (await relay.fetch(new Request("https://r/v1/plugin-installs"), e)).json();
  assert.deepEqual(counts.plugins, { "quick-navigation": { installs: 2 } });
  assert.ok(![...e.RELAY.m.keys()].some(k => k.includes("1.1.0")), "no version or person data is stored per install");
});
