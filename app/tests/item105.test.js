import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item105.js", import.meta.url), "utf8"));
test("item 105", () => { const f = window.Item105.isStalled; assert.ok(f(21) === true); });
