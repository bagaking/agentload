import type { Snapshot } from "../types/snapshot";

export function isPartial(snapshot: Snapshot): boolean {
  return Boolean(snapshot.transcript_stats?.coverage_incomplete || snapshot.process_stats?.incomplete);
}

export async function requestSlot(interval: number): Promise<string> {
  const url = interval ? `/api/refresh?interval_ms=${interval}` : "/api/refresh";
  const response = await fetch(url, { method: "POST" });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  const { refresh_slot_id } = await response.json();
  if (!refresh_slot_id || typeof refresh_slot_id !== "string") throw new Error("Missing refresh_slot_id");
  return refresh_slot_id;
}

// The server can coalesce a request into an already displayed slot. Only a
// complete snapshot acknowledges a slot. A retry after failure rechecks it.
export async function waitForSlot(
  target: string,
  current: () => string,
  read: () => Promise<void>,
  shouldContinue: () => boolean = () => true,
  sleep: (delay: number) => Promise<void> = delay => new Promise(resolve => setTimeout(resolve, delay)),
) {
  if (current() === target) return;
  for (const delay of [500, 1_000, 2_000, 4_000, 8_000]) {
    await sleep(delay);
    if (!shouldContinue()) return;
    await read();
    if (current() === target) return;
  }
  throw new Error("refreshTimeout");
}
