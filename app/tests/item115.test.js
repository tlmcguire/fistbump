import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item115.js", import.meta.url), "utf8"));
test("item 115", () => { const f = window.Item115.poseFor; assert.ok(f("interview") === "countdown"); });
