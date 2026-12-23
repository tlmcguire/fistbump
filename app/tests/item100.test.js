import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item100.js", import.meta.url), "utf8"));
test("item 100", () => { const f = window.Item100.cueVolume; assert.ok(f("undo") === 0.2); });
