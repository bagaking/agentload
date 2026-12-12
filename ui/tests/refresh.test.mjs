import assert from "node:assert/strict";
import test from "node:test";
import { isPartial, requestSlot, waitForSlot } from "../src/snapshot/refresh.ts";

test("only global scan gaps keep the snapshot pending", () => {
  assert.ok(isPartial({ process_stats: { incomplete: true } }));
  assert.ok(isPartial({ transcript_stats: { coverage_incomplete: true } }));
  assert.equal(isPartial({ transcript_stats: { errors: ["one unreadable source"] } }), false);
});

test("an automatic refresh acknowledges only the requested slot and stops when hidden", async () => {
  let slot = "a";
  let reads = 0;
  const delays = [];
  const refresh = (target, visible) => waitForSlot(target, () => slot,
    async () => { if (++reads === 2) slot = "b"; }, () => visible, async ms => delays.push(ms));
  await refresh("b", true);
  assert.deepEqual(delays, [500, 1000]);
  await refresh("b", true);
  assert.equal(delays.length, 2);
  await refresh("c", false);
  assert.equal(reads, 2);
});

test("a manual refresh keeps waiting across dismissal", async () => {
  let slot = "a";
  await waitForSlot("b", () => slot, async () => { slot = "b"; }, undefined, async () => {});
  assert.equal(slot, "b");
});

test("timeouts and network failures reach the caller instead of implying a successful refresh", async () => {
  const run = read => waitForSlot("b", () => "a", read, () => true, async () => {});
  await assert.rejects(run(async () => {}), /refreshTimeout/);
  await assert.rejects(run(async () => { throw Error("HTTP 503"); }), /HTTP 503/);
});

test("the refresh API requires an explicit slot and honors the selected cadence", async t => {
  const call = t.mock.method(globalThis, "fetch", async () => Response.json({ refresh_slot_id: "s" }));
  assert.equal(await requestSlot(60000), "s");
  assert.deepEqual(call.mock.calls[0].arguments, ["/api/refresh?interval_ms=60000", { method: "POST" }]);
  call.mock.mockImplementation(async () => Response.json({}));
  await assert.rejects(requestSlot(0), /refresh_slot_id/);
  assert.equal(call.mock.calls[1].arguments[0], "/api/refresh");
});
