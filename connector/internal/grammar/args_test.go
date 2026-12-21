package grammar

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestArgsJSONRoundTripAndValidateInterop(t *testing.T) {
	g := testGrammar(t)

	// Parse a command with int, string, choice, bool flag, multiple option, and unset optional fields.
	req, err := g.Parse([]string{"write", "42", "--file", "a.txt", "--file", "b.txt", "--summary", "hello"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !req.Args.Has("thread") || !req.Args.Has("file") || req.Args.Has("reply_to") {
		t.Fatalf("unexpected Has results: %+v", req.Args)
	}
	if n, ok := req.Args.Int64("thread"); !ok || n != 42 {
		t.Fatalf("Int64(thread) = (%d, %v), want (42, true)", n, ok)
	}
	if req.Args.String("thread") != "42" || req.Args.String("summary") != "hello" {
		t.Fatalf("String mismatch: thread=%q summary=%q", req.Args.String("thread"), req.Args.String("summary"))
	}
	if files := req.Args.List("file"); len(files) != 2 || files[0].String() != "a.txt" || files[1].String() != "b.txt" {
		t.Fatalf("List(file) = %+v", files)
	}

	// MarshalJSON -> Validate round-trip.
	raw, err := json.Marshal(req.Args)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	validated, err := g.Validate("write", raw)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	reMarshaled, err := json.Marshal(validated)
	if err != nil {
		t.Fatalf("re-MarshalJSON: %v", err)
	}
	var m1, m2 map[string]any
	_ = json.Unmarshal(raw, &m1)
	_ = json.Unmarshal(reMarshaled, &m2)
	if !reflect.DeepEqual(m1, m2) {
		t.Fatalf("round-trip JSON mismatch:\n  got:  %s\n  want: %s", reMarshaled, raw)
	}

	// Verify empty list marshals as [] (never null) and SetString/Delete mutate cleanly.
	req2, err := g.Parse([]string{"write", "7"})
	if err != nil {
		t.Fatalf("Parse write 7: %v", err)
	}
	raw2, err := json.Marshal(req2.Args)
	if err != nil {
		t.Fatalf("Marshal write 7: %v", err)
	}
	if !bytes.Contains(raw2, []byte(`"file":[]`)) {
		t.Fatalf("expected empty list as [], got %s", raw2)
	}
	req2.Args.SetString("summary", "updated")
	if req2.Args.String("summary") != "updated" {
		t.Fatalf("SetString failed: %q", req2.Args.String("summary"))
	}
	req2.Args.Delete("summary")
	if req2.Args.Has("summary") {
		t.Fatal("Delete(summary) did not remove key")
	}

	// Verify Validate preserves isTruthy / pyInt semantics on edge inputs.
	vArgs, err := g.Validate("react", []byte(`{"thread":10,"message":20,"reaction":"ok","remove":1}`))
	if err != nil {
		t.Fatalf("Validate react: %v", err)
	}
	if !vArgs.Bool("remove") {
		t.Fatal("expected remove=1 to be truthy")
	}
	if n, ok := vArgs.Int64("thread"); !ok || n != 10 {
		t.Fatalf("Int64(thread) = (%d, %v), want (10, true)", n, ok)
	}
}
