import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item123.js", import.meta.url), "utf8"));
test("item 123", () => { const f = window.Item123.estimateBand; assert.ok(f(100000)[0] === 80000); });
