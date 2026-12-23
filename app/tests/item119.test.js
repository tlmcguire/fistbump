import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item119.js", import.meta.url), "utf8"));
test("item 119", () => { const f = window.Item119.orderBlocks; assert.ok(f(["close","greeting"])[0] === "greeting"); });
