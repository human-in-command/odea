package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
)

type nulCapture struct{ body string }

func (f *nulCapture) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	f.body = string(raw)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok": true}`)), Header: http.Header{}}, nil
}

// A message holding a real NUL character is refused before encoding, with the
// same message the server gives (GH #2197); a message that really contains the
// six characters `\u0000` passes intact.
func TestDoRawRefusesNULAndPassesLiteralEscape(t *testing.T) {
	c := New("http://odea.invalid:7820/", "jeton-de-test")
	f := &nulCapture{}
	c.Http = &http.Client{Transport: f}

	_, _, err := c.DoRaw("POST", "/api/v3/threads/88/messages", pyjson.O("text", "pl\x00an"), "")
	var r *Refusal
	if !errors.As(err, &r) || r.Code != 422 || r.ErrorName != "invalid_field" {
		t.Fatalf("expected the server's NUL refusal, got %v", err)
	}
	if want := "A text of the request body holds a NUL character (U+0000), which Odea cannot store."; r.Why() != want {
		t.Fatalf("why = %q, want %q", r.Why(), want)
	}
	if want := "Remove it and send again; send binary content as an attachment."; r.WhatToDo() != want {
		t.Fatalf("what_to_do = %q, want %q", r.WhatToDo(), want)
	}
	if f.body != "" {
		t.Fatalf("a NUL body reached the server: %q", f.body)
	}

	literal := `keep \u0000 intact`
	if _, _, err := c.DoRaw("POST", "/api/v3/threads/88/messages", pyjson.O("text", literal), ""); err != nil {
		t.Fatalf("literal escape refused: %v", err)
	}
	if !strings.Contains(f.body, `"keep \\u0000 intact"`) {
		t.Fatalf("literal escape mangled in the sent body: %q", f.body)
	}
}
