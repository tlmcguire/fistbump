import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item122.js", import.meta.url), "utf8"));
test("item 122", () => { const f = window.Item122.suggest; assert.ok(f("go",2) === "go (seen 2)"); });
