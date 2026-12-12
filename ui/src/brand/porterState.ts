import type { Snapshot } from "../types/snapshot";
import { currentRecentMovementCount, snapshotHumanReviewSessions } from "../lib/metricSemantics";

export type PorterState = "scan" | "review" | "gap" | "work" | "idle";

export type PorterReading = {
  state: PorterState;
  reviewCount: number;
  movementCount: number;
  // The readouts are from an older snapshot (or there is none) because the
  // latest refresh is incomplete or failed. The pose and status must say so.
  stale: boolean;
};

// The pose only projects existing signals: review from backend needs_review,
// movement from the active burst count, staleness from the refresh error.
// Incomplete scans never reach here; the snapshot controller keeps them
// pending and can retain the last complete readouts while scanning.
export function porterReading(snapshot: Snapshot | null, pending: boolean, error: string | null): PorterReading {
  if (!snapshot) return { state: pending ? "scan" : "gap", reviewCount: 0, movementCount: 0, stale: !pending };
  const reviewCount = snapshotHumanReviewSessions(snapshot).length;
  const movementCount = currentRecentMovementCount(snapshot.current);
  const stale = Boolean(error) || pending;
  let state: PorterState = "idle";
  if (pending) state = "scan";
  else if (stale) state = "gap";
  else if (reviewCount > 0) state = "review";
  else if (movementCount > 0) state = "work";
  return { state, reviewCount, movementCount, stale };
}
