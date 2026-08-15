package trajectory

import (
	stdjson "encoding/json"
	"reflect"
	"strings"
	"testing"

	fastjson "github.com/goccy/go-json"
)

// A source-backed index regenerates facts; changing JSON edge behavior would
// silently change those facts even when its storage format stays the same.
func TestTrajectoryNativeJSONPreservesStandardFieldSemantics(t *testing.T) {
	values := []string{
		`null`, `42`, `true`, `[]`, `{"x":1}`, `"plain"`,
		`"line\nquote\"slash\/tab\t"`, `"\uD83D\uDE0A"`, `"\uD800"`,
		`"\uDC00"`, `"\u2028\u2029<&>"`, `""`,
		"\"" + strings.Repeat("large field ", 20000) + "\"",
		string([]byte{'"', 0xff, '"'}),
	}
	for _, raw := range values {
		var text string
		err := stdjson.Unmarshal([]byte(raw), &text)
		if err != nil {
			text = raw
		}
		if raw == "null" {
			text = ""
		}
		if got := String([]byte(raw)); got != text {
			t.Fatalf("field changed: %q != %q", got, text)
		}
	}
	objects := []string{
		`null`, `[]`, `42`, `{"value":null}`, `{"value":"first","value":"last"}`,
		`{"payload":{"a":1},"payload":{"b":2}}`,
		`{"value":"\uD800"}`, `{"value":"\uD83D\uDE0A"}`,
		`{"value":"good","broken":]`, `{"value":"bad\x41"}`,
	}
	for _, raw := range objects {
		var want map[string]stdjson.RawMessage
		_ = stdjson.Unmarshal([]byte(raw), &want)
		if got := object([]byte(raw)); !reflect.DeepEqual(got, want) {
			t.Fatalf("native object changed for %q: %v != %v", raw, got, want)
		}
	}
}

// Some native readers inspect partially decoded arrays after a type error.
// Compare both the destination and success/failure, not just valid strings.
func TestTrajectoryNativeJSONTypedDestinations(t *testing.T) {
	values := []string{
		`null`, `true`, `false`, `0`, `-1`, `9223372036854775807`,
		`9223372036854775808`, `1.5`, `"42"`, `"\uD800"`,
		`"\uDC00"`, `"\uD83D\uDE0A"`, `"\u2028\u2029<&>"`,
		`"line\nquote\"slash\/tab\t"`, `[]`, `[null,"first",42,"last"]`,
		`[{"text":"first"},null,42,{"text":"last"}]`,
		`{"value":null}`, `{"value":"first","value":"last"}`,
		`{"payload":{"a":1},"payload":{"b":2}}`,
	}
	types := []reflect.Type{
		reflect.TypeOf(""), reflect.TypeOf(false), reflect.TypeOf(int64(0)),
		reflect.TypeOf([]string{}), reflect.TypeOf([]stdjson.RawMessage{}),
		reflect.TypeOf([]map[string]stdjson.RawMessage{}),
		reflect.TypeOf(map[string]stdjson.RawMessage{}),
	}
	for _, typ := range types {
		for _, raw := range values {
			t.Run(typ.String()+"/"+raw, func(t *testing.T) {
				want, got := reflect.New(typ).Interface(), reflect.New(typ).Interface()
				wantErr := stdjson.Unmarshal([]byte(raw), want)
				gotErr := fastjson.Unmarshal([]byte(raw), got)
				if (wantErr == nil) != (gotErr == nil) || !reflect.DeepEqual(want, got) {
					t.Fatalf("native field changed: standard=%#v (%v), fast=%#v (%v)", want, wantErr, got, gotErr)
				}
			})
		}
	}
}
