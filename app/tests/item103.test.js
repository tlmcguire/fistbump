import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item103.js", import.meta.url), "utf8"));
test("item 103", () => { const f = window.Item103.isScam; assert.ok(f("pay a training fee","x@gmail.com") === true); });
