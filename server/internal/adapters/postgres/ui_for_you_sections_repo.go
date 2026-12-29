package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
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
	rows, err := r.q(ctx).Query(ctx, forYouSectionsQuery(), userID, joinSince, now)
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
	}
	return nil
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// ListForYouHandoffMeta returns requester and session metadata keyed by handoff ID.
func (r *UIRepo) ListForYouHandoffMeta(ctx context.Context, handoffIDs []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	meta := make(map[int64]uiports.UIForYouHandoffMetaRow)
	if len(handoffIDs) == 0 {
		return meta, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT h.id,
		       COALESCE(NULLIF(h.requester_name, ''), h.requester_handle, ''),
		       COALESCE(NULLIF(ps.role, ''), ps.code, ''),
		       h.successor_session_id,
		       COALESCE(ss.code, ''),
		       COALESCE(NULLIF(ss.role, ''), ss.code, ''),
		       h.done_at, h.abandoned_at
		FROM handoffs h
		LEFT JOIN sessions ps ON ps.id = h.session_id
		LEFT JOIN sessions ss ON ss.id = h.successor_session_id
		WHERE h.id = ANY($1::bigint[])
	`, handoffIDs)
	if err != nil {
		return nil, fmt.Errorf("list for-you handoff meta: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m uiports.UIForYouHandoffMetaRow
		if rows.Scan(&id, &m.Requester, &m.PrevName, &m.SuccID, &m.SuccCode, &m.SuccName, &m.DoneAt, &m.AbandonedAt) == nil {
			meta[id] = m
		}
	}
	return meta, nil
}
