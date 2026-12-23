package httpx

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

type nulBody struct {
	Content string `json:"content"`
	Request *struct {
		Options []json.RawMessage `json:"options"`
	} `json:"request"`
	Labels map[string]string `json:"labels"`
	Files  []string          `json:"files"`
}

// nulRefusal returns the why of the refusal of a body posted on path, "" when accepted.
func nulRefusal(t *testing.T, path, body string) string {
	t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	var dst nulBody
	err := DecodeJSON(httptest.NewRecorder(), req, &dst, 0)
	if err == nil {
		return ""
	}
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Status != 422 {
		t.Fatalf("%s: %v", body, err)
	}
	return refusal.Why
}

func TestDecodeJSONRefusesNULInTheFieldsItReads(t *testing.T) {
	for body, field := range map[string]string{
		`{"content":"a\u0000b"}`:                                  "`content`",
		`{"request":{"options":[{"label":"a\u0000"}]}}`:           "`request.options`",
		`{"request":{"options":["a\u0000"]}}`:                     "`request.options`",
		`{"files":["ok","\u0000"]}`:                               "`files`",
		`{"labels":{"k\u0000ey":"v"}}`:                            "`labels`",
		`{"labels":{"secretkey":"\u0000"}}`:                       "`labels`",
		`{"request":{"options":[{"deep\u0000":{"x":"y"}}]}}`:      "`request.options`",
		`{"request":{"options":[{"n":1e400,"label":"a\u0000"}]}}`: "`request.options`",
	} {
		why := nulRefusal(t, "/api/v3/threads", body)
		if !strings.HasPrefix(why, field+" holds a NUL character") {
			t.Errorf("%s: why = %q, want field %s", body, why, field)
		}
		if strings.Contains(why, "secretkey") || strings.ContainsRune(why, 0) {
			t.Errorf("%s: the refusal copies received text: %q", body, why)
		}
	}
}

func TestDecodeJSONAcceptsWhatHoldsNoNUL(t *testing.T) {
	for _, body := range []string{
		`{"content":"the text \\u0000 written out"}`,
		`{"request":{"options":["\\u0000"]}}`,
		`{"content":"a","ignored":"b\u0000"}`,
	} {
		if why := nulRefusal(t, "/api/v3/threads", body); why != "" {
			t.Errorf("%s: refused: %s", body, why)
		}
	}
}

func TestDecodeJSONLeavesTheConnectorOut(t *testing.T) {
	const body = `{"content":"a\u0000b"}`
	if why := nulRefusal(t, "/api/v3/threads", body); why == "" {
		t.Error("public route accepted a NUL")
	}
	if why := nulRefusal(t, "/api/v3/connector/activity", body); why != "" {
		t.Errorf("connector route refused: %s", why)
	}
}

func TestDecodeJSONKeysChecksOnlyTheKeysRead(t *testing.T) {
	decode := func(body string) error {
		req := httptest.NewRequest("PATCH", "/api/v3/sessions/1", strings.NewReader(body))
		var raw map[string]json.RawMessage
		return DecodeJSONKeys(httptest.NewRecorder(), req, &raw, 0, "role")
	}
	if err := decode(`{"role":"dev","other":"a\u0000"}`); err != nil {
		t.Errorf("a key the route does not read refused: %v", err)
	}
	if err := decode(`{"role":"a\u0000"}`); err == nil {
		t.Error("a key the route reads accepted a NUL")
	}
}

func TestDecodeOptionalJSONStillRefusesNUL(t *testing.T) {
	decode := func(body string) error {
		req := httptest.NewRequest("POST", "/api/v3/ui/x", strings.NewReader(body))
		var dst struct {
			ThreadID int    `json:"thread_id"`
			Reason   string `json:"reason"`
		}
		return DecodeOptionalJSON(httptest.NewRecorder(), req, &dst, 0)
	}
	if err := decode(`not json`); err != nil {
		t.Errorf("an unreadable optional body refused: %v", err)
	}
	// A wrong type elsewhere does not let the text through.
	if err := decode(`{"thread_id":"x","reason":"a\u0000"}`); err == nil {
		t.Error("NUL accepted")
	}
}
