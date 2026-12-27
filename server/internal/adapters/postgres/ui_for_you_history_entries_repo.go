package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func (r *UIRepo) ListForYouHistoryEntries(ctx context.Context, userID int64, platformAdmin bool, limit int, now time.Time) ([]uiports.UIForYouHistoryEntryRow, error) {
	rows, err := r.q(ctx).Query(ctx, forYouHistoryEntriesQuery(), userID, platformAdmin, limit, apiv3.ActionLaunchConsentGive)
	if err != nil {
		return nil, fmt.Errorf("query for-you history entries: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.UIForYouHistoryEntryRow, 0, limit)
	var foreignReqs []forYouPendingReqMeta
	var foreignAgentIDs []int64
	for rows.Next() {
		var (
			row                     uiports.UIForYouHistoryEntryRow
			kindStr, rawOutcome     string
			actorID, actorOwnerID   int64
			actorType, actorOwnName string
			actorIsGuest            bool
			teamID                  *int64
			int1, int2              *int
			int3, int4              int
			colorHex                *string
			resultJSON              []byte
		)
		if err := rows.Scan(
			&kindStr, &row.ID, &row.SubState, &rawOutcome,
			&row.Title, &row.Summary, &row.Detail,
			&row.ActorHandle, &actorID, &actorType, &actorOwnerID, &actorOwnName, &actorIsGuest,
			&row.ActorSessionCode, &row.ActorSessionRole, &row.ActorRepo,
			&row.DecidedBy, &row.DecidedByMe, &row.MachineID, &row.MachineName, &row.Tool,
			&row.ThreadID, &row.ThreadSubject, &teamID, &row.SessionID,
			&row.RepositoryID, &row.RepositoryKey, &row.Spaces, &row.AllSpaces,
			&int1, &int2, &int3, &int4,
			&row.UserCode, &row.RequestedIP,
			&row.ColorSlot, &colorHex, &row.CreatedAt, &row.DecidedAt, &resultJSON,
		); err != nil {
			return nil, fmt.Errorf("scan for-you history entry: %w", err)
		}
		row.Kind = apiv3.ForYouHistoryKind(kindStr)
		if row.Kind == apiv3.ForYouHistoryKindLaunchConsent && len(resultJSON) > 0 {
			var res struct {
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			if json.Unmarshal(resultJSON, &res) == nil {
				if res.Error != "" {
					row.Summary = res.Error
				} else {
					row.Summary = res.Message
				}
			}
		}
		row.ActorAgentType = actorType
		row.ColorHex = derefText(colorHex)
		row.Outcome = mapHistoryEntryOutcome(row.Kind, rawOutcome)
		applyEntryIntFields(&row, int1, int2, int3, int4)
		if (row.Kind == apiv3.ForYouHistoryKindDeck || row.Kind == apiv3.ForYouHistoryKindJoinRequest) &&
			actorID > 0 && actorOwnerID > 0 && actorOwnerID != userID && !actorIsGuest &&
			!domain.IsHumanAgentType(actorType) && !domain.IsGuestAgentType(actorType) {
			foreignReqs = append(foreignReqs, forYouPendingReqMeta{
				idx:       len(out),
				agentID:   actorID,
				teamID:    teamID,
				agentType: actorType,
				ownerName: actorOwnName,
			})
			foreignAgentIDs = append(foreignAgentIDs, actorID)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate for-you history entries: %w", err)
	}
	rows.Close()
	r.applyForYouPublicHistoryEntryNames(ctx, out, foreignReqs, foreignAgentIDs, now)
	return out, nil
}

func mapHistoryEntryOutcome(kind apiv3.ForYouHistoryKind, raw string) apiv3.ForYouHistoryOutcome {
	switch kind {
	case apiv3.ForYouHistoryKindDeck:
		return domain.DeckHistoryOutcome(raw == "answered", raw == "expired", raw == "seen")
	case apiv3.ForYouHistoryKindPermission:
		return domain.PermissionHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindLaunchConsent:
		return domain.LaunchConsentHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindJoinRequest:
		return domain.JoinRequestHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindEnrollment:
		return domain.EnrollmentHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindAgentInvite:
		return domain.AgentInviteHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindGatewayProposal:
		return domain.GatewayProposalHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindProjectAlert:
		return domain.ProjectAlertHistoryOutcome(raw)
	default:
		return apiv3.ForYouHistoryOutcomeSeen
	}
}

func applyEntryIntFields(row *uiports.UIForYouHistoryEntryRow, int1, int2 *int, int3, int4 int) {
	switch row.Kind {
	case apiv3.ForYouHistoryKindDeck:
		row.DeckRound = int1
		row.DeckBlocksTotal = int3
		row.DeckBlocksDecided = int4
	case apiv3.ForYouHistoryKindProjectAlert:
		row.BaseVersion = int1
		row.NewVersion = int2
	case apiv3.ForYouHistoryKindGatewayProposal:
		row.DurationH = int1
	}
}

func (r *UIRepo) applyForYouPublicHistoryEntryNames(
	ctx context.Context,
	entries []uiports.UIForYouHistoryEntryRow,
	foreignReqs []forYouPendingReqMeta,
	foreignAgentIDs []int64,
	now time.Time,
) {
	if len(foreignReqs) == 0 {
		return
	}
	pubNames := resolvePublicAgentNames(ctx, r.q(ctx), foreignAgentIDs, nil)
	var teamIDs []int64
	for _, fm := range foreignReqs {
		if fm.teamID != nil && *fm.teamID > 0 {
			teamIDs = append(teamIDs, *fm.teamID)
		}
	}
	availByTeam := lookupAgentAvailabilityRefsByTeams(ctx, r.q(ctx), teamIDs, foreignAgentIDs, now)
	for _, fm := range foreignReqs {
		pn, ok := pubNames[fm.agentID]
		if !ok {
			pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
				OwnerDisplayName: fm.ownerName,
				AgentType:        fm.agentType,
			})
		}
		ref := domain.FormatPublicAgentRef(fm.agentID)
		if fm.teamID != nil && *fm.teamID > 0 {
			if rStr := availByTeam[*fm.teamID][fm.agentID]; rStr != "" {
				ref = rStr
			}
		}
		it := &entries[fm.idx]
		it.ActorHandle = pn.Name
		it.ActorExternal = true
		it.ActorPublicNameSrc = pn.Source
		it.ActorOwnerName = pn.Owner
		it.ActorRef = ref
	}
}
