import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
global.window = {};
eval(readFileSync(new URL("../renderer/js/item120.js", import.meta.url), "utf8"));
test("item 120", () => { const f = window.Item120.mapRow; assert.ok(f({company:"Acme",title:"Eng"}) === "Acme|Eng"); });
