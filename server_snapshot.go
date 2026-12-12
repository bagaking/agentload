package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"agentload/internal/httpencoding"
	"agentload/internal/snapshot"
)

func (a *trayApp) handleSnapshotAPI(w http.ResponseWriter, r *http.Request) {
	// The refresh slot decides the ETag, so conditional requests can short-circuit
	// before the sanitize pass runs.
	snap, ok := a.snapshotForInternalUse(r.Context())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Vary", "Accept-Encoding")
	if !ok {
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_ = json.NewEncoder(w).Encode(snapshot.Snapshot{})
		return
	}
	wantsGzip := httpencoding.AcceptsGzip(r.Header.Get("Accept-Encoding"))
	if wantsGzip {
		w.Header().Set("Content-Encoding", "gzip")
	}
	if snap.RefreshSlotID != "" {
		w.Header().Set("X-Refresh-Slot-ID", snap.RefreshSlotID)
	}
	cache := &a.clientCache
	if snap.RefreshSlotID == "" || snapshotScanAborted(r.Context(), snap) {
		// A partial scan and its completed retry may share the same slot and
		// timestamp. Never validate or store the partial response as complete.
		cache = &snapshotResponseCache{}
		w.Header().Set("Cache-Control", "no-store")
	} else {
		tag := strconv.Quote(snap.RefreshSlotID)
		w.Header().Set("ETag", tag)
		if etagListMatches(r.Header.Get("If-None-Match"), tag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	payload, err := cache.payload(snap, wantsGzip)
	if err != nil {
		w.Header().Del("ETag")
		w.Header().Del("Content-Encoding")
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "snapshot encoding failed", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(payload)
}

// Both representations belong to one immutable snapshot. Encoding holds only
// this cache's lock, so simultaneous polls share work without blocking refresh.
type snapshotResponseCache struct {
	mu                sync.Mutex
	slot, generatedAt string
	json, gzip        []byte
}

func (c *snapshotResponseCache) payload(snap snapshot.Snapshot, compress bool) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.json == nil || c.slot != snap.RefreshSlotID || c.generatedAt != snap.GeneratedAt {
		raw, err := json.Marshal(sanitizeSnapshotForClient(snap))
		if err != nil {
			return nil, err
		}
		c.slot, c.generatedAt = snap.RefreshSlotID, snap.GeneratedAt
		c.json, c.gzip = append(raw, '\n'), nil
	}
	if !compress {
		return c.json, nil
	}
	if c.gzip == nil {
		c.gzip = httpencoding.Gzip(c.json)
	}
	return c.gzip, nil
}

func etagListMatches(header, expected string) bool {
	for _, item := range strings.Split(header, ",") {
		item = strings.TrimSpace(item)
		if item == "*" || item == expected {
			return true
		}
	}
	return false
}

func (a *trayApp) snapshotForClient(ctx context.Context) snapshot.Snapshot {
	snap, ok := a.snapshotForInternalUse(ctx)
	if !ok {
		return snapshot.Snapshot{}
	}
	return sanitizeSnapshotForClient(snap)
}

func (a *trayApp) snapshotForInternalUse(ctx context.Context) (snapshot.Snapshot, bool) {
	if a == nil {
		return snapshot.Snapshot{}, false
	}
	if cached, ok := a.cachedSnapshot(); ok {
		if cached.RefreshSlotID == "" {
			cached.RefreshSlotID = a.refreshSlotID(time.Now())
		}
		return cached, true
	}
	if a.observer == nil {
		return snapshot.Snapshot{}, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, clampDuration(a.cfg.Lookback/10, 45*time.Second, 5*time.Minute))
	defer cancel()
	// Bind the slot before scanning, as the tray does. A slow cold read must
	// not claim the next refresh slot just because it finished after a tick.
	slotID := a.refreshSlotID(time.Now())
	fresh := a.observer.Snapshot(ctx)
	fresh.RefreshSlotID = slotID
	if reason := snapshotAbortReason(ctx, fresh); reason != "" {
		// Serve the partial result to this caller only; committing it would
		// record undercounted history samples and cache incomplete state.
		a.recordLifecycle(lifecycleEventFromSnapshot("snapshot_aborted", reason, fresh))
		return fresh, true
	}
	return a.rememberSnapshot(fresh), true
}
