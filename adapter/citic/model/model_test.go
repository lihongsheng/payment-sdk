package model

import (
	"encoding/json"
	"testing"
)

func TestProtocolValuesAreStrict(t *testing.T) {
	for _, s := range []string{`123`, `"123"`} {
		var n Cents
		if e := json.Unmarshal([]byte(s), &n); e != nil || n != 123 {
			t.Fatalf("%s: %d %v", s, n, e)
		}
	}
	for _, s := range []string{`null`, `true`, `1.25`, `"1.25"`, `9223372036854775808`} {
		var n Cents
		if e := json.Unmarshal([]byte(s), &n); e == nil {
			t.Fatalf("accepted invalid amount %s", s)
		}
	}
	for _, s := range []string{`{"a":1}`, `"{\"a\":1}"`} {
		var value JSONValue
		if e := json.Unmarshal([]byte(s), &value); e != nil || string(value) != `{"a":1}` {
			t.Fatalf("JSON %s: %s %v", s, value, e)
		}
	}
}
