package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func setItemSpaces(item map[string]any, set domain.SpaceSet) {
	item["spaces"] = httpx.NonNilStrings(set.Keys)
	item["all_spaces"] = set.AllSpaces
}

func assertSameJSONValue(t *testing.T, name string, before, after any) {
	t.Helper()
	decode := func(v any) any {
		var out any
		if err := json.Unmarshal([]byte(wireBytes(t, v)), &out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return out
	}
	if b, a := decode(before), decode(after); !reflect.DeepEqual(b, a) {
		t.Errorf("%s: JSON changed\nbefore: %s\n after: %s", name, wireBytes(t, before), wireBytes(t, after))
	}
}

func wireBytes(t *testing.T, v any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, 200, v)
	return rec.Body.String()
}

func assertSameWire(t *testing.T, name string, before, after any) {
	t.Helper()
	if b, a := wireBytes(t, before), wireBytes(t, after); b != a {
		t.Errorf("%s: JSON changed\nbefore: %s\n after: %s", name, b, a)
	}
}

// nullableString and nullableTime rebuild the former untyped encoding the wire tests compare against.
func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}
