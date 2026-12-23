import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item102.js", import.meta.url), "utf8"));
test("item 102", () => { const f = window.Item102.isAITrainer; assert.ok(f("Train AI models") === true); });
