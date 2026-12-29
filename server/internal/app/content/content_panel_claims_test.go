package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type unclaimedPanels struct{}

func (unclaimedPanels) LockPanelClaim(context.Context, int64) (contentports.PanelState, error) {
	return contentports.PanelState{}, domain.ErrNotFound
}

func (unclaimedPanels) SetPanelWriter(context.Context, int64, *int64, *time.Time) error { return nil }

func (unclaimedPanels) MarkPanelWritten(context.Context, int64) error { return nil }

type claimedPanel struct {
	unclaimedPanels
	claim domain.PanelClaim
}

func (p *claimedPanel) LockPanelClaim(context.Context, int64) (contentports.PanelState, error) {
	return contentports.PanelState{Block: domain.Block{Claim: p.claim}}, nil
}

func (p *claimedPanel) SetPanelWriter(_ context.Context, _ int64, sessionID *int64, since *time.Time) error {
	p.claim.SessionID, p.claim.Since = sessionID, since
	return nil
}

type stillClock time.Time

func (c stillClock) Now() time.Time { return time.Time(c) }

func TestKeptWriteRenewsTheClaim(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	session, taken := int64(7), now.Add(-110*time.Minute)
	panel := &claimedPanel{claim: domain.PanelClaim{SessionID: &session, Since: &taken}}
	svc := &Service{clock: stillClock(now)}
	svc.stores.PanelClaims = panel

	if err := svc.settlePanelWrite(context.Background(), panelWrite{sessionID: &session, keep: true}); err != nil {
		t.Fatal(err)
	}
	if panel.claim.Since == nil || !panel.claim.Since.Equal(now) {
		t.Fatalf("kept write: %v", panel.claim.Since)
	}
	if err := svc.settlePanelWrite(context.Background(), panelWrite{sessionID: &session}); err != nil {
		t.Fatal(err)
	}
	if panel.claim.SessionID != nil {
		t.Fatal("a write without keep releases")
	}
}
