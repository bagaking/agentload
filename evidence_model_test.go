package main

import (
	"testing"

	"agentload/internal/snapshot"
)

func requireLiveSession(t *testing.T, sessions []snapshot.LiveSession, sessionID string) snapshot.LiveSession {
	t.Helper()
	for _, session := range sessions {
		if session.SessionID == sessionID {
			return session
		}
	}
	t.Fatalf("missing live session %s", sessionID)
	return snapshot.LiveSession{}
}

func requireLiveSessionSnapshot(t *testing.T, sessions []snapshot.LiveSessionSnapshot, sessionID string) snapshot.LiveSessionSnapshot {
	t.Helper()
	for _, session := range sessions {
		if session.SessionID == sessionID {
			return session
		}
	}
	t.Fatalf("missing live session snapshot %s", sessionID)
	return snapshot.LiveSessionSnapshot{}
}

func requireLiveProcessSnapshot(t *testing.T, processes []snapshot.LiveProcessSnapshot, pid int) snapshot.LiveProcessSnapshot {
	t.Helper()
	for _, process := range processes {
		if process.PID == pid {
			return process
		}
	}
	t.Fatalf("missing live process snapshot %d", pid)
	return snapshot.LiveProcessSnapshot{}
}

func requireRuntimeProcessSummary(t *testing.T, items []snapshot.ProcessRuntimeSummary, key string) snapshot.ProcessRuntimeSummary {
	t.Helper()
	for _, item := range items {
		if item.Key == key {
			return item
		}
	}
	t.Fatalf("missing runtime process summary %s", key)
	return snapshot.ProcessRuntimeSummary{}
}

func requireHostAppProcessSummary(t *testing.T, items []snapshot.HostAppProcessSummary, key string) snapshot.HostAppProcessSummary {
	t.Helper()
	for _, item := range items {
		if item.Key == key {
			return item
		}
	}
	t.Fatalf("missing host app process summary %s", key)
	return snapshot.HostAppProcessSummary{}
}

func requireProjectSnapshot(t *testing.T, projects []snapshot.ProjectSnapshot, projectName string) snapshot.ProjectSnapshot {
	t.Helper()
	for _, project := range projects {
		if project.Project == projectName {
			return project
		}
	}
	t.Fatalf("missing project snapshot %s", projectName)
	return snapshot.ProjectSnapshot{}
}

func requireCandidateWorkitem(t *testing.T, items []snapshot.CandidateWorkitemSnapshot, project, tool, freshness string) snapshot.CandidateWorkitemSnapshot {
	t.Helper()
	for _, item := range items {
		if item.Project == project && item.Tool == tool && item.FreshnessBucket == freshness {
			return item
		}
	}
	t.Fatalf("missing candidate workitem for %s/%s/%s", project, tool, freshness)
	return snapshot.CandidateWorkitemSnapshot{}
}

func requireRiskSignal(t *testing.T, signals []snapshot.RiskSignalSnapshot, kind string) snapshot.RiskSignalSnapshot {
	t.Helper()
	for _, signal := range signals {
		if signal.Kind == kind {
			return signal
		}
	}
	t.Fatalf("missing risk signal %s", kind)
	return snapshot.RiskSignalSnapshot{}
}

func requireNoRiskSignal(t *testing.T, signals []snapshot.RiskSignalSnapshot, kind string) {
	t.Helper()
	for _, signal := range signals {
		if signal.Kind == kind {
			t.Fatalf("unexpected risk signal %s: %#v", kind, signal)
		}
	}
}
