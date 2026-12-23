import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item131.js", import.meta.url), "utf8"));
test("item 131", () => { const f = window.Item131.parseQuery; assert.ok(f("go AND site:acme.com").has_and === true); });
