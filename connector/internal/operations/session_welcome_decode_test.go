package operations

import (
	"reflect"
	"strings"
	"testing"

	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
)

func TestWelcomeSheetDecodeAndRawPreservation(t *testing.T) {
	t.Run("canonical_response_preserves_raw_and_trims_text", func(t *testing.T) {
		payload, err := pyjson.Load([]byte(`{"session_id":42,"code":"ab12","text":"Hello welcome\n\n","access":"command","extra":true}`))
		if err != nil {
			t.Fatal(err)
		}
		g := NewOnes(func(method, path string, body any) (any, error) {
			if method != "GET" || !strings.Contains(path, "/api/v3/sessions/42/welcome") {
				t.Fatalf("unexpected request %s %s", method, path)
			}
			return payload, nil
		}, &local.Identification{SessionID: 42}, nil)
		g.raw = rawOf(g.call)
		g.wakeupLines = func() []string { return []string{"wake-line"} }

		out, err := g.sheet(A{}, nil)
		if err != nil {
			t.Fatalf("sheet: %v", err)
		}
		if out.Text != "Hello welcome\nwake-line" {
			t.Fatalf("Text = %q, want %q", out.Text, "Hello welcome\nwake-line")
		}
		if !reflect.DeepEqual(asBody(out.Raw), asBody(payload)) {
			t.Fatal("expected Raw payload to be preserved for --json")
		}
	})

	t.Run("wrong_type_falls_back_to_pyjson", func(t *testing.T) {
		payload, err := pyjson.Load([]byte(`{"text":12345}`))
		if err != nil {
			t.Fatal(err)
		}
		g := NewOnes(func(method, path string, body any) (any, error) {
			return payload, nil
		}, &local.Identification{SessionID: 42}, nil)
		g.raw = rawOf(g.call)

		out, err := g.sheet(A{}, nil)
		if err != nil {
			t.Fatalf("sheet: %v", err)
		}
		if out.Text != "12345" {
			t.Fatalf("Text = %q, want %q", out.Text, "12345")
		}
	})
}
