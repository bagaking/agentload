package main

import (
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestProjectLiveProcessesAddsRoleEvidenceAndSummaries(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	processes := []snapshot.LiveProcess{
		{PID: 101, Tool: "codex", Command: "codex --thread-id main-session", CPUPercent: 2.5, MemoryBytes: 128 * 1024 * 1024, Elapsed: "00:02:00", HostApp: &snapshot.HostApp{PID: 900, Name: "Terminal", BundlePath: "Terminal.app"}},
		{PID: 102, Tool: "codex", Command: "codex --thread-id sub-session", CPUPercent: 1.25, MemoryBytes: 64 * 1024 * 1024, HostApp: &snapshot.HostApp{PID: 900, Name: "Terminal", BundlePath: "Terminal.app"}},
		{PID: 103, Tool: "claude", Command: "claude --session-id unknown-session", CPUPercent: 0.5, MemoryBytes: 32 * 1024 * 1024},
		{PID: 104, Tool: "codex", Command: "codex exec", CPUPercent: 0.75, MemoryBytes: 16 * 1024 * 1024},
	}
	sessions := []snapshot.LiveSession{
		{
			Tool:      "codex",
			SessionID: "main-session",
			Processes: map[int]struct{}{
				101: {},
			},
			Trace: &snapshot.SessionTrace{
				Tool:         "codex",
				SessionID:    "main-session",
				Project:      "alpha",
				ThreadSource: "user",
				FirstEvent:   now.Add(-2 * time.Minute),
				LastEvent:    now.Add(-20 * time.Second),
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
		{
			Tool:      "codex",
			SessionID: "sub-session",
			Processes: map[int]struct{}{
				102: {},
			},
			Trace: &snapshot.SessionTrace{
				Tool:         "codex",
				SessionID:    "sub-session",
				Project:      "alpha",
				ThreadSource: "subagent",
				FirstEvent:   now.Add(-2 * time.Minute),
				LastEvent:    now.Add(-15 * time.Second),
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
		{
			Tool:      "claude",
			SessionID: "unknown-session",
			Processes: map[int]struct{}{
				103: {},
			},
			Trace: &snapshot.SessionTrace{
				Tool:       "claude",
				SessionID:  "unknown-session",
				Project:    "beta",
				FirstEvent: now.Add(-2 * time.Minute),
				LastEvent:  now.Add(-10 * time.Minute),
			},
			Mapping: snapshot.LiveSessionMapping{CommandHint: true},
		},
	}
	sessionSnapshots := projectLiveSessions(observeSessions(sessions, nil, 90*time.Second, now), 90*time.Second)
	processSnapshots := projectLiveProcessesWithSessions(processes, sessions, sessionSnapshots, nil)

	mainProcess := requireLiveProcessSnapshot(t, processSnapshots, 101)
	if mainProcess.DisplayName != "codex" || mainProcess.MainSessions != 1 || mainProcess.SubagentSessions != 0 || mainProcess.UnknownRoleSessions != 0 || mainProcess.MappedActiveSessions != 1 {
		t.Fatalf("unexpected main process evidence: %#v", mainProcess)
	}
	if mainProcess.CPUPercent != 2.5 || mainProcess.MemoryBytes != 128*1024*1024 || mainProcess.Elapsed != "00:02:00" {
		t.Fatalf("unexpected main process resources: %#v", mainProcess)
	}
	if len(mainProcess.MappedSessionEvidence) != 1 || mainProcess.MappedSessionEvidence[0].Role != "main" {
		t.Fatalf("expected main session evidence, got %#v", mainProcess.MappedSessionEvidence)
	}

	subagentProcess := requireLiveProcessSnapshot(t, processSnapshots, 102)
	if subagentProcess.SubagentSessions != 1 || subagentProcess.MainSessions != 0 || subagentProcess.UnknownRoleSessions != 0 {
		t.Fatalf("unexpected subagent process evidence: %#v", subagentProcess)
	}

	unknownProcess := requireLiveProcessSnapshot(t, processSnapshots, 103)
	if unknownProcess.UnknownRoleSessions != 1 || unknownProcess.MainSessions != 0 || unknownProcess.SubagentSessions != 0 || unknownProcess.MappedActiveSessions != 0 {
		t.Fatalf("unexpected unknown-role process evidence: %#v", unknownProcess)
	}

	unmappedProcess := requireLiveProcessSnapshot(t, processSnapshots, 104)
	if unmappedProcess.MappedSessions != 0 || unmappedProcess.MainSessions != 0 || unmappedProcess.SubagentSessions != 0 || unmappedProcess.UnknownRoleSessions != 0 {
		t.Fatalf("unmapped process should not be assigned to role buckets: %#v", unmappedProcess)
	}

	runtimeSummary := buildRuntimeProcessSummary(processSnapshots)
	codexRuntime := requireRuntimeProcessSummary(t, runtimeSummary, "codex")
	if codexRuntime.PIDCount != 3 || codexRuntime.DirectSessions != 1 || codexRuntime.SubagentSessions != 1 || codexRuntime.UnknownRoleSessions != 0 || codexRuntime.UnmappedProcesses != 1 {
		t.Fatalf("unexpected codex runtime summary: %#v", codexRuntime)
	}
	if codexRuntime.CPUPercent != 4.5 || codexRuntime.MemoryBytes != 208*1024*1024 {
		t.Fatalf("unexpected codex runtime resources: %#v", codexRuntime)
	}
	claudeRuntime := requireRuntimeProcessSummary(t, runtimeSummary, "claude")
	if claudeRuntime.UnknownRoleSessions != 1 || claudeRuntime.DirectSessions != 0 || claudeRuntime.SubagentSessions != 0 {
		t.Fatalf("unexpected claude runtime summary: %#v", claudeRuntime)
	}
	hostSummary := buildHostAppProcessSummary(processSnapshots)
	terminal := requireHostAppProcessSummary(t, hostSummary, "Terminal:900")
	if terminal.PIDCount != 2 || terminal.DirectSessions != 1 || terminal.SubagentSessions != 1 || terminal.UnmappedProcesses != 0 {
		t.Fatalf("unexpected host summary: %#v", terminal)
	}
	if terminal.CPUPercent != 3.75 || terminal.MemoryBytes != 192*1024*1024 {
		t.Fatalf("unexpected host resources: %#v", terminal)
	}
	enrichedSessions := attachProcessResourcesToSessions(sessionSnapshots, processSnapshots)
	mainSession := requireLiveSessionSnapshot(t, enrichedSessions, "main-session")
	if mainSession.ProcessCPUPercent != 2.5 || mainSession.ProcessMemoryBytes != 128*1024*1024 {
		t.Fatalf("unexpected main session process resources: %#v", mainSession)
	}
}

func TestAttachProcessResourcesToSessionsDisclosesSharedProcesses(t *testing.T) {
	sessions := []snapshot.LiveSessionSnapshot{
		{Tool: "claude", SessionID: "shared-1"},
		{Tool: "claude", SessionID: "shared-2"},
		{Tool: "claude", SessionID: "shared-3"},
		{Tool: "codex", SessionID: "solo"},
	}
	processes := []snapshot.LiveProcessSnapshot{
		{
			PID:         100,
			Tool:        "claude",
			CPUPercent:  12.5,
			MemoryBytes: 1024,
			MappedSessionEvidence: []snapshot.ProcessSessionEvidence{
				{Tool: "claude", SessionID: "shared-1"},
				{Tool: "claude", SessionID: "shared-2"},
				{Tool: "claude", SessionID: "shared-3"},
			},
		},
		{
			PID:         200,
			Tool:        "codex",
			CPUPercent:  3.5,
			MemoryBytes: 512,
			MappedSessionEvidence: []snapshot.ProcessSessionEvidence{
				// Duplicate evidence rows for one session must not double-add.
				{Tool: "codex", SessionID: "solo"},
				{Tool: "codex", SessionID: "solo"},
			},
		},
	}

	out := attachProcessResourcesToSessions(sessions, processes)
	byID := map[string]snapshot.LiveSessionSnapshot{}
	for _, session := range out {
		byID[session.SessionID] = session
	}
	for _, id := range []string{"shared-1", "shared-2", "shared-3"} {
		session := byID[id]
		if session.ProcessCPUPercent != 12.5 || session.ProcessMemoryBytes != 1024 {
			t.Fatalf("session %q should keep full per-session attribution, got cpu=%v mem=%v", id, session.ProcessCPUPercent, session.ProcessMemoryBytes)
		}
		if session.SharedProcessCount != 1 {
			t.Fatalf("session %q should disclose 1 shared process, got %d", id, session.SharedProcessCount)
		}
	}
	solo := byID["solo"]
	if solo.ProcessCPUPercent != 3.5 || solo.ProcessMemoryBytes != 512 {
		t.Fatalf("solo session resources added more than once: cpu=%v mem=%v", solo.ProcessCPUPercent, solo.ProcessMemoryBytes)
	}
	if solo.SharedProcessCount != 0 {
		t.Fatalf("solo session should not report shared processes, got %d", solo.SharedProcessCount)
	}
}
