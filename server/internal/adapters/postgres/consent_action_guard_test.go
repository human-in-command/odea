package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// No writer that takes the action type from its caller creates a consent: the
// refusal comes before any query, so these repositories need no database.
func TestGenericActionWritersRefuseTheConsentType(t *testing.T) {
	ctx := context.Background()
	action := domain.Action{Type: apiv3.ActionLaunchConsentGive}
	_, launchErr := (&OrchestrationRepo{}).CreateAction(ctx, action)
	_, workerErr := (&WorkerRepo{}).CreateWorkerAction(ctx, action)
	_, browseErr := (&UIRepo{}).CreateBrowseAction(ctx, 1, "x", apiv3.ActionLaunchConsentGive, nil, time.Time{})
	_, compactErr := (&UIRepo{}).CreateCompactAction(ctx, uiports.CreateCompactActionParams{ActionType: apiv3.ActionLaunchConsentGive})
	for name, err := range map[string]error{"launch": launchErr, "worker": workerErr, "browse": browseErr, "compact": compactErr} {
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s writer: err = %v, want forbidden", name, err)
		}
	}
}
