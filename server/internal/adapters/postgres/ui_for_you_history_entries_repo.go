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

func (r *UIRepo) ListForYouHistoryEntries(ctx context.Context, userID int64, limit int, now time.Time) ([]uiports.UIForYouHistoryEntryRow, error) {
	rows, err := r.q(ctx).Query(ctx, forYouHistoryEntriesQuery(), userID, limit, apiv3.ActionLaunchConsentGive, domain.HumanAddressSuffix)
	if err != nil {
		return nil, fmt.Errorf("query for-you history entries: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.UIForYouHistoryEntryRow, 0, limit)
	deckIdx := map[int64]int{}
	var foreignReqs []forYouPendingReqMeta
	var foreignAgentIDs []int64
	for rows.Next() {
		row, foreign, err := r.scanForYouHistoryEntryRow(rows, userID)
		if err != nil {
			return nil, err
		}
		if row.Kind == apiv3.ForYouHistoryKindDeck {
			deckIdx[row.ID] = len(out)
		}
		if foreign != nil {
			foreign.idx = len(out)
			foreignReqs = append(foreignReqs, *foreign)
			foreignAgentIDs = append(foreignAgentIDs, foreign.agentID)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate for-you history entries: %w", err)
	}
	rows.Close()
	if err := r.applyDeckHistoryTallies(ctx, out, deckIdx); err != nil {
		return nil, err
	}
	r.applyForYouPublicHistoryEntryNames(ctx, out, foreignReqs, foreignAgentIDs, now)
	return out, nil
}

func (r *UIRepo) scanForYouHistoryEntryRow(rows rowScanner, userID int64) (uiports.UIForYouHistoryEntryRow, *forYouPendingReqMeta, error) {
	var (
		row                     uiports.UIForYouHistoryEntryRow
		kindStr, rawOutcome     string
		summaryPtr, detailPtr   *string
		actorID, actorOwnerID   int64
		actorType, actorOwnName string
		actorIsGuest            bool
		rawActor                string
		actorMachine            *string
		actorHidden             bool
		threadKeyID             *string
		teamID                  *int64
		int1, int2              *int
		int3, int4              int
		colorHex                *string
		resultJSON              []byte
		resultKeyID             *string
	)
	if err := rows.Scan(
		&kindStr, &row.ID, &row.SubState, &rawOutcome,
		&row.Title, &summaryPtr, &detailPtr,
		&rawActor, &actorMachine, &actorHidden, &actorID, &actorType, &actorOwnerID, &actorOwnName, &actorIsGuest,
		&row.ActorSessionCode, &row.ActorSessionRole, &row.ActorRepo,
		&row.DecidedBy, &row.DecidedByMe, &row.MachineID, &row.MachineName, &row.Tool,
		&row.ThreadID, &row.ThreadSubject, &threadKeyID, &teamID, &row.SessionID,
		&row.RepositoryID, &row.RepositoryKey, &row.Spaces, &row.AllSpaces,
		&int1, &int2, &int3, &int4,
		&row.UserCode, &row.RequestedIP,
		&row.ColorSlot, &colorHex, &row.CreatedAt, &row.DecidedAt, &resultJSON, &resultKeyID,
	); err != nil {
		return uiports.UIForYouHistoryEntryRow{}, nil, fmt.Errorf("scan for-you history entry: %w", err)
	}
	row.Summary = derefText(summaryPtr)
	row.Detail = derefText(detailPtr)
	row.ActorHandle = historyActorHandle(rawActor, actorMachine, actorType, actorIsGuest, actorHidden)
	row.Kind = apiv3.ForYouHistoryKind(kindStr)
	if row.ThreadID != nil && threadKeyID != nil {
		var err error
		if row.ThreadSubject, err = r.crypto.readThreadText(*row.ThreadID, "subject", threadKeyID, row.ThreadSubject); err != nil {
			return uiports.UIForYouHistoryEntryRow{}, nil, fmt.Errorf("open thread %d subject: %w", *row.ThreadID, err)
		}
		if row.Kind == apiv3.ForYouHistoryKindJoinRequest {
			row.Title = row.ThreadSubject
		}
	}
	if err := r.openForYouHistoryEntryContent(&row, actorOwnerID, summaryPtr, detailPtr, resultKeyID); err != nil {
		return uiports.UIForYouHistoryEntryRow{}, nil, err
	}
	if row.Kind == apiv3.ForYouHistoryKindLaunchConsent && len(resultJSON) > 0 {
		var err error
		if resultJSON, err = r.crypto.openActionJSON(actorOwnerID, "result", resultKeyID, resultJSON); err != nil {
			return uiports.UIForYouHistoryEntryRow{}, nil, fmt.Errorf("open consent action %d result: %w", row.ID, err)
		}
		applyLaunchConsentSummary(&row, resultJSON)
	}
	if row.Kind == apiv3.ForYouHistoryKindSubscriptionRequest {
		if err := applySubscriptionRequestFacts(&row, resultJSON); err != nil {
			return uiports.UIForYouHistoryEntryRow{}, nil, err
		}
	}
	if row.Kind == apiv3.ForYouHistoryKindStructureRequest {
		if err := r.applyStructureRequestFacts(&row, actorOwnerID, resultJSON); err != nil {
			return uiports.UIForYouHistoryEntryRow{}, nil, err
		}
	}
	row.ActorAgentType = actorType
	row.ColorHex = derefText(colorHex)
	if row.Kind == apiv3.ForYouHistoryKindDeck {
		if err := r.applyDeckHistoryFacts(&row, rawOutcome, resultJSON); err != nil {
			return uiports.UIForYouHistoryEntryRow{}, nil, err
		}
	} else {
		row.Outcome = mapHistoryEntryOutcome(row.Kind, rawOutcome)
	}
	applyEntryIntFields(&row, int1, int2, int3, int4)
	if isForeignHistoryActor(row.Kind, actorID, actorOwnerID, userID, actorIsGuest, actorType) {
		return row, &forYouPendingReqMeta{
			agentID: actorID, teamID: teamID, agentType: actorType, ownerName: actorOwnName,
		}, nil
	}
	return row, nil, nil
}

func applySubscriptionRequestFacts(row *uiports.UIForYouHistoryEntryRow, resultJSON []byte) error {
	var facts struct {
		Setting     apiv3.SubscriptionSetting `json:"setting"`
		ValueBefore string                    `json:"value_before"`
		Value       string                    `json:"value"`
	}
	if err := json.Unmarshal(resultJSON, &facts); err != nil {
		return fmt.Errorf("decode subscription request %d facts: %w", row.ID, err)
	}
	row.Setting, row.ValueBefore, row.Value = facts.Setting, facts.ValueBefore, facts.Value
	return nil
}

func applyLaunchConsentSummary(row *uiports.UIForYouHistoryEntryRow, resultJSON []byte) {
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

func (r *UIRepo) openForYouHistoryEntryContent(
	row *uiports.UIForYouHistoryEntryRow,
	actorOwnerID int64,
	summaryPtr, detailPtr, keyID *string,
) error {
	var err error
	switch row.Kind {
	case apiv3.ForYouHistoryKindPermission:
		if row.Summary, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("permission_requests", "reason", actorOwnerID), keyID, summaryPtr); err != nil {
			return fmt.Errorf("open permission %d reason: %w", row.ID, err)
		}
	case apiv3.ForYouHistoryKindJoinRequest:
		if row.ThreadID == nil {
			return nil
		}
		if row.Summary, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("entry_requests", "reason", *row.ThreadID), keyID, summaryPtr); err != nil {
			return fmt.Errorf("open entry request %d reason: %w", row.ID, err)
		}
		if row.Detail, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("entry_requests", "decision_note", *row.ThreadID), keyID, detailPtr); err != nil {
			return fmt.Errorf("open entry request %d decision_note: %w", row.ID, err)
		}
	case apiv3.ForYouHistoryKindAgentInvite:
		if row.ThreadID == nil {
			return nil
		}
		if row.Summary, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("pending_agent_invites", "reason", *row.ThreadID), keyID, summaryPtr); err != nil {
			return fmt.Errorf("open pending agent invite %d reason: %w", row.ID, err)
		}
	case apiv3.ForYouHistoryKindGatewayProposal:
		if row.ThreadID == nil {
			return nil
		}
		if row.Summary, err = r.crypto.readOptionalContentText(domain.ThreadContentScope("gateway_proposals", "reason", *row.ThreadID), keyID, summaryPtr); err != nil {
			return fmt.Errorf("open gateway proposal %d reason: %w", row.ID, err)
		}
	case apiv3.ForYouHistoryKindSessionEnd:
		if row.Detail, err = r.crypto.readOptionalContentText(domain.OwnerContentScope("session_termination_requests", "reason", actorOwnerID), keyID, detailPtr); err != nil {
			return fmt.Errorf("open session end %d reason: %w", row.ID, err)
		}
	}
	return nil
}

func isForeignHistoryActor(kind apiv3.ForYouHistoryKind, actorID, actorOwnerID, userID int64, isGuest bool, actorType string) bool {
	return (kind == apiv3.ForYouHistoryKindDeck || kind == apiv3.ForYouHistoryKindJoinRequest) &&
		actorID > 0 && actorOwnerID > 0 && actorOwnerID != userID && !isGuest &&
		!domain.IsHumanAgentType(actorType) && !domain.IsGuestAgentType(actorType)
}

type deckHistoryRawFacts struct {
	Round             int     `json:"round"`
	AnsweredRound     *int    `json:"answered_round"`
	ReadAnsweredRound *int    `json:"read_answered_round"`
	ThreadState       string  `json:"thread_state"`
	Filed             bool    `json:"filed"`
	DeckThreadID      int64   `json:"deck_thread_id"`
	ContentKeyID      *string `json:"content_key_id"`
	HasQuestion       bool    `json:"has_question"`
}

func (r *UIRepo) applyDeckHistoryFacts(row *uiports.UIForYouHistoryEntryRow, state string, resultJSON []byte) error {
	var raw deckHistoryRawFacts
	if len(resultJSON) == 0 || json.Unmarshal(resultJSON, &raw) != nil {
		return fmt.Errorf("read the facts of for-you history deck %d", row.ID)
	}
	var err error
	if raw.ContentKeyID != nil {
		if row.Title, err = r.crypto.openText("decks", "title", raw.DeckThreadID, raw.ContentKeyID, row.Title); err != nil {
			return fmt.Errorf("decrypt for-you history deck %d title: %w", row.ID, err)
		}
		if raw.HasQuestion {
			if row.Summary, err = r.crypto.openText("decks", "question", raw.DeckThreadID, raw.ContentKeyID, row.Summary); err != nil {
				return fmt.Errorf("decrypt for-you history deck %d question: %w", row.ID, err)
			}
		}
	}
	facts := domain.DeckHistoryFacts{
		State:             state,
		Round:             raw.Round,
		AnsweredRound:     raw.AnsweredRound,
		ThreadState:       raw.ThreadState,
		Filed:             raw.Filed,
		ReadAnsweredRound: raw.ReadAnsweredRound,
	}
	row.Outcome = domain.DeckHistoryOutcomeOf(facts)
	row.DecidedByMe = domain.DeckHistoryDecidedByMe(facts)
	if !row.DecidedByMe {
		row.DecidedBy = ""
	}
	return nil
}

func (r *UIRepo) applyDeckHistoryTallies(ctx context.Context, entries []uiports.UIForYouHistoryEntryRow, deckIdx map[int64]int) error {
	if len(deckIdx) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(deckIdx))
	for id := range deckIdx {
		ids = append(ids, id)
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT b.deck_id, b.thread_id, b.type, b.status, b.choices, b.content_key_id,
		       CASE WHEN b.type = 'text' AND b.choices IS NULL AND d.nature = 'decide' THEN b.content END,
		       d.thread_id, d.nature, d.choice, d.content_key_id, b.archived_at, b.panel_id
		FROM blocks b
		JOIN decks d ON d.id = b.deck_id
		WHERE b.deck_id = ANY($1::bigint[])
	`, ids)
	if err != nil {
		return fmt.Errorf("query for-you history deck blocks: %w", err)
	}
	defer rows.Close()
	blocksByDeck := make(map[int64][]domain.Block, len(ids))
	for rows.Next() {
		var (
			deckID        int64
			blockThreadID int64
			blockType     string
			status        *string
			stored        []byte
			blockKeyID    *string
			content       *string
			deckThreadID  int64
			nature        string
			deckChoices   []byte
			deckKeyID     *string
			archivedAt    *time.Time
			panelID       *int64
		)
		if err := rows.Scan(&deckID, &blockThreadID, &blockType, &status, &stored, &blockKeyID, &content, &deckThreadID, &nature, &deckChoices, &deckKeyID, &archivedAt, &panelID); err != nil {
			return fmt.Errorf("scan for-you history deck block: %w", err)
		}
		if stored, err = r.crypto.openOptJSON("blocks", "choices", blockThreadID, blockKeyID, stored); err != nil {
			return fmt.Errorf("decrypt for-you history deck %d block choices: %w", deckID, err)
		}
		if content, err = r.crypto.openOptText("blocks", "content", blockThreadID, blockKeyID, content); err != nil {
			return fmt.Errorf("decrypt for-you history deck %d block content: %w", deckID, err)
		}
		if deckChoices, err = r.crypto.openOptJSON("decks", "choice", deckThreadID, deckKeyID, deckChoices); err != nil {
			return fmt.Errorf("decrypt for-you history deck %d choice: %w", deckID, err)
		}
		blk := domain.Block{
			DeckID:     deckID,
			Type:       blockType,
			Status:     status,
			Content:    content,
			ArchivedAt: archivedAt,
			PanelID:    panelID,
			Choices:    domain.BlockChoices(blockType, content, stored, nature, domain.ParseDeckChoices(deckChoices)),
		}
		blocksByDeck[deckID] = append(blocksByDeck[deckID], blk)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate for-you history deck blocks: %w", err)
	}
	for id, i := range deckIdx {
		entries[i].DeckBlocksTotal, entries[i].DeckBlocksDecided = domain.DeckHistoryCountsOf(blocksByDeck[id])
	}
	return nil
}

func mapHistoryEntryOutcome(kind apiv3.ForYouHistoryKind, raw string) apiv3.ForYouHistoryOutcome {
	switch kind {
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
	case apiv3.ForYouHistoryKindSubscriptionRequest:
		return domain.SubscriptionRequestHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindSecretApproval:
		return domain.SecretApprovalHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindSessionEnd:
		return domain.SessionEndHistoryOutcome(raw)
	case apiv3.ForYouHistoryKindStructureRequest:
		return domain.StructureRequestHistoryOutcome(raw)
	default:
		return apiv3.ForYouHistoryOutcomeSeen
	}
}

func applyEntryIntFields(row *uiports.UIForYouHistoryEntryRow, int1, int2 *int, int3, int4 int) {
	switch row.Kind {
	case apiv3.ForYouHistoryKindDeck:
		row.DeckRound = int1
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

func historyActorHandle(name string, machine *string, agentType string, isGuest, hidden bool) string {
	if machine == nil || isGuest {
		return name
	}
	return domain.FormatViewedAgentHandle(name, *machine, agentType == domain.AgentTypeHuman, hidden)
}
