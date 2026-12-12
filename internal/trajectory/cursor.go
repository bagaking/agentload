package trajectory

import (
	"agentload/internal/snapshot"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	fastjson "github.com/goccy/go-json"
)

// CursorDecoder reads Cursor agent transcripts. A record carries a role and
// message content blocks only: no message, turn or tool call id, no tool
// result, model or usage. The one recorded time is the <timestamp> tag Cursor
// opens a user turn with, so every other step stays untimed.
type CursorDecoder struct{}

func (CursorDecoder) Decode(raw []byte, ctx DecodeContext) ([]snapshot.TrajectoryEvent, error) {
	var record struct {
		Role    string `json:"role"`
		Type    string `json:"type"`
		Status  string `json:"status"`
		Error   string `json:"error"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if err := fastjson.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	var events []snapshot.TrajectoryEvent
	var timestamp *time.Time
	switch {
	case record.Type == "turn_ended":
		// Cursor writes this record only when a turn stops abnormally.
		kind := "turn_completed"
		if record.Status == "aborted" {
			kind = "turn_aborted"
		}
		e := event("system", kind, record.Error)
		e.Outcome = record.Status
		e.Attention = &snapshot.TrajectoryAttentionEvidence{OutcomeField: "/status"}
		events = append(events, e)
	case record.Role == "user" || record.Role == "assistant":
		var blocks []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		}
		if fastjson.Unmarshal(record.Message.Content, &blocks) != nil || len(blocks) == 0 {
			e := event(record.Role, "text", "")
			e.Omissions = []string{"no_visible_content"}
			events = append(events, e)
		}
		firstText := true
		for _, block := range blocks {
			switch block.Type {
			case "text":
				text := block.Text
				if record.Role == "user" && firstText {
					if at, rest, ok := CursorTurnTimestamp(text); ok {
						timestamp, text = &at, rest
					}
					if m := cursorUserQuery.FindStringSubmatch(text); m != nil {
						text = m[1]
					}
				}
				firstText = false
				events = append(events, event(record.Role, "text", text))
			case "tool_use":
				e := event("assistant", "tool_call", "")
				e.Tool = &snapshot.TrajectoryTool{Name: block.Name, Arguments: block.Input}
				addOmission(&e, "cursor_call_id_unavailable")
				if block.Name == "" {
					addOmission(&e, "cursor_tool_name_unavailable")
				}
				events = append(events, e)
			default:
				e := event(record.Role, "unknown", "")
				addOmission(&e, "unsupported_cursor_content:"+boundedLabel(block.Type))
				events = append(events, e)
			}
		}
	default:
		label := record.Type
		if label == "" {
			label = record.Role
		}
		e := event("system", "unknown", "")
		addOmission(&e, "unsupported_cursor_record:"+boundedLabel(label))
		events = append(events, e)
	}
	for i := range events {
		events[i].SessionID = ctx.SessionID
		events[i].Timestamp = timestamp
		if timestamp == nil {
			addOmission(&events[i], "cursor_timestamp_unavailable")
		} else {
			addOmission(&events[i], "cursor_timestamp_minute_precision")
		}
		sort.Strings(events[i].Omissions)
	}
	return events, nil
}

var (
	cursorTurnTag   = regexp.MustCompile(`^\s*<timestamp>([^<]{1,80})</timestamp>\s*`)
	cursorTurnZone  = regexp.MustCompile(`^(.+) \(UTC(?:([+-])(\d{1,2})(?::(\d{2}))?)?\)$`)
	cursorUserQuery = regexp.MustCompile(`(?s)^\s*<user_query>\s*(.*?)\s*</user_query>\s*$`)
)

// CursorTurnTimestamp reads the tag that opens a Cursor user turn, such as
// "<timestamp>Monday, Oct 12, 2026, 10:20 PM (UTC+8)</timestamp>", and returns
// the text after it. The tag is recorded to the minute. A tag that does not
// parse yields no time rather than a guess, and the text is left unchanged.
func CursorTurnTimestamp(text string) (time.Time, string, bool) {
	tag := cursorTurnTag.FindStringSubmatchIndex(text)
	if tag == nil {
		return time.Time{}, text, false
	}
	zone := cursorTurnZone.FindStringSubmatch(strings.TrimSpace(text[tag[2]:tag[3]]))
	if zone == nil {
		return time.Time{}, text, false
	}
	offset := 0
	if zone[2] != "" {
		hours, _ := strconv.Atoi(zone[3])
		minutes := 0
		if zone[4] != "" {
			minutes, _ = strconv.Atoi(zone[4])
		}
		if hours > 14 || minutes > 59 {
			return time.Time{}, text, false
		}
		offset = hours*3600 + minutes*60
		if zone[2] == "-" {
			offset = -offset
		}
	}
	at, err := time.ParseInLocation("Monday, Jan 2, 2006, 3:04 PM", zone[1], time.FixedZone("", offset))
	if err != nil {
		return time.Time{}, text, false
	}
	return at.UTC(), text[tag[1]:], true
}
