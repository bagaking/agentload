package trajectory

import (
	"agentload/internal/snapshot"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func workspaceFixture(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	inside := write("inside.jsonl", codexRecord("turn_context", map[string]any{"turn_id": "t1", "cwd": "/work/app/api/"})+request("deploy inside"))
	sibling := write("sibling.jsonl", codexRecord("turn_context", map[string]any{"turn_id": "t1", "cwd": "/work/application"})+request("deploy sibling"))
	unrecorded := write("unrecorded.jsonl", request("deploy unrecorded"))
	s := New(func(context.Context) SourceSet {
		return SourceSet{Sources: []Source{
			{Agent: "codex", Path: inside, NativeID: "inside", Decoder: CodexDecoder{}},
			{Agent: "codex", Path: sibling, NativeID: "sibling", Decoder: CodexDecoder{}},
			{Agent: "codex", Path: unrecorded, NativeID: "unrecorded", Decoder: CodexDecoder{}},
		}, Coverage: coverage("fixture")}
	})
	t.Cleanup(func() { _ = s.Close() })
	searchTestPreparedQuery(t, s, snapshot.TrajectorySelector{Text: "deploy"})
	return s
}

func TestTrajectoryWorkspaceSelectsRecordedDirectoryAndDescendants(t *testing.T) {
	s := workspaceFixture(t)
	for _, q := range []snapshot.TrajectorySelector{
		{Workspace: "/work/app", Count: true},
		{Workspace: "/work/app/", Text: "deploy", Count: true},
		{Workspace: "/work/app/api", Text: "deploy", Count: true},
	} {
		result, err := s.Query(context.Background(), q)
		if err != nil || len(result.Sessions) != 1 || result.MatchedTotal == nil || *result.MatchedTotal != 1 {
			t.Fatal("workspace selected the wrong sessions", q, result.Sessions, err)
		}
		if got := result.Sessions[0]; got.NativeID != "inside" || got.WorkingDirectory != "/work/app/api" {
			t.Fatal("workspace session lost its recorded directory", got)
		}
		if !slices.Contains(result.Coverage.Gaps, "workspace_unrecorded") {
			t.Fatal("a session without a recorded directory was silently excluded", result.Coverage.Gaps)
		}
		if result.WatchCursor != "" {
			t.Fatal("workspace query advertised a watch it cannot serve")
		}
	}
	events, err := s.Query(context.Background(), snapshot.TrajectorySelector{Collection: "events", Workspace: "/work/app", Text: "deploy"})
	if err != nil || len(events.Events) != 1 || events.Events[0].Text != "deploy inside" {
		t.Fatal("workspace event search crossed projects", events.Events, err)
	}
	all, err := s.Query(context.Background(), snapshot.TrajectorySelector{Text: "deploy"})
	if err != nil || len(all.Sessions) != 3 || slices.Contains(all.Coverage.Gaps, "workspace_unrecorded") {
		t.Fatal("unscoped search changed", all.Sessions, all.Coverage.Gaps, err)
	}
	for _, session := range all.Sessions {
		if session.NativeID == "unrecorded" && session.WorkingDirectory != "" {
			t.Fatal("invented a working directory", session)
		}
	}
}

func TestTrajectoryWorkspaceRejectsRelativeAndUnsupportedCollections(t *testing.T) {
	s := workspaceFixture(t)
	if _, err := s.Query(context.Background(), snapshot.TrajectorySelector{Workspace: "work/app"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("relative workspace accepted", err)
	}
	ws := snapshot.TrajectorySelector{Workspace: "/work/app"}
	calls := map[string]func() error{
		"entities": func() error {
			q := ws
			q.Collection = "entities"
			_, err := s.Query(context.Background(), q)
			return err
		},
		"knowledge": func() error {
			q := ws
			q.Collection = "knowledge"
			_, err := s.Query(context.Background(), q)
			return err
		},
		"actors":    func() error { _, err := s.QueryActors(context.Background(), ws); return err },
		"relations": func() error { _, err := s.QueryRelations(context.Background(), ws); return err },
		"contexts":  func() error { _, err := s.QueryContexts(context.Background(), ws); return err },
		"attention": func() error { _, err := s.QueryAttention(context.Background(), ws); return err },
		"watch": func() error {
			_, err := s.Watch(context.Background(), snapshot.TrajectoryWatchParams{Selector: ws})
			return err
		},
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrInvalid) {
			t.Fatal(name, "silently ignored a workspace selector", err)
		}
	}
}
