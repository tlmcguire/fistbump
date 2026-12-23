import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item109.js", import.meta.url), "utf8"));
test("item 109", () => { const f = window.Item109.isQuiet; assert.ok(f(30) === true); });
