import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item117.js", import.meta.url), "utf8"));
test("item 117", () => { const f = window.Item117.modelFor; assert.ok(f("triage") === "fast"); });
