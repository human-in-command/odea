package messaging

import (
	"encoding/json"
	"odea/server/internal/adapters/httpapi/httpx"
	"testing"
)

func TestBatch8EvidenceWireParity(t *testing.T) {
	t.Parallel()

	t.Run("evidence byte-for-byte with old decodeCanonicalRawSlice on object entries", func(t *testing.T) {
		for _, in := range [][]byte{
			nil,
			[]byte("null"),
			[]byte("[]"),
			[]byte(`[{"command":"ls < x & y","exit_code":0,"host":"m1","output":"ok","ran_at":"2026-12-19T10:00:00Z","truncated":false}]`),
			[]byte(`[{"exit_code":1,"ran_at":"2026-12-19T10:00:00Z","truncated":true}]`),
		} {
			want, _ := json.Marshal(decodeCanonicalRawSliceForTest(in))
			got, _ := json.Marshal(decodeEvidenceSlice(in))
			if string(got) != string(want) {
				t.Fatalf("evidence(%s) = %s, want %s", in, got, want)
			}
		}
	})
}

func decodeCanonicalRawSliceForTest(raw []byte) []json.RawMessage {
	if len(raw) == 0 {
		return []json.RawMessage{}
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil || items == nil {
		return []json.RawMessage{}
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, it := range items {
		out = append(out, httpx.CanonicalRawJSON(it))
	}
	return out
}
