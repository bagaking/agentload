package trajectory

import (
	"agentload/internal/snapshot"
	"encoding/json"
	"strconv"
	"strings"
)

// A continuation may change page size. Every other selector field, including
// count mode, is bound to the collection's revision and cursor namespace.
func queryPageStart(q snapshot.TrajectorySelector, namespace, revision string) (int, string, error) {
	cursor := q.Cursor
	q.Cursor, q.Limit = "", 0
	selector, _ := json.Marshal(q)
	prefix := namespace + "." + revision + "." + digest(selector)
	start, err := cursorOffset(cursor, prefix, 0)
	return start, prefix, err
}

// Entity and knowledge projections have their own bounded revision space.
func cursorOffset(cursor, prefix string, maxOffset int) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	key, offset, found := strings.Cut(cursor, ":")
	if !found || key != prefix || strings.Contains(offset, ":") {
		return 0, ErrStale
	}
	start, err := strconv.Atoi(offset)
	if err != nil || start < 0 || maxOffset > 0 && start > maxOffset {
		return 0, ErrInvalid
	}
	return start, nil
}
