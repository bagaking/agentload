package trajectory

import (
	"agentload/internal/snapshot"
	"slices"
	"strings"
	"testing"
	"time"
)

func decodeCursorTest(t *testing.T, raw string) []snapshot.TrajectoryEvent {
	t.Helper()
	events, err := (CursorDecoder{}).Decode([]byte(raw), DecodeContext{SessionID: "local-session"})
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestCursorTurnTimestampKeepsTheRecordedZone(t *testing.T) {
	for _, tc := range []struct{ tag, want string }{
		{"Monday, Oct 12, 2026, 10:20 PM (UTC+8)", "2026-10-12T14:20:00Z"},
		{"Monday, Oct 12, 2026, 10:20 PM (UTC-5)", "2026-10-13T03:20:00Z"},
		{"Monday, Oct 12, 2026, 10:20 PM (UTC+5:30)", "2026-10-12T16:50:00Z"},
		{"Monday, Oct 12, 2026, 10:20 PM (UTC)", "2026-10-12T22:20:00Z"},
	} {
		at, rest, ok := CursorTurnTimestamp("<timestamp>" + tc.tag + "</timestamp>\n<user_query>\nfix it\n</user_query>")
		if !ok || at.Format(time.RFC3339) != tc.want || !strings.HasPrefix(rest, "<user_query>") {
			t.Fatalf("%s: got %s %q %t", tc.tag, at.Format(time.RFC3339), rest, ok)
		}
	}
	for _, text := range []string{
		"<timestamp>Monday, Oct 12, 2026, 10:20 PM (UTC+15)</timestamp>",
		"<timestamp>Monday, Oct 12, 2026, 10:20 PM</timestamp>",
		"<timestamp>soon</timestamp>",
		"quoted <timestamp>Monday, Oct 12, 2026, 10:20 PM (UTC+8)</timestamp>",
		"no tag at all",
	} {
		if _, rest, ok := CursorTurnTimestamp(text); ok || rest != text {
			t.Fatalf("%q yielded a guessed time or changed text: %q %t", text, rest, ok)
		}
	}
}

func TestCursorDecoderTimesOnlyUserTurns(t *testing.T) {
	user := decodeCursorTest(t, `{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Monday, Oct 12, 2026, 10:20 PM (UTC+8)</timestamp>\n<user_query>\nfix it\n</user_query>"}]}}`)
	if len(user) != 1 || user[0].Role != "user" || user[0].Kind != "text" || user[0].Text != "fix it" || user[0].SessionID != "local-session" {
		t.Fatalf("user turn not decoded: %+v", user)
	}
	if user[0].Timestamp == nil || user[0].Timestamp.Format(time.RFC3339) != "2026-10-12T14:20:00Z" || !slices.Contains(user[0].Omissions, "cursor_timestamp_minute_precision") {
		t.Fatalf("user turn time or its precision lost: %+v", user[0])
	}
	assistant := decodeCursorTest(t, `{"role":"assistant","message":{"content":[{"type":"text","text":"Checking."},{"type":"tool_use","name":"Shell","input":{"command":"go test ./..."}}]}}`)
	if len(assistant) != 2 || assistant[0].Kind != "text" || assistant[0].Text != "Checking." {
		t.Fatalf("assistant text lost: %+v", assistant)
	}
	call := assistant[1]
	if call.Kind != "tool_call" || call.Tool == nil || call.Tool.Name != "Shell" || call.Tool.CallID != "" || string(call.Tool.Arguments) != `{"command":"go test ./..."}` {
		t.Fatalf("tool call lost or given an invented id: %+v", call)
	}
	for _, e := range assistant {
		if e.Timestamp != nil || !slices.Contains(e.Omissions, "cursor_timestamp_unavailable") {
			t.Fatalf("assistant step was given a time Cursor never recorded: %+v", e)
		}
	}
	if !slices.Contains(call.Omissions, "cursor_call_id_unavailable") {
		t.Fatalf("missing call id not declared: %+v", call)
	}
	untagged := decodeCursorTest(t, `{"role":"user","message":{"content":[{"type":"text","text":"<user_query>raw</user_query>"},{"type":"text","text":"<timestamp>Monday, Oct 12, 2026, 10:20 PM (UTC+8)</timestamp>"}]}}`)
	if untagged[0].Timestamp != nil || untagged[0].Text != "raw" || !slices.Contains(untagged[0].Omissions, "cursor_timestamp_unavailable") {
		t.Fatalf("a later text block was read as the turn time: %+v", untagged)
	}
}

func TestCursorDecoderAbnormalTurnEndAndUnknownShapes(t *testing.T) {
	for status, kind := range map[string]string{"error": "turn_completed", "aborted": "turn_aborted"} {
		e := decodeCursorTest(t, `{"type":"turn_ended","status":"`+status+`","error":"connection lost"}`)[0]
		if e.Kind != kind || e.Outcome != status || e.Text != "connection lost" || e.Attention == nil || e.Attention.OutcomeField != "/status" {
			t.Fatalf("%s turn end not decoded: %+v", status, e)
		}
	}
	block := decodeCursorTest(t, `{"role":"assistant","message":{"content":[{"type":"image","source":"x"}]}}`)[0]
	if block.Kind != "unknown" || !slices.Contains(block.Omissions, "unsupported_cursor_content:image") {
		t.Fatalf("new content block was guessed: %+v", block)
	}
	record := decodeCursorTest(t, `{"type":"future_record"}`)[0]
	if record.Kind != "unknown" || !slices.Contains(record.Omissions, "unsupported_cursor_record:future_record") {
		t.Fatalf("new record type was guessed: %+v", record)
	}
	empty := decodeCursorTest(t, `{"role":"assistant","message":{"content":[]}}`)[0]
	if empty.Kind != "text" || !slices.Contains(empty.Omissions, "no_visible_content") {
		t.Fatalf("empty message not declared: %+v", empty)
	}
}
