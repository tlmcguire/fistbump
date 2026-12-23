import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item124.js", import.meta.url), "utf8"));
test("item 124", () => { const f = window.Item124.cultureFlags; assert.ok(f("fast-paced team").length === 1); });
