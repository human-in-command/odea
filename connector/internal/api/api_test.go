package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

// errorBody is the body of an error answer. It stays free JSON by nature: an
// error body can carry any shape, so the cases below name the shapes they test.
type errorBody map[string]any

// marshaled renders a decoded value as compact JSON, so a test compares the
// wire form without asserting the Go type the decoder chose.
func marshaled(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInterpret(t *testing.T) {
	v, err := Interpret(200, []byte(`{"id": 35}`))
	if err != nil || marshaled(t, v) != `{"id":35}` {
		t.Fatalf("%v %v", v, err)
	}
	if v, err := Interpret(204, nil); v != nil || err != nil {
		t.Errorf("vide : %v %v", v, err)
	}
	var inj *Unreachable
	if _, err := Interpret(200, []byte("<html>")); !errors.As(err, &inj) {
		t.Errorf("html : %v", err)
	}
	var r *Refusal
	_, err = Interpret(409, []byte(`{"error": "non_recus", "why": "des messages", "what_to_do": "lire"}`))
	if !errors.As(err, &r) || r.ErrorName != "non_recus" || r.Error() != "HTTP 409 non_recus : des messages" || r.WhatToDo() != "lire" {
		t.Errorf("%#v", err)
	}
	_, err = Interpret(502, []byte("passerelle"))
	if !errors.As(err, &r) || r.ErrorName != "http_502" || r.Error() != "HTTP 502 http_502 :" {
		t.Errorf("%#v / %q", err, err)
	}
}

type fake struct{ seen *http.Request }

func (f *fake) RoundTrip(r *http.Request) (*http.Response, error) {
	f.seen = r
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok": true}`)), Header: http.Header{}}, nil
}

func TestHeadersWithoutServer(t *testing.T) {
	f := &fake{}
	c := New("http://odea.invalid:7820/", "jeton-de-test")
	c.Http = &http.Client{Transport: f}
	if _, err := c.Do("POST", "/v2/x", struct {
		A string `json:"a"`
	}{"<b>"}, "62"); err != nil {
		t.Fatal(err)
	}
	h := f.seen.Header
	if f.seen.URL.String() != "http://odea.invalid:7820/v2/x" || h.Get("X-Odea-Token") != "jeton-de-test" ||
		h.Get("X-Odea-Session") != "62" || h.Get("Content-Type") != "application/json" || h.Get("User-Agent") != DefaultAgent {
		t.Errorf("%s %v", f.seen.URL, h)
	}
	f.seen = nil
	if _, err := c.Do("GET", "/v2/y", nil, ""); err != nil || f.seen.Header.Get("X-Odea-Session") != "" || f.seen.Header.Get("Content-Type") != "" {
		t.Errorf("%v %v", err, f.seen.Header)
	}
}

func TestDoRawMatchesDo(t *testing.T) {
	f := &fake{}
	c := New("http://odea.invalid:7820/", "jeton-de-test")
	c.Ordered = true
	c.Http = &http.Client{Transport: f}
	raw, v, err := c.DoRaw("GET", "/api/v3/connector/sessions", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"ok": true}` {
		t.Fatalf("raw = %q, want %q", raw, `{"ok": true}`)
	}
	if v == nil {
		t.Fatal("expected decoded value alongside raw bytes")
	}
}

func TestDecodeRefusalTolerant(t *testing.T) {
	t.Run("canonical envelope with object id and unknown field", func(t *testing.T) {
		raw := []byte(`{"z_extra": 1, "error": "not_found", "why": "missing thread", "what_to_do": "check id", "resource": "thread", "id": {"kind": "thread", "n": 42}, "fields": [{"name": "thread", "problem": "unknown"}], "retry_after_s": 5, "details": {"scope": "public"}}`)
		_, err := InterpretOrdered(404, raw)
		var r *Refusal
		if !errors.As(err, &r) {
			t.Fatalf("expected *Refusal, got %v", err)
		}
		if r.Code != 404 || r.ErrorName != "not_found" || r.Why() != "missing thread" || r.WhatToDo() != "check id" {
			t.Fatalf("unexpected refusal fields: code=%d err=%q why=%q what=%q", r.Code, r.ErrorName, r.Why(), r.WhatToDo())
		}
		if r.Envelope == nil || r.Envelope.Error != apiv3.CodeNotFound || r.Envelope.Resource != "thread" || r.Envelope.RetryAfterS != 5 {
			t.Fatalf("unexpected envelope: %+v", r.Envelope)
		}
		if marshaled(t, r.Envelope.ID) != `{"kind":"thread","n":42}` {
			t.Fatalf("unexpected envelope id: %#v", r.Envelope.ID)
		}
		if len(r.Envelope.Fields) != 1 || r.Envelope.Fields[0].Name != "thread" {
			t.Fatalf("unexpected envelope fields: %+v", r.Envelope.Fields)
		}
		if r.Body["z_extra"] != float64(1) {
			t.Fatalf("expected Body to retain extra fields: %#v", r.Body)
		}
		wantOrder := []string{"z_extra", "error", "why", "what_to_do", "resource", "id", "fields", "retry_after_s", "details"}
		if !reflect.DeepEqual(r.PyBody.Keys(), wantOrder) {
			t.Fatalf("PyBody key order = %v, want %v", r.PyBody.Keys(), wantOrder)
		}
	})

	t.Run("fallback to map when details has unexpected shape", func(t *testing.T) {
		raw := []byte(`{"z_first": true, "error": "not_received", "why": "unread messages", "what_to_do": "read them", "details": "not an object", "a_last": 9}`)
		_, err := InterpretOrdered(409, raw)
		var r *Refusal
		if !errors.As(err, &r) {
			t.Fatalf("expected *Refusal, got %v", err)
		}
		if r.Envelope != nil {
			t.Fatalf("expected nil Envelope on fallback, got %+v", r.Envelope)
		}
		if r.Code != 409 || r.ErrorName != "not_received" || r.Why() != "unread messages" || r.WhatToDo() != "read them" {
			t.Fatalf("unexpected refusal on fallback: code=%d err=%q why=%q what=%q", r.Code, r.ErrorName, r.Why(), r.WhatToDo())
		}
		if r.Body["details"] != "not an object" || r.Body["z_first"] != true {
			t.Fatalf("Body lost raw fields: %#v", r.Body)
		}
		wantOrder := []string{"z_first", "error", "why", "what_to_do", "details", "a_last"}
		if !reflect.DeepEqual(r.PyBody.Keys(), wantOrder) {
			t.Fatalf("PyBody key order = %v, want %v", r.PyBody.Keys(), wantOrder)
		}
	})

	t.Run("fallback when fields or error have unexpected types", func(t *testing.T) {
		cases := []struct {
			name    string
			raw     string
			wantErr string
			wantWhy string
		}{
			{
				name:    "fields as string",
				raw:     `{"error": "invalid_field", "why": "bad input", "what_to_do": "fix it", "fields": "not-an-array"}`,
				wantErr: "invalid_field",
				wantWhy: "bad input",
			},
			{
				name:    "retry_after_s as string",
				raw:     `{"error": "too_many_requests", "why": "slow down", "what_to_do": "wait", "retry_after_s": "10s"}`,
				wantErr: "too_many_requests",
				wantWhy: "slow down",
			},
			{
				name:    "error as number",
				raw:     `{"error": 42, "why": "numeric error", "what_to_do": "handle"}`,
				wantErr: "42.0",
				wantWhy: "numeric error",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := InterpretOrdered(422, []byte(tc.raw))
				var r *Refusal
				if !errors.As(err, &r) {
					t.Fatalf("expected *Refusal, got %v", err)
				}
				if r.Envelope != nil {
					t.Fatalf("expected nil Envelope, got %+v", r.Envelope)
				}
				if r.Code != 422 || r.ErrorName != tc.wantErr || r.Why() != tc.wantWhy || r.WhatToDo() == "" {
					t.Fatalf("unexpected refusal: code=%d err=%q why=%q what=%q", r.Code, r.ErrorName, r.Why(), r.WhatToDo())
				}
				if r.PyBody == nil || len(r.PyBody.Keys()) == 0 {
					t.Fatalf("expected PyBody populated, got %#v", r.PyBody)
				}
			})
		}
	})

	t.Run("null body stays empty refusal", func(t *testing.T) {
		_, err := InterpretOrdered(500, []byte(`null`))
		var r *Refusal
		if !errors.As(err, &r) {
			t.Fatalf("expected *Refusal, got %v", err)
		}
		if r.Envelope != nil || r.Code != 500 || r.ErrorName != "http_500" || len(r.Body) != 0 {
			t.Fatalf("unexpected null refusal: %+v", r)
		}
	})
}

func TestNewRefusalErrorNameAndFields(t *testing.T) {
	cases := []struct {
		name string
		code int
		body errorBody
		want string
	}{
		{name: "nil body", code: 502, body: nil, want: "http_502"},
		{name: "empty error string", code: 400, body: errorBody{"error": ""}, want: "http_400"},
		{name: "string error", code: 403, body: errorBody{"error": "forbidden", "why": "denied", "what_to_do": "check token"}, want: "forbidden"},
		{name: "numeric float error", code: 422, body: errorBody{"error": float64(42)}, want: "42.0"},
		{name: "zero float error", code: 422, body: errorBody{"error": float64(0)}, want: "http_422"},
		{name: "false bool error", code: 422, body: errorBody{"error": false}, want: "http_422"},
		{name: "true bool error", code: 422, body: errorBody{"error": true}, want: "True"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRefusal(tc.code, tc.body)
			if r.ErrorName != tc.want {
				t.Fatalf("ErrorName = %q, want %q", r.ErrorName, tc.want)
			}
		})
	}
}

func TestGetConditional(t *testing.T) {
	var seenETag string
	var status int
	var respETag, body string

	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seenETag = r.Header.Get("If-None-Match")
		h := http.Header{}
		if respETag != "" {
			h.Set("ETag", respETag)
		}
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     h,
		}, nil
	})

	c := New("http://odea.invalid:7820", "tok")
	c.Http = &http.Client{Transport: rt}

	status, respETag, body = http.StatusOK, `"v1"`, `{"version":"v1"}`
	res, err := c.GetConditional("/api/v3/connector/catalog", "")
	if err != nil || res.NotModified || res.ETag != `"v1"` || string(res.Raw) != body || seenETag != "" {
		t.Fatalf("200 GET: res=%+v err=%v seenETag=%q", res, err, seenETag)
	}

	status, respETag, body = http.StatusNotModified, `"v1"`, ""
	res, err = c.GetConditional("/api/v3/connector/catalog", `"v1"`)
	if err != nil || !res.NotModified || res.ETag != `"v1"` || seenETag != `"v1"` {
		t.Fatalf("304 GET: res=%+v err=%v seenETag=%q", res, err, seenETag)
	}

	status, respETag, body = http.StatusNotFound, "", `{"error":"not_found"}`
	_, err = c.GetConditional("/api/v3/connector/catalog", `"v1"`)
	var ref *Refusal
	if !errors.As(err, &ref) || ref.Code != http.StatusNotFound {
		t.Fatalf("404 GET: err=%v, want *Refusal 404", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
