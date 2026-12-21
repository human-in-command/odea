package messaging

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
)

func wireBytes(t *testing.T, v any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, 200, v)
	return rec.Body.String()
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
		t.Errorf("%s: JSON values differ:\nbefore: %v\n after: %v", name, b, a)
	}
}

func mustMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}
