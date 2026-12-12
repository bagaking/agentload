import assert from "node:assert/strict";
import test from "node:test";
import { parseRoute, sessionOfEvent } from "../src/workbench/routeModel.ts";
import { workbenchQuery } from "../src/lib/host.ts";

test("an event link selects its own session, even if the URL carries a conflicting trace", () => {
  const event = "e.src.rev.11.2.digest";
  const q = "tool:grep a+b & 结果";
  const query = workbenchQuery({ tab: "traces", trace: "s.other.rev", event, q });
  assert.deepEqual(parseRoute(query), { tab: "traces", trace: "s.src.rev", event, q });
});

test("empty and malformed IDs never reach the trace reader", () => {
  for (const id of ["e..rev.1.2.digest", "s.src.rev", "e.src.rev.1.2.", ""]) {
    assert.equal(sessionOfEvent(id), undefined);
  }
  const route = parseRoute("?tab=invalid&trace=s..rev&event=bad");
  assert.equal(route.tab, "traces");
  assert.equal(route.trace, undefined);
  assert.equal(route.event, undefined);
});

test("live and knowledge links drop unrelated trace state", () => {
  assert.deepEqual(parseRoute("?tab=live&trace=s.x.y&q=word"), { tab: "live" });
  assert.deepEqual(parseRoute("?tab=knowledge&trace=s.x.y&q=word"), { tab: "knowledge", q: "word" });
});
