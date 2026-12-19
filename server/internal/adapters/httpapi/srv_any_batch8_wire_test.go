package httpapi

import (
	"encoding/json"
	"testing"
)

func TestBatch8WireParity(t *testing.T) {
	t.Parallel()

	t.Run("optionalNull absent vs null vs value", func(t *testing.T) {
		type holder struct {
			Deliverer optionalNull[string] `json:"deliverer,omitzero"`
			Other     int                  `json:"other"`
		}
		absent, err := json.Marshal(holder{Other: 1})
		if err != nil {
			t.Fatal(err)
		}
		if string(absent) != `{"other":1}` {
			t.Fatalf("absent = %s, want {\"other\":1}", absent)
		}
		nullVal, err := json.Marshal(holder{Deliverer: optNull[string](), Other: 1})
		if err != nil {
			t.Fatal(err)
		}
		if string(nullVal) != `{"deliverer":null,"other":1}` {
			t.Fatalf("null = %s, want {\"deliverer\":null,\"other\":1}", nullVal)
		}
		strVal, err := json.Marshal(holder{Deliverer: optValue("connector"), Other: 1})
		if err != nil {
			t.Fatal(err)
		}
		if string(strVal) != `{"deliverer":"connector","other":1}` {
			t.Fatalf("value = %s, want {\"deliverer\":\"connector\",\"other\":1}", strVal)
		}
	})

	t.Run("decodeOptionsSlice reads strings, label objects, and null", func(t *testing.T) {
		if got := decodeOptionsSlice(nil); got != nil {
			t.Fatalf("nil = %v, want nil", got)
		}
		if got := decodeOptionsSlice([]byte("null")); got != nil {
			t.Fatalf("null = %v, want nil", got)
		}
		got, err := json.Marshal(decodeOptionsSlice([]byte(`["yes",{"label":"no"}]`)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != `["yes","no"]` {
			t.Fatalf("options = %s, want [\"yes\",\"no\"]", got)
		}
	})

	t.Run("decodeStringSlice keeps empty array on null or invalid", func(t *testing.T) {
		for _, in := range [][]byte{nil, []byte("null"), []byte("{bad")} {
			got, _ := json.Marshal(decodeStringSlice(in))
			if string(got) != `[]` {
				t.Fatalf("decodeStringSlice(%q) = %s, want []", in, got)
			}
		}
		got, _ := json.Marshal(decodeStringSlice([]byte(`["sk-1","tok"]`)))
		if string(got) != `["sk-1","tok"]` {
			t.Fatalf("decodeStringSlice = %s, want [\"sk-1\",\"tok\"]", got)
		}
	})

	t.Run("decodeEvidenceSlice reads objects and legacy strings", func(t *testing.T) {
		got, _ := json.Marshal(decodeEvidenceSlice([]byte(`[{"command":"ls","host":"m1"},"e1"]`)))
		if string(got) != `[{"command":"ls","host":"m1"},{"command":"e1"}]` {
			t.Fatalf("decodeEvidenceSlice = %s", got)
		}
	})

	t.Run("decodeJSONStringPtr reads string, null, or invalid", func(t *testing.T) {
		if got := decodeJSONStringPtr(nil); got != nil {
			t.Fatalf("nil = %v, want nil", got)
		}
		if got := decodeJSONStringPtr([]byte("null")); got != nil {
			t.Fatalf("null = %v, want nil", got)
		}
		if got := decodeJSONStringPtr([]byte(`"1.2.3"`)); got == nil || *got != "1.2.3" {
			t.Fatalf("string = %v, want 1.2.3", got)
		}
	})
}
