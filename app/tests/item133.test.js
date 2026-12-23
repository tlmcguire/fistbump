import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item133.js", import.meta.url), "utf8"));
test("item 133", () => { const f = window.Item133.resolveShortcut; assert.ok(f("save",{save:"Ctrl+S"}) === "Ctrl+S"); });
