import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item112.js", import.meta.url), "utf8"));
test("item 112", () => { const f = window.Item112.daysLeft; assert.ok(f("2099-01-01") > 0); });
