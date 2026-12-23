import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item128.js", import.meta.url), "utf8"));
test("item 128", () => { const f = window.Item128.syncDecision; assert.ok(f("2026-12-23","2026-12-22") === "upload"); });
