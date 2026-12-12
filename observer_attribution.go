package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"agentload/internal/snapshot"
)

type projectAttributionObservation struct {
	Project    string
	Source     string
	Confidence string
	Reasons    []string
}

func observeProjectAttribution(session snapshot.LiveSession) projectAttributionObservation {
	if project, source, reason := traceProjectAttribution(session.Trace); project != "" {
		return projectAttributionObservation{
			Project:    project,
			Source:     source,
			Confidence: projectAttributionConfidence(source),
			Reasons:    []string{reason},
		}
	}
	reasons := []string{}
	if project, reason := configRootProjectAttribution(session.Path); project != "" {
		return projectAttributionObservation{
			Project:    project,
			Source:     "config_root_parent",
			Confidence: projectAttributionConfidence("config_root_parent"),
			Reasons:    []string{reason},
		}
	} else if reason != "" {
		reasons = append(reasons, reason)
	}
	if session.Trace == nil || trustedTraceProjectName(session.Trace.Project) == "" {
		reasons = append(reasons, "no parsed transcript cwd/project evidence")
	}
	// Last resort: the running process's own working directory. Weaker than any
	// transcript evidence — the process may have been started anywhere — so it
	// is only reached once every transcript source above has come up empty, and
	// it reports itself as low confidence.
	if project := trustedPathProjectName(session.ProcessCwd); project != "" {
		return projectAttributionObservation{
			Project:    project,
			Source:     "process_cwd",
			Confidence: projectAttributionConfidence("process_cwd"),
			Reasons:    append(reasons, "no transcript evidence; fell back to the running process working directory"),
		}
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "no trusted local project evidence")
	}
	return projectAttributionObservation{
		Source:     "unassigned",
		Confidence: projectAttributionConfidence("unassigned"),
		Reasons:    uniqueSortedStrings(reasons),
	}
}

func traceProjectAttribution(trace *snapshot.SessionTrace) (project, source, reason string) {
	if trace == nil {
		return "", "", ""
	}
	project = trustedTraceProjectName(trace.Project)
	if project == "" {
		return "", "", ""
	}
	source = strings.TrimSpace(trace.ProjectSource)
	if source == "" {
		source = "transcript_project"
	}
	switch source {
	case "transcript_project":
		return project, source, "parsed transcript provided an explicit project name"
	case "transcript_cwd":
		return project, source, "parsed transcript cwd resolved to the project directory"
	case "transcript_path":
		return project, source, "project derived from the transcript storage path"
	case "config_root_parent":
		return project, source, "fell back to the parent of the local config root"
	default:
		return project, "transcript_project", "parsed transcript provided project evidence"
	}
}

func configRootProjectAttribution(path string) (project, reason string) {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." || path == string(filepath.Separator) {
		return "", ""
	}
	for _, marker := range []string{".codex", ".claude", ".trae/cli"} {
		var root string
		if marker == ".trae/cli" {
			root = traeRootFromPath(path)
		} else {
			root = configRootFromPath(path, marker)
		}
		if root == "" {
			continue
		}
		parent := filepath.Dir(root)
		if name := trustedPathProjectName(parent); name != "" {
			return name, fmt.Sprintf("fell back to the parent of the local %s config root", marker)
		}
		return "", configRootUnassignedReason(marker, parent)
	}
	if isGenericTemporaryPath(path) {
		return "", "generic temporary path does not identify a project"
	}
	return "", ""
}

func trustedTraceProjectName(name string) string {
	name = strings.TrimSpace(name)
	switch strings.ToLower(name) {
	case "", "unknown", "unassigned":
		return ""
	default:
		return name
	}
}

func trustedPathProjectName(path string) string {
	name, _ := pathProjectName(path)
	return name
}

func pathProjectName(path string) (string, string) {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." || path == string(filepath.Separator) {
		return "", "path is empty or root"
	}
	path = normalizeProjectAttributionPath(path)
	if parent := strings.ToLower(filepath.Base(filepath.Dir(path))); parent == "users" || parent == "home" || parent == "profiles" {
		return "", "path is anchored under a home/global directory"
	}
	name := strings.TrimSpace(filepath.Base(path))
	if name == "" || name == "." || name == string(filepath.Separator) || strings.HasPrefix(name, ".") {
		return "", "path does not end in a stable project directory"
	}
	switch strings.ToLower(name) {
	case "sessions", "archived_sessions", "projects", "tmp", "unknown", "unassigned":
		return "", fmt.Sprintf("path ends in generic directory %q", name)
	default:
		return name, ""
	}
}

func normalizeProjectAttributionPath(path string) string {
	if mainRepo, _, _ := resolveRepoBoundary(path); mainRepo != "" {
		return mainRepo
	}
	if mainRepo, _ := resolvePathWorktree(path); mainRepo != "" {
		return mainRepo
	}
	parts := strings.Split(filepath.Clean(path), string(filepath.Separator))
	for i, part := range parts {
		if part != ".benchmark" || i == 0 {
			continue
		}
		prefix := strings.Join(parts[:i], string(filepath.Separator))
		if filepath.IsAbs(path) {
			return string(filepath.Separator) + strings.TrimPrefix(prefix, string(filepath.Separator))
		}
		return prefix
	}
	return path
}

// resolveRepoBoundary walks up from path to the repository that owns it and
// reports that repository's root. A worktree is owned by its main repo (the
// gitdir points into <main>/.git/worktrees/<name>), so worktrees roll up to the
// project body and carry their own name/branch for display. A plain
// subdirectory (a monorepo's packages/core, a flowlens/backend) resolves to the
// repo root with no worktree name, so attribution no longer lands on whatever
// directory the agent happened to cd into.
// repoBoundaryMemo caches resolveRepoBoundary by directory. The walk is pure
// filesystem inspection of a path's ancestors, and a refresh resolves the same
// handful of cwds once per parsed transcript line — tens of thousands of
// identical walks, which profiled as 54% of total CPU in one snapshot refresh.
//
// The TTL is what keeps this honest: the answer changes when a user runs
// `git init` in an ancestor, so the memo must expire rather than pin the
// attribution for the life of the process. It is short enough that a new repo
// is picked up within one refresh cycle.
var repoBoundaryMemo = struct {
	sync.Mutex
	entries map[string]repoBoundaryResult
}{entries: map[string]repoBoundaryResult{}}

type repoBoundaryResult struct {
	root, worktree, branch string
	at                     time.Time
}

const (
	repoBoundaryMemoTTL     = 30 * time.Second
	repoBoundaryMemoMaxSize = 4096
)

func resolveRepoBoundary(path string) (repoRoot, worktreeName, branchName string) {
	current := filepath.Clean(strings.TrimSpace(path))
	if current == "" || current == "." {
		return "", "", ""
	}
	now := time.Now()
	repoBoundaryMemo.Lock()
	if hit, ok := repoBoundaryMemo.entries[current]; ok && now.Sub(hit.at) < repoBoundaryMemoTTL {
		repoBoundaryMemo.Unlock()
		return hit.root, hit.worktree, hit.branch
	}
	repoBoundaryMemo.Unlock()

	root, worktree, branch := walkRepoBoundary(current)

	repoBoundaryMemo.Lock()
	// Distinct cwds are few, so this only grows under something pathological.
	// Dropping everything is fine: the memo is an accelerator, not state.
	if len(repoBoundaryMemo.entries) >= repoBoundaryMemoMaxSize {
		repoBoundaryMemo.entries = map[string]repoBoundaryResult{}
	}
	repoBoundaryMemo.entries[current] = repoBoundaryResult{root: root, worktree: worktree, branch: branch, at: now}
	repoBoundaryMemo.Unlock()
	return root, worktree, branch
}

func walkRepoBoundary(current string) (repoRoot, worktreeName, branchName string) {
	// A repo nested more than this deep under its own root is not a case worth
	// paying stat() calls for on every session.
	for depth := 0; depth < 24; depth++ {
		if current == string(filepath.Separator) || current == filepath.Dir(current) {
			return "", "", ""
		}
		gitPath := filepath.Join(current, ".git")
		stat, err := os.Stat(gitPath)
		if err == nil && stat.IsDir() {
			return current, "", ""
		}
		if err == nil && !stat.IsDir() {
			if main, name, branch := readGitWorktreeLink(current, gitPath); main != "" {
				return main, name, branch
			}
			// A .git file that is not a worktree link still marks a repo root.
			return current, "", ""
		}
		current = filepath.Dir(current)
	}
	return "", "", ""
}

// readGitWorktreeLink reads a worktree's `.git` link file and resolves the main
// repository, the worktree's name and its checked-out branch.
func readGitWorktreeLink(worktreePath, gitFilePath string) (mainRepoPath, worktreeName, branchName string) {
	data, err := os.ReadFile(gitFilePath)
	if err != nil {
		return "", "", ""
	}
	content := strings.TrimSpace(string(data))
	if !strings.HasPrefix(content, "gitdir:") {
		return "", "", ""
	}
	gitdir := strings.TrimSpace(strings.TrimPrefix(content, "gitdir:"))
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Clean(filepath.Join(worktreePath, gitdir))
	}
	const wtMarker = "/.git/worktrees/"
	idx := strings.Index(gitdir, wtMarker)
	if idx == -1 {
		return "", "", ""
	}
	mainRepoPath = gitdir[:idx]
	worktreeName = filepath.Base(gitdir)
	if headData, err := os.ReadFile(filepath.Join(gitdir, "HEAD")); err == nil {
		headContent := strings.TrimSpace(string(headData))
		branchName = strings.TrimPrefix(headContent, "ref: refs/heads/")
	}
	return mainRepoPath, worktreeName, branchName
}

func resolvePathWorktree(path string) (mainRepoPath, worktreeName string) {
	parts := strings.Split(filepath.Clean(path), string(filepath.Separator))
	for i, part := range parts {
		if (part == ".worktrees" || part == "worktrees") && i > 0 && i+1 < len(parts) {
			mainRepo := strings.Join(parts[:i], string(filepath.Separator))
			if filepath.IsAbs(path) && !strings.HasPrefix(mainRepo, string(filepath.Separator)) {
				mainRepo = string(filepath.Separator) + mainRepo
			}
			return mainRepo, parts[i+1]
		}
		if part == ".claude" && i+2 < len(parts) && parts[i+1] == "worktrees" && i > 0 {
			mainRepo := strings.Join(parts[:i], string(filepath.Separator))
			if filepath.IsAbs(path) && !strings.HasPrefix(mainRepo, string(filepath.Separator)) {
				mainRepo = string(filepath.Separator) + mainRepo
			}
			return mainRepo, parts[i+2]
		}
	}
	return "", ""
}

func configRootUnassignedReason(marker, parent string) string {
	_, reason := pathProjectName(parent)
	switch {
	case strings.Contains(reason, "home/global directory"):
		return fmt.Sprintf("local %s config root is anchored under a home/global directory, so project stays unassigned", marker)
	case reason != "":
		return fmt.Sprintf("parent of the local %s config root is generic, so project stays unassigned", marker)
	default:
		return fmt.Sprintf("local %s config root parent was not trusted, so project stays unassigned", marker)
	}
}

func isGenericTemporaryPath(path string) bool {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || path == "." || path == string(filepath.Separator) {
		return false
	}
	for _, prefix := range []string{"/tmp", "/private/tmp", "/var/tmp", "/var/folders", "/private/var/folders"} {
		if path == prefix || strings.HasPrefix(path, prefix+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func projectAttributionSourceRank(source string) int {
	switch source {
	case "transcript_project":
		return 5
	case "transcript_cwd":
		return 4
	case "transcript_path":
		return 3
	case "config_root_parent":
		return 2
	case "process_cwd":
		return 2
	case "unassigned":
		return 1
	default:
		return 0
	}
}

func projectAttributionConfidence(source string) string {
	switch source {
	case "transcript_project", "transcript_cwd":
		return "high"
	case "transcript_path":
		return "medium"
	case "config_root_parent", "process_cwd", "unassigned":
		return "low"
	default:
		return "low"
	}
}

func projectAttributionConfidenceForProject(project string) string {
	return projectAttributionConfidence(projectAttributionSourceForProject(project))
}

func projectAttributionSourceForProject(project string) string {
	switch strings.ToLower(strings.TrimSpace(project)) {
	case "", "unassigned":
		return "unassigned"
	default:
		return "transcript_project"
	}
}

func buildProjectAttributionSourceSummary(counts map[string]int) []snapshot.AttributionSourceCountSnapshot {
	order := []string{"transcript_project", "transcript_cwd", "transcript_path", "config_root_parent", "process_cwd", "unassigned"}
	out := make([]snapshot.AttributionSourceCountSnapshot, 0, len(order))
	for _, source := range order {
		if count := counts[source]; count > 0 {
			out = append(out, snapshot.AttributionSourceCountSnapshot{
				Source: source,
				Count:  count,
			})
		}
	}
	return out
}

func projectAttributionStrengthCount(counts map[string]int) int {
	strengths := map[string]struct{}{}
	for _, source := range []string{"transcript_project", "transcript_cwd", "transcript_path", "config_root_parent", "unassigned"} {
		if counts[source] <= 0 {
			continue
		}
		strengths[projectAttributionConfidence(source)] = struct{}{}
	}
	return len(strengths)
}

func buildProjectAttributionReasons(counts map[string]int) []string {
	reasons := []string{}
	if counts["config_root_parent"] > 0 {
		reasons = append(reasons, fmt.Sprintf("%d sessions rely on config-root parent fallback", counts["config_root_parent"]))
	}
	if counts["transcript_path"] > 0 {
		reasons = append(reasons, fmt.Sprintf("%d sessions derive project from transcript storage paths", counts["transcript_path"]))
	}
	if counts["unassigned"] > 0 {
		reasons = append(reasons, fmt.Sprintf("%d sessions stayed unassigned", counts["unassigned"]))
	}
	if projectAttributionStrengthCount(counts) > 1 {
		reasons = append(reasons, "project attribution mixes multiple evidence strengths")
	}
	return uniqueSortedStrings(reasons)
}
