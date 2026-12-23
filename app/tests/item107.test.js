import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item107.js", import.meta.url), "utf8"));
test("item 107", () => { const f = window.Item107.bias; assert.ok(f(3,1) === 0.75); });
