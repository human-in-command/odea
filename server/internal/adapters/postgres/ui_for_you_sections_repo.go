package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

var _ uiports.UIForYouSectionsRepository = (*UIRepo)(nil)

// ListForYouSections loads non-thread sections, join requests, and open permissions in one query.
func (r *UIRepo) ListForYouSections(ctx context.Context, userID int64, joinSince, now time.Time) (uiports.UIForYouSectionsData, error) {
	out := uiports.UIForYouSectionsData{
		UIForYouSimpleSections: uiports.UIForYouSimpleSections{
			Disconnections:  make([]uiports.UIForYouDisconnectionRow, 0),
			PendingInvites:  make([]uiports.UIForYouAgentInviteRow, 0),
			GatewayProposal: make([]uiports.UIForYouGatewayProposalRow, 0),
			NewLogins:       make([]uiports.UIForYouLoginRow, 0),
			FactorChanges:   make([]uiports.UIForYouFactorChangeRow, 0),
		},
	}
	out.Extras = &uiports.UIForYouSectionExtras{}
	rows, err := r.q(ctx).Query(ctx, forYouSectionsQuery(), userID, joinSince, now,
		domain.ActionTypePermissionWait, string(apiv3.LaunchConsentRequired), apiv3.ActionLaunchConsentGive)
	if err != nil {
		return out, fmt.Errorf("list for-you sections: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		if err := r.appendForYouSectionRow(rows, &out); err != nil {
			return out, fmt.Errorf("scan for-you section row: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate for-you sections: %w", err)
	}
	return out, nil
}

type forYouSectionScanRow struct {
	section                   string
	ord, id, ref1, ref2, ref3 int64
	opt1, opt2                *int64
	intVal                    int
	ts, ts2, ts3              *time.Time
	b1, b2                    bool
	s1, s2, s3, s4, s5, s6    string
	s7, s8, s9                *string
	s10, s11                  string
	j1, j2                    []byte
	tk1, tk2                  *string
}

func (u *UIRepo) appendForYouSectionRow(rows pgx.Rows, out *uiports.UIForYouSectionsData) error {
	var r forYouSectionScanRow
	if err := rows.Scan(
		&r.section, &r.ord, &r.id, &r.ref1, &r.ref2, &r.ref3, &r.opt1, &r.opt2, &r.intVal,
		&r.ts, &r.ts2, &r.ts3, &r.b1, &r.b2,
		&r.s1, &r.s2, &r.s3, &r.s4, &r.s5, &r.s6, &r.s7, &r.s8, &r.s9, &r.s10, &r.s11,
		&r.j1, &r.j2, &r.tk1, &r.tk2,
	); err != nil {
		return err
	}
	switch r.section {
	case "disconnect":
		out.Disconnections = append(out.Disconnections, uiports.UIForYouDisconnectionRow{
			MachineID: r.id, Machine: r.s1, Tool: r.s2, Since: r.ts, Reason: r.s3, Reconnectable: r.b1,
		})
	case "invite":
		subject, err := u.crypto.readThreadText(r.ref1, "subject", r.tk1, r.s1)
		if err != nil {
			return fmt.Errorf("open thread %d subject: %w", r.ref1, err)
		}
		reason, err := u.crypto.readContentText(domain.ThreadContentScope("pending_agent_invites", "reason", r.ref1), r.tk2, r.s3)
		if err != nil {
			return fmt.Errorf("open pending invite %d reason: %w", r.id, err)
		}
		out.PendingInvites = append(out.PendingInvites, uiports.UIForYouAgentInviteRow{
			ID: r.id, ThreadID: r.ref1, ThreadSubject: subject, TeamID: r.ref2, TeamName: r.s2,
			TargetAgentID: r.ref3, TargetAgentName: r.s4, TargetMachineName: r.s5, TargetSessionID: r.opt1,
			RequesterHandle: r.s6, Reason: reason, CreatedAt: derefTime(r.ts),
		})
	case "gateway":
		subject, err := u.crypto.readThreadText(r.ref1, "subject", r.tk1, r.s1)
		if err != nil {
			return fmt.Errorf("open thread %d subject: %w", r.ref1, err)
		}
		var targetGW *int64
		if r.b2 {
			v := r.ref2
			targetGW = &v
		}
		out.GatewayProposal = append(out.GatewayProposal, uiports.UIForYouGatewayProposalRow{
			ID: r.id, ThreadID: r.ref1, ThreadSubject: subject, Name: r.s2, DurationH: r.intVal,
			IncludeHistory: r.b1, Permissions: r.s3, RequesterHandle: r.s4, CreatedAt: derefTime(r.ts),
			Action: r.s5, TargetGatewayID: targetGW, ReadUpTo: r.opt1,
		})
	case "login":
		out.NewLogins = append(out.NewLogins, uiports.UIForYouLoginRow{
			ID: r.id, At: derefTime(r.ts), OK: r.b1, IP: r.s1, Origin: r.s2, Browser: r.s3, NewIP: r.b2, Method: r.s4,
		})
	case "factor":
		out.FactorChanges = append(out.FactorChanges, uiports.UIForYouFactorChangeRow{
			ID: r.id, At: derefTime(r.ts), Action: domain.AuthFactorAction(r.s4), Kind: domain.AuthFactorKind(r.s5),
			Label: r.s6, IP: r.s1, Origin: r.s2, Browser: r.s3,
		})
	case "join_request":
		subject, err := u.crypto.readThreadText(r.ref1, "subject", r.tk1, r.s1)
		if err != nil {
			return fmt.Errorf("open thread %d subject: %w", r.ref1, err)
		}
		reason, err := u.crypto.readContentText(domain.ThreadContentScope("entry_requests", "reason", r.ref1), r.tk2, r.s6)
		if err != nil {
			return fmt.Errorf("open join request %d reason: %w", r.id, err)
		}
		out.JoinRequests = append(out.JoinRequests, uiports.UIForYouJoinRequestRow{
			ID: r.id, ThreadID: r.ref1, Subject: subject, TeamID: r.opt1, AgentID: r.ref2,
			AgentName: r.s2, AgentType: r.s3, MachineName: r.s4, OwnerUserID: r.opt2, OwnerName: r.s5,
			SessionCode: r.s7, SessionRole: r.s8, Repo: r.s9, Reason: reason, CreatedAt: derefTime(r.ts),
			ThreadScope: r.s10, ThreadOwnerUserID: r.ref3, TeamVisibility: r.s11, ViewerIsTeamMember: r.b1,
		})
	case "permission":
		inputRaw, err := u.crypto.openPermissionJSON(r.ref2, "input", r.tk2, r.j1)
		if err != nil {
			return fmt.Errorf("open permission request %d input: %w", r.id, err)
		}
		optionsRaw, err := u.crypto.openPermissionJSON(r.ref2, "options", r.tk2, r.j2)
		if err != nil {
			return fmt.Errorf("open permission request %d options: %w", r.id, err)
		}
		out.OpenPermissions = append(out.OpenPermissions, uiports.UIForYouPermissionRow{
			ID: r.id, RequestID: r.s1, SessionID: r.ref1, Kind: r.s2, Tool: r.s3,
			InputRaw: inputRaw, InputTruncated: r.b1, InputSHA256: r.s4,
			OptionsRaw: optionsRaw, State: r.s5, Since: r.ts, ExpiresOn: r.ts2, CreatedAt: derefTime(r.ts3),
			SessionCode: r.s6, SessionRole: r.s7, Handle: derefText(r.s8), AgentType: derefText(r.s9),
			Repo: r.s10, Machine: r.s11,
		})
	case "wait_card":
		u.appendForYouWaitCard(&r, out.Extras)
	case "consent_installation":
		out.Extras.Consent.Installations = append(out.Extras.Consent.Installations, consentInstallationOf(&r, r.opt1))
	case "consent_action":
		u.appendForYouConsentAction(&r, out.Extras)
	case "consent_choice":
		out.Extras.Consent.Choices = append(out.Extras.Consent.Choices, uiports.LaunchInventoryChoice{
			MachineID: r.ref1, Kind: r.s1, Key: r.s2, State: r.s3,
		})
	case "repo_color":
		out.Extras.RepoColors = append(out.Extras.RepoColors, uiports.UIRepoColorSlot{Repo: r.s1, Slot: r.intVal, Color: r.s7})
	}
	return nil
}

func (u *UIRepo) appendForYouWaitCard(row *forYouSectionScanRow, extras *uiports.UIForYouSectionExtras) {
	if extras.WaitCardsErr != nil {
		return
	}
	card := uiports.PermissionWaitCard{
		ID: row.id, SessionID: row.ref1, Key: row.s1, Tool: row.s2, Handle: row.s3, AgentType: row.s4,
		Repo: row.s5, Machine: row.s6, SessionCode: row.s10, SessionRole: row.s11, RequestedAt: derefTime(row.ts),
	}
	if err := u.openPermissionWaitCard(&card, row.ref2, row.tk2, row.j1); err != nil {
		extras.WaitCardsErr = err
		return
	}
	extras.WaitCards = append(extras.WaitCards, card)
}

func (u *UIRepo) appendForYouConsentAction(row *forYouSectionScanRow, extras *uiports.UIForYouSectionExtras) {
	result, err := u.crypto.openActionJSON(row.ref2, "result", row.tk2, row.j1)
	if err != nil {
		extras.ConsentErr = fmt.Errorf("open consent action %d result: %w", row.id, err)
		return
	}
	extras.Consent.Actions = append(extras.Consent.Actions, uiports.ConsentActionRow{
		InstallationID: row.ref1, ActionID: row.id, State: row.s1, FinishedAt: row.ts, Result: result,
	})
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func consentInstallationOf(row *forYouSectionScanRow, account *int64) uiports.ConsentInstallationRow {
	inst := uiports.ConsentInstallationRow{LastActivityAt: row.ts2}
	inst.Installation.MachineID, inst.Installation.MachineName = row.ref1, row.s1
	inst.Installation.ID, inst.Installation.Tool = row.id, row.s2
	inst.Installation.ToolAccountID, inst.Installation.Capabilities = account, row.j1
	inst.Installation.LaunchConsent = launchConsentFromColumns(row.s7, row.s8)
	inst.Installation.MeasuredAt = row.ts
	return inst
}
