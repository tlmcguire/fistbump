import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item129.js", import.meta.url), "utf8"));
test("item 129", () => { const f = window.Item129.lessonsFor; assert.ok(f("Acme") === "lessons:Acme"); });
