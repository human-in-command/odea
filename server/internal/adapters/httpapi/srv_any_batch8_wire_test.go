package httpapi

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestBatch8WireParity(t *testing.T) {
	t.Parallel()

	t.Run("sessionJSON deliverer/measured_at/presence byte-for-byte with old encoder", func(t *testing.T) {
		type oldSessionJSON struct {
			ID           int64           `json:"id"`
			Deliverer    json.RawMessage `json:"deliverer,omitempty"`
			MeasuredAt   json.RawMessage `json:"measured_at,omitempty"`
			Presence     json.RawMessage `json:"presence,omitempty"`
			PresenceNote json.RawMessage `json:"presence_note,omitempty"`
			PresenceAt   json.RawMessage `json:"presence_at,omitempty"`
		}
		type newSessionSubset struct {
			ID           int64                              `json:"id"`
			Deliverer    optionalNull[string]               `json:"deliverer,omitzero"`
			MeasuredAt   optionalNull[string]               `json:"measured_at,omitzero"`
			Presence     optionalNull[domain.PresenceState] `json:"presence,omitzero"`
			PresenceNote optionalNull[string]               `json:"presence_note,omitzero"`
			PresenceAt   optionalNull[string]               `json:"presence_at,omitzero"`
		}

		ist := time.FixedZone("IST", 5*3600+30*60)
		ts := time.Date(2026, 12, 19, 15, 4, 5, 123456000, ist)
		conn := "connector"
		note := "A < B & C"

		// 1. All absent (sessionToJSON default)
		oldAbsent, _ := json.Marshal(oldSessionJSON{ID: 1})
		newAbsent, _ := json.Marshal(newSessionSubset{ID: 1})
		if string(newAbsent) != string(oldAbsent) {
			t.Fatalf("absent = %s, want %s", newAbsent, oldAbsent)
		}

		// 2. Connector meta present with nil deliverer + nil measured_at -> explicit null
		oldMetaNil := oldSessionJSON{ID: 2}
		oldMetaNil.Deliverer, _ = json.Marshal((*string)(nil))
		oldMetaNil.MeasuredAt, _ = json.Marshal(nullableTime(nil))
		newMetaNil := newSessionSubset{
			ID:         2,
			Deliverer:  optPtr((*string)(nil)),
			MeasuredAt: optPtr(nullableTimeStr(nil)),
		}
		wantNil, _ := json.Marshal(oldMetaNil)
		gotNil, _ := json.Marshal(newMetaNil)
		if string(gotNil) != string(wantNil) {
			t.Fatalf("meta nil = %s, want %s", gotNil, wantNil)
		}

		// 3. Connector meta missing (else branch) -> explicit null
		oldElse := oldSessionJSON{ID: 3, Deliverer: json.RawMessage("null"), MeasuredAt: json.RawMessage("null")}
		newElse := newSessionSubset{ID: 3, Deliverer: optNull[string](), MeasuredAt: optNull[string]()}
		wantElse, _ := json.Marshal(oldElse)
		gotElse, _ := json.Marshal(newElse)
		if string(gotElse) != string(wantElse) {
			t.Fatalf("else = %s, want %s", gotElse, wantElse)
		}

		// 4. Full values with odd timezone (+05:30) and < & characters
		oldFull := oldSessionJSON{ID: 4}
		oldFull.Deliverer, _ = json.Marshal(&conn)
		oldFull.MeasuredAt, _ = json.Marshal(nullableTime(&ts))
		oldFull.Presence, _ = json.Marshal(nullableString("busy"))
		oldFull.PresenceNote, _ = json.Marshal(nullableString(note))
		oldFull.PresenceAt, _ = json.Marshal(nullableTime(&ts))
		newFull := newSessionSubset{
			ID:           4,
			Deliverer:    optPtr(&conn),
			MeasuredAt:   optPtr(nullableTimeStr(&ts)),
			Presence:     optValue(domain.PresenceState("busy")),
			PresenceNote: optPtr(nullableStrPtr(note)),
			PresenceAt:   optPtr(nullableTimeStr(&ts)),
		}
		wantFull, _ := json.Marshal(oldFull)
		gotFull, _ := json.Marshal(newFull)
		if string(gotFull) != string(wantFull) {
			t.Fatalf("full = %s, want %s", gotFull, wantFull)
		}
	})

	t.Run("options byte-for-byte with old canonicalRawJSON", func(t *testing.T) {
		for _, in := range [][]byte{
			nil,
			[]byte("null"),
			[]byte("[]"),
			[]byte(`["yes","A < B & C"]`),
		} {
			want, _ := json.Marshal(canonicalRawJSON(in))
			got, _ := json.Marshal(decodeOptionsSlice(in))
			if string(got) != string(want) {
				t.Fatalf("options(%s) = %s, want %s", in, got, want)
			}
		}
		// Legacy {label} object still reads into []string
		gotObj, _ := json.Marshal(decodeOptionsSlice([]byte(`["yes",{"label":"no"}]`)))
		if string(gotObj) != `["yes","no"]` {
			t.Fatalf("legacy label object = %s, want [\"yes\",\"no\"]", gotObj)
		}
	})

	t.Run("secret_like byte-for-byte with old decodeCanonicalRawSlice", func(t *testing.T) {
		for _, in := range [][]byte{
			nil,
			[]byte("null"),
			[]byte("{bad"),
			[]byte("[]"),
			[]byte(`["sk-1","A < B & C"]`),
		} {
			want, _ := json.Marshal(decodeCanonicalRawSliceForTest(in))
			got, _ := json.Marshal(decodeStringSlice(in))
			if string(got) != string(want) {
				t.Fatalf("secret_like(%s) = %s, want %s", in, got, want)
			}
		}
		// Per-element decoding does not discard valid strings when an invalid element is present.
		gotMixed, _ := json.Marshal(decodeStringSlice([]byte(`["sk-1",123,"tok"]`)))
		if string(gotMixed) != `["sk-1","tok"]` {
			t.Fatalf("mixed secret_like = %s, want [\"sk-1\",\"tok\"]", gotMixed)
		}
	})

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
		out = append(out, canonicalRawJSON(it))
	}
	return out
}
