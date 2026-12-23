import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item110.js", import.meta.url), "utf8"));
test("item 110", () => { const f = window.Item110.counterRange; assert.ok(f(120000,110000)[1] === 120000); });
