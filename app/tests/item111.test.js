import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item111.js", import.meta.url), "utf8"));
test("item 111", () => { const f = window.Item111.linkReference; assert.ok(f("Ada","42") === "Ada:42"); });
