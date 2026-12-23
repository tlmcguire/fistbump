import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item114.js", import.meta.url), "utf8"));
test("item 114", () => { const f = window.Item114.translate; assert.ok(f("hi","ja",{en:{hi:"Hello"}}) === "Hello"); });
