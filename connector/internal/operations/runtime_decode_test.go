package operations

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"odea/shared/apiv3"
)

type sanitizeLeaf struct {
	Label string  `json:"label"`
	Count int     `json:"count"`
	Ratio float64 `json:"ratio"`
	Flag  bool    `json:"flag"`
}

type sanitizeNested struct {
	Name       string                   `json:"name"`
	Count      int                      `json:"count"`
	Ratio      float64                  `json:"ratio"`
	At         time.Time                `json:"at"`
	Flag       bool                     `json:"flag"`
	PtrStr     *string                  `json:"ptr_str"`
	PtrInt     *int                     `json:"ptr_int"`
	PtrTime    *time.Time               `json:"ptr_time"`
	Child      sanitizeLeaf             `json:"child"`
	PtrChild   *sanitizeLeaf            `json:"ptr_child"`
	Children   []sanitizeLeaf           `json:"children"`
	Counts     map[string]int           `json:"counts"`
	ChildMap   map[string]sanitizeLeaf  `json:"child_map"`
	PtrMap     map[string]*sanitizeLeaf `json:"ptr_map"`
	Raw        json.RawMessage          `json:"raw"`
	Ignored    string                   `json:"-"`
	unexported string
}

func TestSanitizeJSONForTypeScalars(t *testing.T) {
	t.Run("string accepts strings and numbers and drops other types or null", func(t *testing.T) {
		st := reflect.TypeOf("")
		cases := []struct {
			in   string
			want string
		}{
			{`"hello"`, `"hello"`},
			{`42`, `"42"`},
			{`-3.5`, `"-3.5"`},
			{`null`, `null`},
			{`true`, `null`},
			{`{}`, `null`},
			{`[]`, `null`},
		}
		for _, tc := range cases {
			got := string(sanitizeJSONForType(json.RawMessage(tc.in), st))
			if got != tc.want {
				t.Errorf("string(%s) = %s, want %s", tc.in, got, tc.want)
			}
		}
	})

	t.Run("int accepts strict integers and rejects floats strings bools or null", func(t *testing.T) {
		it := reflect.TypeOf(int(0))
		cases := []struct {
			in   string
			want string
		}{
			{`0`, `0`},
			{`-17`, `-17`},
			{`1.5`, `null`},
			{`1e3`, `null`},
			{`"12"`, `null`},
			{`true`, `null`},
			{`null`, `null`},
			{`99999999999999999999999999999`, `null`},
		}
		for _, tc := range cases {
			got := string(sanitizeJSONForType(json.RawMessage(tc.in), it))
			if got != tc.want {
				t.Errorf("int(%s) = %s, want %s", tc.in, got, tc.want)
			}
		}
	})

	t.Run("float accepts numbers and rejects strings bools objects or null", func(t *testing.T) {
		ft := reflect.TypeOf(float64(0))
		cases := []struct {
			in   string
			want string
		}{
			{`42`, `42`},
			{`-3.25`, `-3.25`},
			{`1e2`, `1e2`},
			{`"3.25"`, `null`},
			{`false`, `null`},
			{`{}`, `null`},
			{`null`, `null`},
		}
		for _, tc := range cases {
			got := string(sanitizeJSONForType(json.RawMessage(tc.in), ft))
			if got != tc.want {
				t.Errorf("float(%s) = %s, want %s", tc.in, got, tc.want)
			}
		}
	})

	t.Run("time accepts RFC3339 strings and rejects invalid strings numbers or null", func(t *testing.T) {
		tt := reflect.TypeOf(time.Time{})
		cases := []struct {
			in   string
			want string
		}{
			{`"2026-12-21T20:00:00Z"`, `"2026-12-21T20:00:00Z"`},
			{`"not-a-timestamp"`, `null`},
			{`1734811200`, `null`},
			{`true`, `null`},
			{`{}`, `null`},
			{`null`, `null`},
		}
		for _, tc := range cases {
			got := string(sanitizeJSONForType(json.RawMessage(tc.in), tt))
			if got != tc.want {
				t.Errorf("time(%s) = %s, want %s", tc.in, got, tc.want)
			}
		}
	})

	t.Run("bool accepts only booleans", func(t *testing.T) {
		bt := reflect.TypeOf(false)
		cases := []struct {
			in   string
			want string
		}{
			{`true`, `true`},
			{`false`, `false`},
			{`"true"`, `null`},
			{`1`, `null`},
			{`null`, `null`},
		}
		for _, tc := range cases {
			got := string(sanitizeJSONForType(json.RawMessage(tc.in), bt))
			if got != tc.want {
				t.Errorf("bool(%s) = %s, want %s", tc.in, got, tc.want)
			}
		}
	})
}

func TestSanitizeJSONForTypeContainers(t *testing.T) {
	t.Run("slice drops null and wrong-typed elements", func(t *testing.T) {
		raw := json.RawMessage(`[null, "bad", 42, 3.5, true, -7]`)
		cleaned := sanitizeJSONForType(raw, reflect.TypeOf([]int(nil)))
		var got []int
		if err := json.Unmarshal(cleaned, &got); err != nil {
			t.Fatalf("unmarshal cleaned int slice: %v (%s)", err, cleaned)
		}
		if len(got) != 2 || got[0] != 42 || got[1] != -7 {
			t.Fatalf("got %v, want [42 -7]", got)
		}

		if got := string(sanitizeJSONForType(json.RawMessage(`{"not":"a slice"}`), reflect.TypeOf([]int(nil)))); got != `null` {
			t.Fatalf("non-array slice = %s, want null", got)
		}
	})

	t.Run("slice of structs drops null and non-object elements and sanitizes fields", func(t *testing.T) {
		raw := json.RawMessage(`[
			null,
			"not-an-object",
			123,
			["nested-array"],
			{"label": 99, "count": "bad", "ratio": 1.5, "flag": "yes"},
			{"label": "ok", "count": 4, "ratio": "bad", "flag": true}
		]`)
		cleaned := sanitizeJSONForType(raw, reflect.TypeOf([]sanitizeLeaf(nil)))
		var got []sanitizeLeaf
		if err := json.Unmarshal(cleaned, &got); err != nil {
			t.Fatalf("unmarshal cleaned struct slice: %v (%s)", err, cleaned)
		}
		if len(got) != 2 {
			t.Fatalf("len = %d, want 2 (%+v)", len(got), got)
		}
		if got[0].Label != "99" || got[0].Count != 0 || got[0].Ratio != 1.5 || got[0].Flag {
			t.Fatalf("got[0] = %+v, want {Label:99 Count:0 Ratio:1.5 Flag:false}", got[0])
		}
		if got[1].Label != "ok" || got[1].Count != 4 || got[1].Ratio != 0 || !got[1].Flag {
			t.Fatalf("got[1] = %+v, want {Label:ok Count:4 Ratio:0 Flag:true}", got[1])
		}
	})

	t.Run("map drops null and wrong-typed values and keeps valid entries", func(t *testing.T) {
		raw := json.RawMessage(`{"good": 10, "bad_str": "x", "bad_float": 2.5, "nil": null, "neg": -3}`)
		cleaned := sanitizeJSONForType(raw, reflect.TypeOf(map[string]int(nil)))
		var got map[string]int
		if err := json.Unmarshal(cleaned, &got); err != nil {
			t.Fatalf("unmarshal cleaned map: %v (%s)", err, cleaned)
		}
		if len(got) != 2 || got["good"] != 10 || got["neg"] != -3 {
			t.Fatalf("got %v, want map[good:10 neg:-3]", got)
		}

		if got := string(sanitizeJSONForType(json.RawMessage(`[1,2]`), reflect.TypeOf(map[string]int(nil)))); got != `null` {
			t.Fatalf("non-object map = %s, want null", got)
		}
		if got := string(sanitizeJSONForType(json.RawMessage(`{"1":"a"}`), reflect.TypeOf(map[int]string(nil)))); got != `null` {
			t.Fatalf("non-string-key map = %s, want null", got)
		}
	})

	t.Run("map of struct pointers skips non-object entries and keeps null and valid structs", func(t *testing.T) {
		raw := json.RawMessage(`{
			"bad_scalar": "oops",
			"bad_arr": [1],
			"explicit_null": null,
			"ok": {"label": "item", "count": "bad", "ratio": 2.25, "flag": true}
		}`)
		cleaned := sanitizeJSONForType(raw, reflect.TypeOf(map[string]*sanitizeLeaf(nil)))
		var got map[string]*sanitizeLeaf
		if err := json.Unmarshal(cleaned, &got); err != nil {
			t.Fatalf("unmarshal cleaned pointer map: %v (%s)", err, cleaned)
		}
		if len(got) != 2 {
			t.Fatalf("len = %d, want 2 (%+v)", len(got), got)
		}
		if v, exists := got["explicit_null"]; !exists || v != nil {
			t.Fatalf("explicit_null = (%v, %v), want (nil, true)", v, exists)
		}
		if got["ok"] == nil || got["ok"].Label != "item" || got["ok"].Count != 0 || got["ok"].Ratio != 2.25 || !got["ok"].Flag {
			t.Fatalf("ok = %+v", got["ok"])
		}
	})
}

func TestSanitizeJSONForTypeNestedStructAndPointers(t *testing.T) {
	raw := json.RawMessage(`{
		"name": 100,
		"count": "not-an-int",
		"ratio": true,
		"at": "not-a-time",
		"flag": "yes",
		"ptr_str": true,
		"ptr_int": 7,
		"ptr_time": "2026-12-21T21:00:00Z",
		"child": {"label": "inner", "count": 5, "ratio": "nan", "flag": true},
		"ptr_child": "wrong-type",
		"children": [null, "bad", {"label": "c1", "count": 2, "ratio": 0.5, "flag": false}],
		"counts": {"a": 1, "b": "wrong"},
		"child_map": {"bad": 42, "good": {"label": "m1", "count": "x", "ratio": 3, "flag": true}},
		"ptr_map": {"bad": "x", "good": {"label": "p1", "count": 9}},
		"raw": [1, "kept"],
		"Ignored": "drop",
		"unexported": "drop",
		"unknown_field": "drop"
	}`)

	cleaned := sanitizeJSONForType(raw, reflect.TypeOf(sanitizeNested{}))
	var got sanitizeNested
	if err := json.Unmarshal(cleaned, &got); err != nil {
		t.Fatalf("unmarshal nested struct: %v (%s)", err, cleaned)
	}

	if got.Name != "100" || got.Count != 0 || got.Ratio != 0 || !got.At.IsZero() || got.Flag {
		t.Fatalf("unexpected scalar fields: %+v", got)
	}
	if got.PtrStr != nil {
		t.Fatalf("ptr_str = %v, want nil", *got.PtrStr)
	}
	if got.PtrInt == nil || *got.PtrInt != 7 {
		t.Fatalf("ptr_int = %v, want 7", got.PtrInt)
	}
	wantTime := time.Date(2026, 12, 21, 21, 0, 0, 0, time.UTC)
	if got.PtrTime == nil || !got.PtrTime.Equal(wantTime) {
		t.Fatalf("ptr_time = %v, want %v", got.PtrTime, wantTime)
	}
	if got.Child.Label != "inner" || got.Child.Count != 5 || got.Child.Ratio != 0 || !got.Child.Flag {
		t.Fatalf("child = %+v", got.Child)
	}
	if got.PtrChild != nil {
		t.Fatalf("ptr_child = %+v, want nil", got.PtrChild)
	}
	if len(got.Children) != 1 || got.Children[0].Label != "c1" || got.Children[0].Count != 2 {
		t.Fatalf("children = %+v", got.Children)
	}
	if len(got.Counts) != 1 || got.Counts["a"] != 1 {
		t.Fatalf("counts = %+v", got.Counts)
	}
	if len(got.ChildMap) != 1 || got.ChildMap["good"].Label != "m1" || got.ChildMap["good"].Count != 0 {
		t.Fatalf("child_map = %+v", got.ChildMap)
	}
	if len(got.PtrMap) != 1 || got.PtrMap["good"] == nil || got.PtrMap["good"].Count != 9 {
		t.Fatalf("ptr_map = %+v", got.PtrMap)
	}
	if string(got.Raw) != `[1,"kept"]` {
		t.Fatalf("raw = %s, want [1,\"kept\"]", got.Raw)
	}
	if got.Ignored != "" || got.unexported != "" {
		t.Fatalf("ignored/unexported fields leaked: %q / %q", got.Ignored, got.unexported)
	}

	t.Run("SessionMetricsView interface sanitizes against measured metrics schema", func(t *testing.T) {
		rawMetrics := json.RawMessage(`{"state": "measured", "context_used": 120, "percent": "bad", "age_s": 42}`)
		cleanedMetrics := sanitizeJSONForType(rawMetrics, reflect.TypeOf((*apiv3.SessionMetricsView)(nil)).Elem())
		var measured apiv3.SessionMetricsMeasured
		if err := json.Unmarshal(cleanedMetrics, &measured); err != nil {
			t.Fatalf("unmarshal sanitized metrics: %v (%s)", err, cleanedMetrics)
		}
		if measured.State != "measured" || measured.ContextUsed == nil || *measured.ContextUsed != 120 || measured.Percent != nil || measured.AgeS == nil || *measured.AgeS != 42 {
			t.Fatalf("measured = %+v", measured)
		}

		var caps apiv3.SessionCapabilitiesResponse
		rawCaps := []byte(`{"metrics": {"state": "measured", "context_used": 120, "percent": "bad"}}`)
		if err := decodeRuntimeJSON(rawCaps, &caps); err != nil {
			t.Fatalf("decodeRuntimeJSON caps failed: %v", err)
		}
		m, ok := caps.Metrics.(apiv3.SessionMetricsMeasured)
		if !ok || m.ContextUsed == nil || *m.ContextUsed != 120 || m.Percent != nil {
			t.Fatalf("caps.Metrics = %#v", caps.Metrics)
		}
	})
}

func TestDecodeRuntimeJSONZeroesDstBeforeRetry(t *testing.T) {
	staleStr := "stale"
	dst := sanitizeNested{
		Name:   "stale-name",
		Count:  999,
		PtrStr: &staleStr,
		Counts: map[string]int{"stale_key": 77},
	}

	// Standard json.Unmarshal populates "counts" partially (keeping "stale_key"
	// and writing "ok") before failing on "bad": "oops". The fallback path must
	// zero dst before unmarshaling the sanitized payload so neither stale data
	// nor partial entries survive.
	raw := []byte(`{
		"name": "fresh",
		"count": "bad-int",
		"ptr_str": false,
		"counts": {"ok": 5, "bad": "oops"}
	}`)

	if err := decodeRuntimeJSON(raw, &dst); err != nil {
		t.Fatalf("decodeRuntimeJSON failed: %v", err)
	}
	if dst.Name != "fresh" {
		t.Fatalf("Name = %q, want fresh", dst.Name)
	}
	if dst.Count != 0 {
		t.Fatalf("Count = %d, want 0 (stale 999 must be cleared)", dst.Count)
	}
	if dst.PtrStr != nil {
		t.Fatalf("PtrStr = %q, want nil (stale pointer must be cleared)", *dst.PtrStr)
	}
	if len(dst.Counts) != 1 || dst.Counts["ok"] != 5 {
		t.Fatalf("Counts = %v, want map[ok:5] without stale_key", dst.Counts)
	}
}
