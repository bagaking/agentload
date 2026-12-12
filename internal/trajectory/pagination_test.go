package trajectory

import (
	"agentload/internal/snapshot"
	"errors"
	"strconv"
	"testing"
)

func TestTrajectoryPaginationBindsSelectorAndRevision(t *testing.T) {
	q := snapshot.TrajectorySelector{Collection: "events", Text: "needle", Limit: 2}
	_, prefix, err := queryPageStart(q, "search", "first")
	if err != nil {
		t.Fatal(err)
	}
	q.Cursor, q.Limit = prefix+":2", 12
	if n, next, err := queryPageStart(q, "search", "first"); err != nil || n != 2 || next != prefix {
		t.Fatal("a new page size invalidated the same search", n, next, err)
	}
	for _, tc := range []struct{ family, revision string }{{"query", "first"}, {"search", "second"}} {
		if _, _, err := queryPageStart(q, tc.family, tc.revision); !errors.Is(err, ErrStale) {
			t.Fatal("cursor escaped its original scope", tc, err)
		}
	}
	q.Workspace = "/another"
	if _, _, err := queryPageStart(q, "search", "first"); !errors.Is(err, ErrStale) {
		t.Fatal("cursor crossed workspaces", err)
	}
}

func TestTrajectoryPaginationKeepsProjectionBounds(t *testing.T) {
	for _, limit := range []int{maxEntityProjection, maxKnowledgeRecords + maxExperienceCandidates} {
		if start, err := cursorOffset("rev:"+strconv.Itoa(limit), "rev", limit); err != nil || start != limit {
			t.Fatal("last offset rejected", limit, err)
		}
		for _, offset := range []string{"-1", "bad", strconv.Itoa(limit + 1)} {
			if _, err := cursorOffset("rev:"+offset, "rev", limit); !errors.Is(err, ErrInvalid) {
				t.Fatal("invalid projection offset accepted", offset, err)
			}
		}
	}
}
