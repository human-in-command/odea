package session

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// noSessionSpaces stands for a router without a project index.
func noSessionSpaces(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	return map[int64]domain.SpaceSet{}, nil
}

// allForeignSessionsVisible stands for a router without thread links.
func allForeignSessionsVisible(_ context.Context, _ int64, sessionIDs []int64, _ string) map[int64]bool {
	out := make(map[int64]bool, len(sessionIDs))
	for _, id := range sessionIDs {
		out[id] = true
	}
	return out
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

// assertSameJSONValue compares two values as decoded JSON: the typed cards place
// the derived spaces by their sorted name, the maps by their own order.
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
