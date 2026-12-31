package launch

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
)

func TestActionResultKeepsTheReasonCodeOfTheConnector(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v3/connector/actions/1/result",
		strings.NewReader(`{"status":"failed","detail":"d","reason_code":"insecure_address"}`))
	req.Header.Set("Content-Type", "application/json")
	var body actionResultBody
	if err := httpx.DecodeJSON(httptest.NewRecorder(), req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		t.Fatal(err)
	}
	input, err := actionResultInput(body)
	if err != nil || input.ReasonCode != "insecure_address" {
		t.Fatalf("input = %+v, %v", input, err)
	}
}
