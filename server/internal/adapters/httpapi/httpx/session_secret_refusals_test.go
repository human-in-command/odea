package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestExtractCredentialsReadsSessionSecret(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodGet, "/api/v3/me", nil)
	if got := ExtractCredentials(r).SessionSecret; got != "" {
		t.Fatal("no header must give no secret")
	}
	r.Header.Set("X-Odea-Session-Secret", "presented-value")
	if got := ExtractCredentials(r).SessionSecret; string(got) != "presented-value" {
		t.Fatal("the header value must reach the credentials")
	}
}

func TestCountSessionSecretRefusal(t *testing.T) {
	t.Parallel()
	m := NewMetrics(nil)
	m.CountSessionSecretRefusal(string(apiv3.CodeSessionSecretRequired))
	m.CountSessionSecretRefusal(string(apiv3.CodeSessionSecretInvalid))
	m.CountSessionSecretRefusal(string(apiv3.CodeSessionSecretInvalid))
	m.CountSessionSecretRefusal(string(apiv3.CodeSessionEnded))
	m.CountSessionSecretRefusal("")
	(*Metrics)(nil).CountSessionSecretRefusal(string(apiv3.CodeSessionSecretInvalid))

	var series []string
	for _, line := range renderMasked(m) {
		if strings.HasPrefix(line, "odea_session_secret_refusals_total") {
			series = append(series, line)
		}
	}
	want := `odea_session_secret_refusals_total{code="session_secret_required"} 1
odea_session_secret_refusals_total{code="session_secret_invalid"} 2`
	if got := strings.Join(series, "\n"); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
