import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item121.js", import.meta.url), "utf8"));
test("item 121", () => { const f = window.Item121.toUTC; assert.ok(f("09:00","America/New_York") === "09:00@America/New_York"); });
