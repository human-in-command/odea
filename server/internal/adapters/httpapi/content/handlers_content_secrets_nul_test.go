package content

import (
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
)

func TestEntrustSecretAcceptsNULInTheSecretOnly(t *testing.T) {
	for body, accepted := range map[string]bool{
		`{"secret":"a\u0000b"}`:            true,
		`{"value":"a\u0000b"}`:             true,
		`{"secret":"a","note":"b\u0000"}`:  false,
		`{"secret":"a","label":"b\u0000"}`: false,
	} {
		req := httptest.NewRequest("POST", "/api/v3/threads/7/secrets", strings.NewReader(body))
		var dst entrustSecretBody
		err := httpx.DecodeJSON(httptest.NewRecorder(), req, &dst, 0)
		if (err == nil) != accepted {
			t.Errorf("/api/v3/threads/7/secrets %s: err = %v, accepted should be %v", body, err, accepted)
		}
	}
	for body, accepted := range map[string]bool{
		`{"value":"a\u0000b"}`:            true,
		`{"value":"a","note":"b\u0000"}`:  false,
		`{"value":"a","label":"b\u0000"}`: false,
	} {
		req := httptest.NewRequest("POST", "/api/v3/ui/threads/7/secrets", strings.NewReader(body))
		var dst uiEntrustSecretBody
		err := httpx.DecodeJSON(httptest.NewRecorder(), req, &dst, 0)
		if (err == nil) != accepted {
			t.Errorf("/api/v3/ui/threads/7/secrets %s: err = %v, accepted should be %v", body, err, accepted)
		}
	}
}
