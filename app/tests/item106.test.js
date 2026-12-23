import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item106.js", import.meta.url), "utf8"));
test("item 106", () => { const f = window.Item106.topGap; assert.ok(f({rust:3,go:1}) === "rust"); });
