package orchestration_test

import (
	"testing"

	uihttp "odea/server/internal/adapters/httpapi/ui"
	"odea/server/internal/domain"
)

func TestLotH1EnumFixes(t *testing.T) {
	t.Parallel()

	t.Run("pendingInviteDecidedJSON.state uses PendingInviteState including approved_thread", func(t *testing.T) {
		got := uihttp.PendingInviteDecidedToJSON(uihttp.PendingInviteDecideResult{
			InviteID: 40,
			ThreadID: 5,
			State:    domain.PendingInviteStateApprovedThread,
			Action:   "approve_thread",
		})
		if got.State != domain.PendingInviteStateApprovedThread {
			t.Fatalf("pendingInviteDecidedJSON.State = %q, want %q", got.State, domain.PendingInviteStateApprovedThread)
		}
		if !got.State.Valid() {
			t.Fatalf("pendingInviteDecidedJSON.State %q is not Valid()", got.State)
		}
	})
}
