import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item134.js", import.meta.url), "utf8"));
test("item 134", () => { const f = window.Item134.verbosity; assert.ok(f("quiet") === 0); });
