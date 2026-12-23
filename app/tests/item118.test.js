import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item118.js", import.meta.url), "utf8"));
test("item 118", () => { const f = window.Item118.familyFor; assert.ok(f("Backend Engineer") === "engineer"); });
