package machines

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// The approval card of For You is built from the details of the typed refusal.
func TestExtractRepoRefusalInputReadsLaunchDetails(t *testing.T) {
	ref := domain.Conflict(apiv3.CodeRepositoryNeedsApproval, "why", "do").WithLaunchDetails(apiv3.LaunchRefusalDetails{
		Machine: new("host"), Tool: new("claude-code"), Repository: new("app"),
		Path: new("/home/dev/app"), Key: new("/home/dev/app-key"), MachineID: new(int64(10)),
	})
	got := extractRepoRefusalInput(domain.Actor{}, "asked", "asked-tool", "asked-repo", "/asked", ref, time.Time{})
	if got.MachineName != "host" || got.Tool != "claude-code" || got.RepoName != "app" || got.RawPath != "/home/dev/app" {
		t.Fatalf("card input = %+v", got)
	}
}
