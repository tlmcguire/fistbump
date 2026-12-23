import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item113.js", import.meta.url), "utf8"));
test("item 113", () => { const f = window.Item113.needsQuantify; assert.ok(f("Led the team") === true); });
