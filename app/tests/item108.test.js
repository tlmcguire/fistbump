import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item108.js", import.meta.url), "utf8"));
test("item 108", () => { const f = window.Item108.applyTemplate; assert.ok(f([]).length === 4); });
