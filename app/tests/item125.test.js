import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item125.js", import.meta.url), "utf8"));
test("item 125", () => { const f = window.Item125.isDemo; assert.ok(f("demo:1") === true); });
