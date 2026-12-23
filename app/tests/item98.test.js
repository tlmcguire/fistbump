import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item98.js", import.meta.url), "utf8"));
test("item 98", () => { const f = window.Item98.escapeLayer; assert.ok(f(["menu","dialog"]) === "dialog"); });
