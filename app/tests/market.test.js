import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
// market.js is a browser IIFE; load it with stubs and exercise the pure line builder.
global.window = {};
global.window.FistBumpAPI = {market: {signals: async () => ({mapped: true, seasonality: "S", demand: "D", compensation: "C"})}};
eval(readFileSync(new URL("../renderer/js/market.js", import.meta.url), "utf8"));
test("market lines drop empty and unmapped", () => {
  assert.deepEqual(global.window.Market.lines({mapped: true, seasonality: "S", demand: "", compensation: "C"}), ["S", "C"]);
  assert.deepEqual(global.window.Market.lines({mapped: false}), []);
  assert.deepEqual(global.window.Market.lines(null), []);
});
