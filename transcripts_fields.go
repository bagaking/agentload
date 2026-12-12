package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"
)

func parseTimestampString(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if ts, err := time.Parse(layout, raw); err == nil {
			return ts
		}
	}
	return time.Time{}
}

func jsonStringField(line []byte, key string) string {
	if len(line) == 0 || key == "" {
		return ""
	}
	pattern := []byte(`"` + key + `"`)
	index := bytes.Index(line, pattern)
	for index >= 0 {
		valueStart := index + len(pattern)
		for valueStart < len(line) && isJSONSpace(line[valueStart]) {
			valueStart++
		}
		if valueStart >= len(line) || line[valueStart] != ':' {
			next := bytes.Index(line[index+len(pattern):], pattern)
			if next < 0 {
				return ""
			}
			index += len(pattern) + next
			continue
		}
		valueStart++
		for valueStart < len(line) && isJSONSpace(line[valueStart]) {
			valueStart++
		}
		if valueStart >= len(line) || line[valueStart] != '"' {
			return ""
		}
		value, ok := readJSONString(line[valueStart:])
		if !ok {
			return ""
		}
		return value
	}
	return ""
}

// jsonTrueField reports whether key is present with the literal value true.
// The transcript scanners stay on byte scans rather than full unmarshalling,
// and an absent or false key must read the same: not true.
func jsonTrueField(line []byte, key string) bool {
	if len(line) == 0 || key == "" {
		return false
	}
	pattern := []byte(`"` + key + `":`)
	index := bytes.Index(line, pattern)
	if index < 0 {
		return false
	}
	value := index + len(pattern)
	for value < len(line) && isJSONSpace(line[value]) {
		value++
	}
	return bytes.HasPrefix(line[value:], []byte("true"))
}

// jsonEpochSecondsField reads an unquoted integer field as epoch seconds. Grok
// stamps every update line with one, where the other vendors write RFC3339
// strings; a value outside a sane range is treated as absent rather than
// projected onto 1970 or the far future.
func jsonEpochSecondsField(line []byte, key string) time.Time {
	if len(line) == 0 || key == "" {
		return time.Time{}
	}
	pattern := []byte(`"` + key + `":`)
	index := bytes.Index(line, pattern)
	if index < 0 {
		return time.Time{}
	}
	value := index + len(pattern)
	for value < len(line) && isJSONSpace(line[value]) {
		value++
	}
	end := value
	for end < len(line) && line[end] >= '0' && line[end] <= '9' {
		end++
	}
	if end == value {
		return time.Time{}
	}
	seconds, err := strconv.ParseInt(string(line[value:end]), 10, 64)
	if err != nil || seconds < 1_000_000_000 || seconds > 100_000_000_000 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

func jsonNestedStringField(line []byte, parent, key string) string {
	if len(line) == 0 || parent == "" || key == "" {
		return ""
	}
	pattern := []byte(`"` + parent + `"`)
	index := bytes.Index(line, pattern)
	for index >= 0 {
		objectStart := index + len(pattern)
		for objectStart < len(line) && isJSONSpace(line[objectStart]) {
			objectStart++
		}
		if objectStart >= len(line) || line[objectStart] != ':' {
			next := bytes.Index(line[index+len(pattern):], pattern)
			if next < 0 {
				return ""
			}
			index += len(pattern) + next
			continue
		}
		objectStart++
		for objectStart < len(line) && isJSONSpace(line[objectStart]) {
			objectStart++
		}
		if objectStart >= len(line) || line[objectStart] != '{' {
			return ""
		}
		objectEnd := findJSONObjectEnd(line, objectStart)
		if objectEnd <= objectStart {
			return ""
		}
		return jsonStringField(line[objectStart:objectEnd+1], key)
	}
	return ""
}

func readJSONString(raw []byte) (string, bool) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	escaped := false
	for i := 1; i < len(raw); i++ {
		switch {
		case escaped:
			escaped = false
		case raw[i] == '\\':
			escaped = true
		case raw[i] == '"':
			value := raw[1:i]
			if bytes.IndexByte(value, '\\') < 0 {
				return string(value), true
			}
			var decoded string
			if err := json.Unmarshal(raw[:i+1], &decoded); err != nil {
				return "", false
			}
			return decoded, true
		}
	}
	return "", false
}

func findJSONObjectEnd(raw []byte, start int) int {
	if start < 0 || start >= len(raw) || raw[start] != '{' {
		return -1
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(raw); i++ {
		ch := raw[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isJSONSpace(ch byte) bool {
	return ch == ' ' || ch == '\n' || ch == '\r' || ch == '\t'
}

func stringValue(v interface{}) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func nestedString(obj map[string]interface{}, path ...string) string {
	current := interface{}(obj)
	for _, part := range path {
		m, ok := current.(map[string]interface{})
		if !ok {
			return ""
		}
		current = m[part]
	}
	return stringValue(current)
}

func readJSONFileMap(path string) (map[string]interface{}, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func appendNonZeroTimes(base []time.Time, values ...time.Time) []time.Time {
	for _, value := range values {
		if !value.IsZero() {
			base = append(base, value)
		}
	}
	return base
}

func firstNonZeroTime(values ...time.Time) time.Time {
	for _, value := range values {
		if !value.IsZero() {
			return value
		}
	}
	return time.Time{}
}
