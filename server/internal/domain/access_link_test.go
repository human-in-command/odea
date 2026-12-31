package domain_test

import (
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

var linkNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

func pendingLink() domain.AccessLink {
	return domain.AccessLink{ID: 1, UserID: 2, CreatedByUserID: 1, CreatedAt: linkNow, ExpiresAt: linkNow.Add(domain.AccessLinkTTL)}
}

func refusalCode(err error) apiv3.RefusalCode {
	var refusal *domain.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}

func TestAccessLinkStateChanges(t *testing.T) {
	end := linkNow.Add(domain.AccessLinkTTL)
	used := pendingLink()
	used.UsedAt = &linkNow
	cases := []struct {
		name string
		link domain.AccessLink
		at   time.Time
		want domain.AccessLinkState
	}{
		{"new", pendingLink(), linkNow, domain.AccessLinkPending},
		{"last instant", pendingLink(), end.Add(-time.Nanosecond), domain.AccessLinkPending},
		{"expired", pendingLink(), end, domain.AccessLinkExpired},
		{"used stays used", used, end, domain.AccessLinkUsed},
		{"revoked stays revoked", pendingLink().Closed(1, linkNow), end, domain.AccessLinkRevoked},
		{"closed after expiry stays expired", pendingLink().Closed(1, end), end, domain.AccessLinkExpired},
	}
	for _, tc := range cases {
		if got := tc.link.State(tc.at); got != tc.want || !got.Valid() {
			t.Errorf("%s: state = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAccessLinkCreation(t *testing.T) {
	active := domain.AccountStanding{UserID: 2, State: domain.OrgAccountStateActive}
	suspended := domain.AccountStanding{UserID: 2, State: domain.OrgAccountStateSuspended}
	open := pendingLink()
	cases := []struct {
		name   string
		actor  int64
		target domain.AccountStanding
		open   *domain.AccessLink
		at     time.Time
		code   apiv3.RefusalCode
		retire bool
	}{
		{"active account", 1, active, nil, linkNow, "", false},
		{"unknown account", 1, domain.AccountStanding{}, nil, linkNow, apiv3.CodeUnknownAccount, false},
		{"own account", 2, active, nil, linkNow, apiv3.CodeSelf, false},
		{"suspended account", 1, suspended, nil, linkNow, apiv3.CodeAccountDisabled, false},
		{"one pending link per account", 1, active, &open, linkNow, apiv3.CodeAccessLinkPending, false},
		{"expired link is retired", 1, active, &open, open.ExpiresAt, "", true},
	}
	for _, tc := range cases {
		retire, err := domain.PlanAccessLinkCreation(tc.actor, tc.target, tc.open, tc.at)
		if refusalCode(err) != tc.code || retire != tc.retire {
			t.Errorf("%s: retire = %v, err = %v; want %v, %q", tc.name, retire, err, tc.retire, tc.code)
		}
	}
}

func TestAccessLinkRevocation(t *testing.T) {
	link := pendingLink()
	if changed, err := domain.PlanAccessLinkRevocation(link, linkNow); err != nil || !changed {
		t.Fatalf("pending: %v %v", changed, err)
	}
	if changed, err := domain.PlanAccessLinkRevocation(link.Closed(1, linkNow), linkNow); err != nil || changed {
		t.Fatalf("revoked: %v %v", changed, err)
	}
	if _, err := domain.PlanAccessLinkRevocation(link, link.ExpiresAt); refusalCode(err) != apiv3.CodeAccessLinkClosed {
		t.Fatalf("expired: %v", err)
	}
	link.UsedAt = &linkNow
	if _, err := domain.PlanAccessLinkRevocation(link, linkNow); refusalCode(err) != apiv3.CodeAccessLinkClosed {
		t.Fatalf("used: %v", err)
	}
}

func TestAccessLinkUse(t *testing.T) {
	active := domain.AccountStanding{UserID: 2, State: domain.OrgAccountStateActive}
	link := pendingLink()
	creator := domain.AccountStanding{UserID: 1, PlatformAdmin: true, State: domain.OrgAccountStateActive}
	if err := domain.PlanAccessLinkUse(link, active, creator, linkNow); err != nil {
		t.Fatalf("pending: %v", err)
	}
	used := link
	used.UsedAt = &linkNow
	for name, unusable := range map[string]domain.AccessLink{"used": used, "revoked": link.Closed(1, linkNow)} {
		if err := domain.PlanAccessLinkUse(unusable, active, creator, linkNow); refusalCode(err) != apiv3.CodeInvalidAccessLink {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := domain.PlanAccessLinkUse(link, active, creator, link.ExpiresAt); refusalCode(err) != apiv3.CodeInvalidAccessLink {
		t.Errorf("expired: %v", err)
	}
	suspended := domain.AccountStanding{UserID: 2, State: domain.OrgAccountStateSuspended}
	if err := domain.PlanAccessLinkUse(link, suspended, creator, linkNow); refusalCode(err) != apiv3.CodeAccountDisabled {
		t.Errorf("suspended: %v", err)
	}
	demoted, disabled := creator, creator
	demoted.PlatformAdmin = false
	disabled.State = domain.OrgAccountStateSuspended
	for name, lost := range map[string]domain.AccountStanding{"suspended creator": disabled, "creator without the right": demoted, "creator not found": {}} {
		if err := domain.PlanAccessLinkUse(link, active, lost, linkNow); refusalCode(err) != apiv3.CodeInvalidAccessLink {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOnlyAnActiveAdministratorIsRecoveredFromTheServer(t *testing.T) {
	t.Parallel()
	admin := domain.AccountStanding{UserID: 2, PlatformAdmin: true, State: domain.OrgAccountStateActive}
	suspended, member := admin, admin
	suspended.State = domain.OrgAccountStateSuspended
	member.PlatformAdmin = false
	for want, account := range map[apiv3.RefusalCode]domain.AccountStanding{apiv3.CodeAccountDisabled: suspended, apiv3.CodeNotPlatformAdmin: member} {
		if _, err := domain.PlanAccessLinkRecovery(account, nil, linkNow); refusalCode(err) != want {
			t.Errorf("refusal = %v, want %s", err, want)
		}
	}
	open := pendingLink()
	for now, want := range map[time.Time]domain.AuditAction{linkNow: domain.AuditActionAccessLinkRevoke, open.ExpiresAt: domain.AuditActionAccessLinkExpire} {
		if got, err := domain.PlanAccessLinkRecovery(admin, &open, now); err != nil || got != want {
			t.Errorf("ending = %q, %v, want %q", got, err, want)
		}
	}
	open.CreatedByUserID = open.UserID
	if err := domain.PlanAccessLinkUse(open, admin, admin, linkNow); err != nil || !open.FromServer() {
		t.Errorf("a link made from the server must be usable: %v", err)
	}
}
