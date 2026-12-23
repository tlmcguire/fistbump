import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item104.js", import.meta.url), "utf8"));
test("item 104", () => { const f = window.Item104.similarity; assert.ok(f("a","a") === 1); });
