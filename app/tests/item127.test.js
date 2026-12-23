import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item127.js", import.meta.url), "utf8"));
test("item 127", () => { const f = window.Item127.needsYou; assert.ok(f("2026-12-31") === true); });
