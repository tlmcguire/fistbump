import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item130.js", import.meta.url), "utf8"));
test("item 130", () => { const f = window.Item130.trackFor; assert.ok(f("senior backend") === "backend"); });
