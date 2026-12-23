import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item132.js", import.meta.url), "utf8"));
test("item 132", () => { const f = window.Item132.templateFor; assert.ok(f("") === "default"); });
