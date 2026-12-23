package testhttp

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func SetItemSpaces(item map[string]any, set domain.SpaceSet) {
	item["spaces"] = httpx.NonNilStrings(set.Keys)
	item["all_spaces"] = set.AllSpaces
}

func AssertSameJSONValue(t *testing.T, name string, before, after any) {
	t.Helper()
	decode := func(v any) any {
		var out any
		if err := json.Unmarshal([]byte(WireBytes(t, v)), &out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return out
	}
	if b, a := decode(before), decode(after); !reflect.DeepEqual(b, a) {
		t.Errorf("%s: JSON changed\nbefore: %s\n after: %s", name, WireBytes(t, before), WireBytes(t, after))
	}
}

func WireBytes(t *testing.T, v any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, 200, v)
	return rec.Body.String()
}

func AssertSameWire(t *testing.T, name string, before, after any) {
	t.Helper()
	if b, a := WireBytes(t, before), WireBytes(t, after); b != a {
		t.Errorf("%s: JSON changed\nbefore: %s\n after: %s", name, b, a)
	}
}

// NullableString and nullableTime rebuild the former untyped encoding the wire tests compare against.
func NullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func NullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}
