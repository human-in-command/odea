package zcode

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type missingService struct{}

func (missingService) Send(string, contract.Signal, time.Duration, bool) *contract.ShimReply {
	return nil
}
func (missingService) Unsubscribed(string) bool { return false }
func (missingService) Log(string)               {}

func TestRepoAllowedFallback(t *testing.T) {
	env := map[string]string{"ODEA_ZCODE_REPOS": "depot-a"}
	var e bytes.Buffer
	if !repoAllowed("depot-a", "/d", 0, env, missingService{}, &e) || !strings.Contains(e.String(), "falling back to local project list") {
		t.Errorf("fallback: %q", e.String())
	}
	e.Reset()
	if repoAllowed("depot-b", "/d", 0, env, missingService{}, &e) {
		t.Error("depot-b hors de la liste de repli")
	}
}
