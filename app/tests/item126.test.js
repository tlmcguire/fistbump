import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item126.js", import.meta.url), "utf8"));
test("item 126", () => { const f = window.Item126.queueOrder; assert.ok(f(["a","b"])[1] === "b"); });
