import assert from "node:assert/strict";
import { setImmediate } from "node:timers/promises";
import test from "node:test";
import { trajectoryRPC, trajectoryFailure, watchTrajectoryAccess } from "../src/knowledge/trajectoryApi.ts";

const allowed = { enabled: true, authorized: true, preference_gap: false };
const disabled = { ...allowed, enabled: false };

function observe(t, fetch) {
  let wake;
  globalThis.window = Object.assign(new EventTarget(), {
    setTimeout(callback) { wake = callback; return 1; },
    clearTimeout() { wake = undefined; },
  });
  globalThis.document = new EventTarget();
  t.mock.method(globalThis, "fetch", fetch);
  const states = [];
  const observer = watchTrajectoryAccess((access, error) => states.push(error || access));
  t.after(() => {
    observer.stop();
    delete globalThis.window;
    delete globalThis.document;
  });
  return { ...observer, states, poll: () => wake() };
}

test("an open reader rechecks external revocation, sleeps while hidden and rechecks on return", async t => {
  let access = allowed;
  const reader = observe(t, async () => Response.json(access));
  await setImmediate();
  access = disabled;
  reader.poll();
  await setImmediate();
  assert.deepEqual(reader.states, [allowed, disabled]);

  access = allowed;
  window.dispatchEvent(new Event("focus"));
  await setImmediate();
  document.hidden = true;
  reader.poll();
  await setImmediate();
  assert.deepEqual(reader.states, [allowed, disabled, allowed]);
  document.hidden = false;
  access = disabled;
  document.dispatchEvent(new Event("visibilitychange"));
  await setImmediate();
  assert.deepEqual(reader.states.at(-1), disabled);
});

test("RPC denial closes the reader and a late permission check cannot restore access", async t => {
  const late = Promise.withResolvers();
  let first = true;
  const reader = observe(t, async url => {
    if (url === "/api/rpc") return Response.json({ error: { code: -32003, message: "denied" } });
    if (!first) return late.promise;
    first = false;
    return Response.json(allowed);
  });
  await setImmediate();
  const waiting = reader.check();
  await assert.rejects(trajectoryRPC("traj.query", {}), err => trajectoryFailure(err) === "access_denied");
  late.resolve(Response.json(allowed));
  await waiting;
  assert.deepEqual(reader.states, [allowed, "access_denied"]);
});

test("HTTP rejection, including a non-JSON 403, invalidates access until a fresh check", async t => {
  const reader = observe(t, async url => url === "/api/rpc" ? new Response("denied", { status: 403 }) : Response.json(allowed));
  await setImmediate();
  await assert.rejects(trajectoryRPC("traj.get", {}), err => trajectoryFailure(err) === "access_denied");
  await reader.check();
  reader.stop();
  window.dispatchEvent(new Event("focus"));
  await setImmediate();
  assert.deepEqual(reader.states, [allowed, "access_denied", allowed]);
});
