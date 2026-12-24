import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item99.js", import.meta.url), "utf8"));
test("item 99", () => { const f = window.Item99.shouldCountTo; assert.ok(f("applications") === true); });
