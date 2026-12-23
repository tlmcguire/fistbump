import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item101.js", import.meta.url), "utf8"));
test("item 101", () => { const f = window.Item101.ringThickness; assert.ok(f(true) === 3); });
