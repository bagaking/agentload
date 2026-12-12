package trajectory

import (
	"agentload/internal/snapshot"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

func (f *sourceStore) checkpoints(ctx context.Context) (map[string]sourceCheckpoint, error) {
	rows, err := f.db.QueryContext(ctx, "SELECT id,generation,checkpoint,missing FROM sources WHERE active=1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]sourceCheckpoint{}
	for rows.Next() {
		var id, generation string
		var body []byte
		var missing bool
		if err = rows.Scan(&id, &generation, &body, &missing); err != nil {
			return nil, err
		}
		c, err := f.decodeCheckpoint(id, body, maxRecordBytes)
		if err != nil {
			return nil, err
		}
		if generation != c.Generation {
			return nil, ErrStale
		}
		if missing {
			c.Missing = true
		}
		out[id] = c
	}
	return out, rows.Err()
}

// Removal denies access without discarding the last identity/recovery evidence.
func (f *sourceStore) prune(ctx context.Context, allowed map[string]bool, checkpoints map[string]sourceCheckpoint) error {
	if checkpoints == nil {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var removed []string
	for id, c := range checkpoints {
		if !allowed[id] && !c.Missing {
			removed = append(removed, id)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	return f.write(ctx, uint64(len(removed))*4096+128*1024, func(tx *sql.Tx) error {
		for _, id := range removed {
			c := checkpoints[id]
			c.Missing = true
			gap(&c.Coverage, "source_missing")
			raw, err := json.Marshal(c)
			if err != nil {
				return err
			}
			body, err := encodeSourceValue(raw)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE sources SET missing=1,checkpoint=? WHERE id=? AND active=1", body, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (f *sourceStore) advanceReadiness(ctx context.Context, st *sourceState, p sourceReadiness) (sourceReadiness, error) {
	if !p.complete || p.generation != st.Generation {
		return p, errStorageMigration
	}
	if p.count >= st.checkpoint.EventCount {
		return p, nil
	}
	facts, err := f.readinessFacts(ctx, st, p)
	if err != nil {
		return p, err
	}
	if len(facts) == 0 {
		return p, ErrStale
	}
	bytes := 0
	for i, fact := range facts {
		if i >= searchBatchEvents || bytes > 0 && bytes+fact.size > searchBatchBytes {
			break
		}
		bytes += fact.size
		p.count++
		p.offset, p.block = fact.offset, fact.block
		if fact.event.EntityCoverage != nil && !fact.event.EntityCoverage.Complete {
			p.entityGaps++
		}
	}
	if p.count > st.checkpoint.EventCount {
		return p, ErrStale
	}
	if err = ctx.Err(); err != nil {
		return p, err
	}
	// The read quantum bounds verification. Once verified, preserve this one
	// bounded frontier even if its deadline expires during the durable commit.
	commitCtx := context.WithoutCancel(ctx)
	err = f.write(commitCtx, 128*1024, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(commitCtx, "UPDATE sources SET search_count=?,search_offset=?,search_block=?,search_entity_gaps=? WHERE id=? AND generation=? AND active=1 AND missing=0", p.count, p.offset, p.block, p.entityGaps, st.ID, st.Generation)
		return err
	})
	return p, err
}

// The operation lock pins the store from preparation through the last reader.
// Keep the committed frontiers local to this call: both coverage and matching
// must use the same source generations. Background recovery scopes its read
// to one source, while a foreground search reads the catalog once.
func (s *Service) prepareSearch(ctx context.Context, states []*sourceState, scope string, cov *snapshot.TrajectoryCoverage) (map[string]sourceReadiness, error) {
	ready, err := s.store.readinessScope(ctx, scope)
	if err != nil {
		return nil, err
	}
	ordered := append([]*sourceState(nil), states...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	start := sort.Search(len(ordered), func(i int) bool { return ordered[i].ID > s.searchAfter })
	// At most one bounded unit per call. The soft deadline only controls
	// starting work. Finish an in-flight range with the caller's cancellation.
	deadline := time.Now().Add(25 * time.Millisecond)
	for n := range ordered {
		if !time.Now().Before(deadline) {
			break
		}
		st := ordered[(start+n)%len(ordered)]
		p := ready[st.ID]
		if p.generation != st.Generation || !p.complete {
			continue
		}
		s.searchAfter = st.ID
		switch {
		case p.count < st.checkpoint.EventCount:
			p, err = s.store.advanceReadiness(ctx, st, p)
		case !p.audited(st):
			var pending bool
			pending, err = s.store.auditSource(ctx, st)
			if !pending && err == nil {
				p.verifiedSize, p.verifiedMtime = st.Info.Size(), st.Info.ModTime().UnixNano()
			}
		default:
			continue
		}
		switch {
		case err == nil:
			ready[st.ID] = p
		case errors.Is(err, errQuerySourceChanged):
			gap(cov, "source_changed_during_query:"+st.ID)
		case !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
			return nil, err
		}
		break
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	searchCoverage(states, ready, cov)
	return ready, nil
}

func (p sourceReadiness) audited(st *sourceState) bool {
	return p.verifiedSize == st.Info.Size() && p.verifiedMtime == st.Info.ModTime().UnixNano()
}

func searchCoverage(states []*sourceState, ready map[string]sourceReadiness, cov *snapshot.TrajectoryCoverage) {
	if cov.Index != nil {
		progress := *cov.Index
		progress.SearchableEvents, progress.SearchableSources = 0, 0
		cov.Index = &progress
	}
	for _, st := range states {
		p := ready[st.ID]
		valid := st.Generation != "" && p.generation == st.Generation && p.complete && p.count >= 0 && p.count <= st.checkpoint.EventCount
		if valid && !p.audited(st) {
			gap(cov, "source_audit_pending")
		}
		if !valid || p.count < st.checkpoint.EventCount {
			gap(cov, "search_index_pending")
			gap(cov, "index_pending")
		}
		if valid && cov.Index != nil {
			cov.Index.SearchableEvents += p.count
			if p.count == st.checkpoint.EventCount && st.checkpoint.Offset == st.Info.Size() {
				cov.Index.SearchableSources++
			}
		}
	}
}
