package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestObserveProjectAttributionUsesTrustedEvidenceOnly(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	root := t.TempDir()
	projectCodexRoot := filepath.Join(root, "agentload", ".codex")
	projectLaneRoot := filepath.Join(projectCodexRoot, ".codexl", "asagent", "lane")
	homeCodexRoot := filepath.Join(root, "Users", "alice", ".codex")
	claudeProjectsRoot := filepath.Join(root, "Users", "alice", ".claude", "projects", "encoded-project")
	for _, dir := range []string{
		filepath.Join(projectCodexRoot, "sessions"),
		projectLaneRoot,
		filepath.Join(homeCodexRoot, "sessions"),
		claudeProjectsRoot,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	cases := []struct {
		name           string
		session        snapshot.LiveSession
		wantProject    string
		wantSource     string
		wantConfidence string
		wantReasons    []string
	}{
		{
			name: "trace project wins",
			session: snapshot.LiveSession{
				Tool:      "codex",
				SessionID: "trace-project",
				Path:      "fixtures/rollout-2026-06-28T10-00-00-trace-project.jsonl",
				Processes: map[int]struct{}{1: {}},
				Trace: &snapshot.SessionTrace{
					Project:       "alpha",
					ProjectSource: "transcript_cwd",
					FirstEvent:    now.Add(-2 * time.Minute),
					LastEvent:     now.Add(-time.Minute),
				},
			},
			wantProject:    "alpha",
			wantSource:     "transcript_cwd",
			wantConfidence: "high",
			wantReasons:    []string{"parsed transcript cwd resolved to the project directory"},
		},
		{
			name: "project root from codex config",
			session: snapshot.LiveSession{
				Tool:      "codex",
				SessionID: "root-project",
				Path:      filepath.Join(projectCodexRoot, "sessions", "root-project.jsonl"),
				Processes: map[int]struct{}{2: {}},
			},
			wantProject:    "agentload",
			wantSource:     "config_root_parent",
			wantConfidence: "low",
			wantReasons:    []string{"fell back to the parent of the local .codex config root"},
		},
		{
			name: "project root from codex lane storage",
			session: snapshot.LiveSession{
				Tool:      "codex",
				SessionID: "lane-project",
				Path:      filepath.Join(projectLaneRoot, "events.jsonl"),
				Processes: map[int]struct{}{3: {}},
			},
			wantProject:    "agentload",
			wantSource:     "config_root_parent",
			wantConfidence: "low",
			wantReasons:    []string{"fell back to the parent of the local .codex config root"},
		},
		{
			name: "home codex root stays unassigned",
			session: snapshot.LiveSession{
				Tool:      "codex",
				SessionID: "home-project",
				Path:      filepath.Join(homeCodexRoot, "sessions", "home-project.jsonl"),
				Processes: map[int]struct{}{4: {}},
			},
			wantProject:    "",
			wantSource:     "unassigned",
			wantConfidence: "low",
			wantReasons:    []string{"home/global directory"},
		},
		{
			name: "claude projects anchor stays unassigned",
			session: snapshot.LiveSession{
				Tool:      "claude",
				SessionID: "claude-project",
				Path:      filepath.Join(claudeProjectsRoot, "events.jsonl"),
				Processes: map[int]struct{}{5: {}},
			},
			wantProject:    "",
			wantSource:     "unassigned",
			wantConfidence: "low",
			wantReasons:    []string{"home/global directory"},
		},
		{
			name: "tmp parent stays unassigned",
			session: snapshot.LiveSession{
				Tool:      "codex",
				SessionID: "tmp-project",
				Path:      filepath.Join(os.TempDir(), "rollout-2026-06-28T10-00-00-tmp-project.jsonl"),
				Processes: map[int]struct{}{6: {}},
			},
			wantProject:    "",
			wantSource:     "unassigned",
			wantConfidence: "low",
			wantReasons:    []string{"generic temporary path does not identify a project"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := observeProjectAttribution(tc.session)
			if got.Project != tc.wantProject {
				t.Fatalf("expected project %q, got %q", tc.wantProject, got.Project)
			}
			if got.Source != tc.wantSource {
				t.Fatalf("expected source %q, got %q", tc.wantSource, got.Source)
			}
			if got.Confidence != tc.wantConfidence {
				t.Fatalf("expected confidence %q, got %q", tc.wantConfidence, got.Confidence)
			}
			for _, reason := range tc.wantReasons {
				if !slices.ContainsFunc(got.Reasons, func(item string) bool { return strings.Contains(item, reason) }) {
					t.Fatalf("expected reason containing %q, got %#v", reason, got.Reasons)
				}
			}
		})
	}
}

func TestSetTraceProjectPathNormalizesBenchmarkWorkspace(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(
		root,
		"agentic-controlbook-benchmark",
		".benchmark",
		"evaluation",
		"run-001",
		"cases",
		"example-case",
		"workspace",
	)
	trace := &snapshot.SessionTrace{}
	setTraceProjectPath(trace, workspace, "transcript_cwd")
	if trace.Project != "agentic-controlbook-benchmark" {
		t.Fatalf("expected benchmark workspace to attribute to outer project, got %q", trace.Project)
	}
	if trace.ProjectSource != "transcript_cwd" {
		t.Fatalf("expected transcript_cwd source, got %q", trace.ProjectSource)
	}
}

func TestSetTraceProjectPathNormalizesGitWorktree(t *testing.T) {
	root := t.TempDir()
	mainRepo := filepath.Join(root, "flowlens")
	wtDir := filepath.Join(mainRepo, ".worktrees", "wt-feature-branch")
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatalf("mkdir wt: %v", err)
	}
	gitdir := filepath.Join(mainRepo, ".git", "worktrees", "wt-feature-branch")
	if err := os.MkdirAll(gitdir, 0o755); err != nil {
		t.Fatalf("mkdir gitdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, ".git"), []byte("gitdir: "+gitdir+"\n"), 0o644); err != nil {
		t.Fatalf("write .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitdir, "HEAD"), []byte("ref: refs/heads/feature/login-v2\n"), 0o644); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}

	trace := &snapshot.SessionTrace{}
	setTraceProjectPath(trace, wtDir, "transcript_cwd")
	if trace.Project != "flowlens" {
		t.Fatalf("expected project %q, got %q", "flowlens", trace.Project)
	}
	if trace.Worktree != "wt-feature-branch" {
		t.Fatalf("expected worktree %q, got %q", "wt-feature-branch", trace.Worktree)
	}
	if trace.Branch != "feature/login-v2" {
		t.Fatalf("expected branch %q, got %q", "feature/login-v2", trace.Branch)
	}
}

// A real trae session cd'd from its worktree into an mktemp'd audit sandbox
// (/tmp/flowlens-audit-<sha>.RjqnPR) and back. Both cwds arrive as
// transcript_cwd, so the scratch one won by recency and split the worktree's
// traffic onto a project named after the temp directory.
func TestSetTraceProjectPathKeepsRepoProjectOverLaterScratchCWD(t *testing.T) {
	root := t.TempDir()
	mainRepo := filepath.Join(root, "flowlens")
	wtDir := filepath.Join(mainRepo, ".worktrees", "flowlens-v2-analysis-cost")
	gitdir := filepath.Join(mainRepo, ".git", "worktrees", "flowlens-v2-analysis-cost")
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatalf("mkdir wt: %v", err)
	}
	if err := os.MkdirAll(gitdir, 0o755); err != nil {
		t.Fatalf("mkdir gitdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, ".git"), []byte("gitdir: "+gitdir+"\n"), 0o644); err != nil {
		t.Fatalf("write .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitdir, "HEAD"), []byte("ref: refs/heads/perf/v2-analysis-cost\n"), 0o644); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}
	scratch := filepath.Join(os.TempDir(), "flowlens-audit-bea26d8c.RjqnPR")

	trace := &snapshot.SessionTrace{}
	setTraceProjectPath(trace, wtDir, "transcript_cwd")
	setTraceProjectPath(trace, scratch, "transcript_cwd")

	if trace.Project != "flowlens" {
		t.Fatalf("expected scratch cwd to leave project %q intact, got %q", "flowlens", trace.Project)
	}
	if trace.Worktree != "flowlens-v2-analysis-cost" {
		t.Fatalf("expected worktree %q, got %q", "flowlens-v2-analysis-cost", trace.Worktree)
	}
	if trace.Branch != "perf/v2-analysis-cost" {
		t.Fatalf("expected branch %q, got %q", "perf/v2-analysis-cost", trace.Branch)
	}

	// With nothing else known, a scratch cwd is still the only evidence there is.
	bare := &snapshot.SessionTrace{}
	setTraceProjectPath(bare, scratch, "transcript_cwd")
	if bare.Project != "flowlens-audit-bea26d8c.RjqnPR" {
		t.Fatalf("expected scratch cwd to name the project when nothing else does, got %q", bare.Project)
	}

	// A repo-less cwd outside the temp roots is a real working directory
	// (agentmux scratch topics), and still corrects a weaker storage-path guess.
	plain := &snapshot.SessionTrace{}
	setTraceProjectPath(plain, filepath.Join(root, "topic--launcher--abc"), "transcript_path")
	setTraceProjectPath(plain, filepath.Join(root, "agentmux", "scratch", "topic--launcher--abc"), "transcript_cwd")
	if plain.Project != "topic--launcher--abc" {
		t.Fatalf("expected repo-less non-temp cwd to attribute normally, got %q", plain.Project)
	}
}

// Codex emits tool-payload cwds as file:// URLs (1422 files in the local corpus
// carry one). The scheme made every os.Stat in the repo-boundary walk miss, so a
// worktree stopped rolling up to its main repo and its directory name became a
// project row of its own, alongside the same name as a worktree under the repo.
func TestSetTraceProjectPathResolvesFileURLWorktreeToItsRepo(t *testing.T) {
	root := t.TempDir()
	mainRepo := filepath.Join(root, "flowlens")
	wtDir := filepath.Join(root, "farm", "workspaces", "flowlens-v2-budget-roster")
	gitdir := filepath.Join(mainRepo, ".git", "worktrees", "flowlens-v2-budget-roster")
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatalf("mkdir wt: %v", err)
	}
	if err := os.MkdirAll(gitdir, 0o755); err != nil {
		t.Fatalf("mkdir gitdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, ".git"), []byte("gitdir: "+gitdir+"\n"), 0o644); err != nil {
		t.Fatalf("write .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitdir, "HEAD"), []byte("ref: refs/heads/integration/v2-budget\n"), 0o644); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}

	for _, cwd := range []string{wtDir, "file://" + wtDir, "file://localhost" + wtDir} {
		trace := &snapshot.SessionTrace{}
		setTraceProjectPath(trace, cwd, "transcript_cwd")
		if trace.Project != "flowlens" {
			t.Fatalf("cwd %q: expected project %q, got %q", cwd, "flowlens", trace.Project)
		}
		if trace.Worktree != "flowlens-v2-budget-roster" {
			t.Fatalf("cwd %q: expected worktree %q, got %q", cwd, "flowlens-v2-budget-roster", trace.Worktree)
		}
		if trace.Branch != "integration/v2-budget" {
			t.Fatalf("cwd %q: expected branch %q, got %q", cwd, "integration/v2-budget", trace.Branch)
		}
	}

	// A non-file scheme is not a local path and must not be mangled into one.
	remote := &snapshot.SessionTrace{}
	setTraceProjectPath(remote, "https://example.com/flowlens/deploy", "transcript_cwd")
	if remote.Project != "deploy" {
		t.Fatalf("expected non-file URL to keep its existing basename handling, got %q", remote.Project)
	}
}

// A worktree belongs to the project body; a plain subdirectory resolves to the
// repo root rather than to whatever directory the agent happened to sit in.
func TestResolveRepoBoundaryRollsWorktreesIntoTheProject(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "flowlens")
	gitDir := filepath.Join(repo, ".git")
	wtGitDir := filepath.Join(gitDir, "worktrees", "wt-f-001")
	worktree := filepath.Join(repo, ".worktrees", "wt-f-001")
	for _, dir := range []string{wtGitDir, filepath.Join(repo, "backend", "cmd"), worktree} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(wtGitDir, "HEAD"), []byte("ref: refs/heads/feat/x\n"), 0o644); err != nil {
		t.Fatalf("write worktree HEAD: %v", err)
	}
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: "+wtGitDir+"\n"), 0o644); err != nil {
		t.Fatalf("write worktree link: %v", err)
	}

	for _, tc := range []struct {
		name     string
		path     string
		wantRoot string
		wantWT   string
		wantBr   string
	}{
		{"repo root", repo, repo, "", ""},
		{"monorepo subdir", filepath.Join(repo, "backend", "cmd"), repo, "", ""},
		{"worktree", worktree, repo, "wt-f-001", "feat/x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotRoot, gotWT, gotBr := resolveRepoBoundary(tc.path)
			if gotRoot != tc.wantRoot || gotWT != tc.wantWT || gotBr != tc.wantBr {
				t.Fatalf("resolveRepoBoundary(%s) = (%q, %q, %q), want (%q, %q, %q)",
					tc.path, gotRoot, gotWT, gotBr, tc.wantRoot, tc.wantWT, tc.wantBr)
			}
			if name := trustedPathProjectName(tc.path); name != "flowlens" {
				t.Fatalf("trustedPathProjectName(%s) = %q, want flowlens", tc.path, name)
			}
		})
	}
}

func TestResolveRepoBoundaryMemoExpiresSoNewReposAreSeen(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "project", "deep", "nested")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// No repo yet: the honest answer is "not in a repo", and it gets memoized.
	if got, _, _ := resolveRepoBoundary(dir); got != "" {
		t.Fatalf("unexpected repo root before git init: %q", got)
	}

	repo := filepath.Join(root, "project")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A memo that never expired would pin the stale "no repo" answer forever,
	// leaving every session in this tree permanently unattributed. Age the entry
	// past its TTL the way wall-clock would.
	repoBoundaryMemo.Lock()
	for path, entry := range repoBoundaryMemo.entries {
		entry.at = entry.at.Add(-2 * repoBoundaryMemoTTL)
		repoBoundaryMemo.entries[path] = entry
	}
	repoBoundaryMemo.Unlock()

	if got, _, _ := resolveRepoBoundary(dir); got != repo {
		t.Fatalf("repo created after the memo was warmed was not picked up: got %q, want %q", got, repo)
	}
}
