package launch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// AttachDeclaredSession links a newly declared session to its originating spawn
// action (by explicit action_id or by matching session_key), auto-joins it to
// the spawn's origin thread, and wakes the machine connector so the session
// immediately receives its brief.
func (s *Service) AttachDeclaredSession(
	ctx context.Context,
	machineID int64,
	sess domain.SessionDetail,
	actionID *int64,
) error {
	if machineID <= 0 || sess.ID <= 0 {
		return nil
	}
	if actionID != nil && *actionID > 0 {
		act, err := s.stores.Actions.GetActionByID(ctx, *actionID)
		if err == nil && toolaccounts.IsSpawnActionType(act.Type) && act.TargetSessionID == nil &&
			(act.State == domain.ActionStateRequested || act.State == domain.ActionStateInProgress || act.State == domain.ActionStateDone) {
			actMachineID, _, ownErr := s.stores.Actions.GetActionOwnership(ctx, act.ID)
			if ownErr == nil && actMachineID == machineID {
				return s.attachSpawnedSession(ctx, act, sess)
			}
		}
		if err == nil && toolaccounts.IsSpawnActionType(act.Type) && launchExpired(act) {
			actMachineID, _, ownErr := s.stores.Actions.GetActionOwnership(ctx, act.ID)
			if ownErr == nil && actMachineID == machineID {
				return s.seatLateSession(ctx, act, sess)
			}
		}
	}
	key := strings.TrimSpace(sess.SessionKey)
	if key == "" {
		return nil
	}
	act, err := s.stores.SpawnAttach.FindUnattachedSpawnActionBySessionKey(ctx, machineID, key)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}
	return s.attachSpawnedSession(ctx, act, sess)
}

type spawnAttachParams struct {
	ThreadID         int64           `json:"thread_id"`
	Role             string          `json:"role"`
	HandoffID        int64           `json:"handoff_id"`
	BriefMessageID   int64           `json:"brief_message_id"`
	ApprovedBy       int64           `json:"approved_by"`
	Because          string          `json:"because"`
	TeamThread       bool            `json:"team_thread"`
	TaskContract     json.RawMessage `json:"task_contract"`
	PromptCacheTTL   string          `json:"prompt_cache_ttl"`
	ToolVersionMajor string          `json:"tool_version_major"`
}

func parseSpawnAttachParams(act domain.Action) (spawnAttachParams, int64, int64) {
	var params spawnAttachParams
	var availabilityID int64
	if len(act.Parameters) > 0 {
		_ = json.Unmarshal(act.Parameters, &params)
		var launched struct {
			AvailabilityID float64 `json:"availability_id"`
		}
		if json.Unmarshal(act.Parameters, &launched) == nil {
			availabilityID = parsePositiveInt64Value(launched.AvailabilityID)
		}
	}
	var threadID int64
	if act.OriginThreadID != nil && *act.OriginThreadID > 0 {
		threadID = *act.OriginThreadID
	} else if params.ThreadID > 0 {
		threadID = params.ThreadID
	}
	return params, availabilityID, threadID
}

type spawnAttachResult struct {
	attached           bool
	joined             bool
	joinMsgID          int64
	threadID           int64
	handoffCompleted   bool
	code               string
	completedHandoffID int64
	replacedThreadID   int64
	replacedMsgID      int64
	transferredThreads []domain.HandoffTransferredThread
}

func (s *Service) attachSpawnedSession(ctx context.Context, act domain.Action, sess domain.SessionDetail) error {
	now := s.clock.Now().UTC()
	allowed, err := s.sessionMayTakeLaunch(ctx, sess)
	if err != nil {
		return err
	}
	if !allowed {
		return s.failUnprovenLaunch(ctx, act, now)
	}
	params, availabilityID, threadID := parseSpawnAttachParams(act)
	result, err := s.attachSpawnedSessionTx(ctx, act, sess, params, availabilityID, threadID, now)
	if err != nil || !result.attached {
		return err
	}
	sess.Code = result.code
	s.publishSpawnAttachNotifications(ctx, act, sess, result, now)
	if result.handoffCompleted {
		s.handoffs.AfterHandoffAttached(ctx, result.completedHandoffID, sess, now)
	}
	return nil
}

func (s *Service) attachSpawnedSessionTx(ctx context.Context, act domain.Action, sess domain.SessionDetail, params spawnAttachParams, availabilityID, threadID int64, now time.Time) (spawnAttachResult, error) {
	var result spawnAttachResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		res, txErr := s.attachSpawnedSessionInTx(txCtx, act, sess, params, availabilityID, threadID, now)
		result = res
		return txErr
	})
	if err != nil {
		return spawnAttachResult{}, err
	}
	return result, nil
}

func (s *Service) attachSpawnedSessionInTx(txCtx context.Context, act domain.Action, sess domain.SessionDetail, params spawnAttachParams, availabilityID, threadID int64, now time.Time) (spawnAttachResult, error) {
	var result spawnAttachResult
	attached, txErr := s.stores.SpawnAttach.AttachSessionToSpawnAction(txCtx, act.ID, sess.ID)
	result.attached = attached
	if txErr != nil || !attached {
		return result, txErr
	}
	if availabilityID > 0 {
		if txErr = s.stores.SpawnActions.LinkAvailabilityLiaison(txCtx, availabilityID, sess.ID, now); txErr != nil {
			return result, txErr
		}
	}
	if txErr = s.seatLaunchedSessionInTx(txCtx, act, sess, now); txErr != nil {
		return result, txErr
	}
	// Resolve any handoff associated with this spawn action (by parameter or action_id).
	result.handoffCompleted, result.completedHandoffID, result.transferredThreads, txErr = s.handoffs.CompleteHandoffInAttachTx(
		txCtx, act, sess, params.HandoffID, now,
	)
	if txErr != nil {
		return result, txErr
	}
	if result.handoffCompleted && s.sessions != nil {
		relay, err := s.sessions.GetSessionByID(txCtx, sess.ID)
		if err != nil {
			return result, err
		}
		sess.Code = relay.Code
	}
	result.code = sess.Code
	result.replacedThreadID = threadID
	result.replacedMsgID, txErr = s.sayReplacedInTx(txCtx, act, sess, threadID, now)
	if txErr != nil {
		return result, txErr
	}
	spawnRole := strings.TrimSpace(params.Role)
	if !result.handoffCompleted && sess.Role == "" && spawnRole != "" && !strings.ContainsAny(spawnRole, "\r\n") && len([]rune(spawnRole)) <= 60 && s.sessions != nil {
		if _, txErr = s.stores.SessionMetadata.PatchSession(txCtx, sess.ID, &spawnRole, false, now); txErr != nil {
			return result, txErr
		}
	}
	if domain.HasJSONValue(params.TaskContract) && s.sessions != nil {
		if txErr = s.stores.SessionMetadata.SetSessionTaskContract(txCtx, sess.ID, params.TaskContract); txErr != nil {
			return result, txErr
		}
	}
	if ttl, ok := domain.ParsePromptCacheChoice(params.PromptCacheTTL); ok && ttl != "" && s.sessions != nil && s.stores.SessionMetadata != nil {
		if txErr = s.stores.SessionMetadata.SetSessionPromptCacheTTL(txCtx, sess.ID, string(ttl)); txErr != nil {
			return result, txErr
		}
	}
	if major := strings.TrimSpace(params.ToolVersionMajor); major != "" && s.sessions != nil && s.stores.SessionMetadata != nil {
		if txErr = s.stores.SessionMetadata.SetSessionToolVersionMajor(txCtx, sess.ID, act.TargetInstallationID, major); txErr != nil {
			return result, txErr
		}
	}
	// Only a session launched into a team thread, or its liaison, joins it here: a
	// handoff has moved the threads of the predecessor above.
	result.threadID, result.joined, result.joinMsgID, txErr = s.joinSpawnedSessionThreadInTx(
		txCtx, act, sess, params, availabilityID, threadID, now,
	)
	if txErr != nil {
		return result, txErr
	}
	return result, s.enterSeatThreadsInTx(txCtx, sess, now)
}

func (s *Service) joinSpawnedSessionThreadInTx(
	txCtx context.Context,
	act domain.Action,
	sess domain.SessionDetail,
	params spawnAttachParams,
	availabilityID, threadID int64,
	now time.Time,
) (int64, bool, int64, error) {
	if threadID > 0 && !params.TeamThread && availabilityID == 0 {
		team, err := s.isTeamThread(txCtx, threadID)
		if err != nil {
			return 0, false, 0, err
		}
		if team {
			threadID = 0
		}
	}
	if threadID <= 0 {
		return threadID, false, 0, nil
	}
	if params.TeamThread {
		if err := s.admitTeamSession(txCtx, threadID, sess, now); err != nil {
			return threadID, false, 0, err
		}
	}
	content, evData, err := buildSpawnJoinMessage(act, sess, params)
	if err != nil {
		return threadID, false, 0, err
	}
	joined, msgID, err := s.stores.SpawnAttach.AutoJoinSpawnedSession(
		txCtx, threadID, sess.AgentID, sess.ID, act.RequesterAgentID, params.BriefMessageID, content, evData, now,
	)
	return threadID, joined, msgID, err
}

func buildSpawnJoinMessage(act domain.Action, sess domain.SessionDetail, params spawnAttachParams) (string, []byte, error) {
	requester := strings.TrimSpace(act.RequesterHandle)
	if requester == "" {
		requester = "Odea"
	}
	sessionLabel := fmt.Sprintf("%s#%s", sess.Handle(), sess.Code)
	content := fmt.Sprintf("joined: session spawned by %s (%s)", requester, sessionLabel)
	joinEvent := domain.JoinedEvent{
		Action:      act.ID,
		Actor:       domain.AgentEventActor(requester),
		Cause:       domain.JoinCauseLaunch,
		Participant: sessionLabel,
		SessionID:   sess.ID,
	}
	if params.ApprovedBy > 0 {
		// Trace of the human approval behind a max-tier launch.
		content += fmt.Sprintf(", max level approved by the human in msg %d", params.ApprovedBy)
		joinEvent.ApprovedBy = params.ApprovedBy
	}
	if because := strings.TrimSpace(params.Because); because != "" {
		// Not verified: the agent's own words on why it imposed its choice.
		content += ", choice imposed because: " + because
		joinEvent.Because = because
	}
	// #1007 B: a chain's start line says what was refused before ("started with
	// openrouter; grok refused: quota exhausted").
	if refusals := domain.RefusalsOfParams(act.Parameters); len(refusals) > 0 {
		var launched struct {
			Provider string `json:"provider"`
		}
		_ = json.Unmarshal(act.Parameters, &launched)
		provider := launched.Provider
		content += ", " + domain.FormatChainStart(provider, refusals)
		joinEvent.Refusals = domain.ChainRefusalsOf(refusals)
		joinEvent.Provider = strings.TrimSpace(provider)
	}
	_, evData, err := domain.EncodeEventFields(joinEvent)
	return content, evData, err
}

// publishSpawnAttachNotifications notifies the connector's delivery loop and
// thread subscribers so the newly joined session immediately receives its
// brief and thread history.
func (s *Service) publishSpawnAttachNotifications(ctx context.Context, act domain.Action, sess domain.SessionDetail, result spawnAttachResult, now time.Time) {
	if s.bus == nil {
		return
	}
	joined := domain.LiveSessionJoined{ActionID: act.ID, SessionID: sess.ID}
	if result.threadID > 0 {
		joined.ThreadID = result.threadID
	}
	if result.joinMsgID > 0 {
		joined.MessageID = result.joinMsgID
	}
	if result.handoffCompleted {
		joined.HandoffID = result.completedHandoffID
	}
	s.publishSessionJoined(ctx, sess, joined, now)
	if result.joined && result.threadID > 0 {
		s.publishThreadParticipantJoined(ctx, result.threadID, domain.LiveParticipantJoined(joined), now)
	}
	s.publishTransferredThreadJoins(ctx, act, sess, result, now)
	if result.replacedMsgID > 0 {
		said := domain.LiveMessageCreated{ThreadID: result.replacedThreadID, MessageID: result.replacedMsgID, Event: "invited"}
		s.messaging.PublishThreadScreensEvent(ctx, result.replacedThreadID, said, now)
	}
}

func (s *Service) publishSessionJoined(ctx context.Context, sess domain.SessionDetail, joined domain.LiveSessionJoined, now time.Time) {
	if sess.MachineID <= 0 {
		return
	}
	ev, err := ports.NewEvent(joined, fmt.Sprintf("machine_%d", sess.MachineID), now)
	if err != nil {
		return
	}
	_ = s.bus.Publish(ctx, ev.Channel, ev)
	ev.Channel = shared.ConnectorChannel(sess.MachineID)
	_ = s.bus.Publish(ctx, ev.Channel, ev)
}

func (s *Service) publishThreadParticipantJoined(ctx context.Context, threadID int64, joined domain.LiveParticipantJoined, now time.Time) {
	s.messaging.PublishThreadScreensEvent(ctx, threadID, joined, now)
}

func (s *Service) publishTransferredThreadJoins(ctx context.Context, act domain.Action, sess domain.SessionDetail, result spawnAttachResult, now time.Time) {
	for _, tr := range result.transferredThreads {
		if tr.ThreadID <= 0 || (result.joined && tr.ThreadID == result.threadID) {
			continue
		}
		joined := domain.LiveParticipantJoined{
			ActionID:  act.ID,
			SessionID: sess.ID,
			ThreadID:  tr.ThreadID,
			HandoffID: result.completedHandoffID,
		}
		if tr.MessageID > 0 {
			joined.MessageID = tr.MessageID
		}
		s.publishThreadParticipantJoined(ctx, tr.ThreadID, joined, now)
	}
}

func (s *Service) isTeamThread(ctx context.Context, threadID int64) (bool, error) {
	if s.messaging == nil {
		return false, nil
	}
	return s.messaging.IsTeamThread(ctx, threadID)
}

// admitTeamSession admits a session its owner launched into a team thread, as when they add
// one of their own there.
func (s *Service) admitTeamSession(ctx context.Context, threadID int64, sess domain.SessionDetail, now time.Time) error {
	if s.messaging == nil {
		return nil
	}
	return s.messaging.AdmitTeamSession(ctx, threadID, sess.AgentID, sess.OwnerUserID, now)
}

func (s *Service) attachLaunchDocsInTx(txCtx context.Context, actor domain.Actor, in LaunchSessionInput, tid int64) ([]domain.AttachedDocSummary, error) {
	if len(in.DocIDs) == 0 {
		return nil, nil
	}
	if s.content == nil {
		return nil, fmt.Errorf("content service is required to attach documents during spawn")
	}
	accessMode := domain.DeckAccessModeEdit
	if in.DocReadOnly {
		accessMode = domain.DeckAccessModeRead
	}
	var attachedDocs []domain.AttachedDocSummary
	seen := make(map[int64]struct{}, len(in.DocIDs))
	for _, docID := range in.DocIDs {
		if docID <= 0 {
			return nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Document IDs must be positive integers.",
				"Provide valid document IDs in doc_ids.",
				apiv3.FieldProblem{Name: "doc_ids", Problem: "must contain positive integers"},
			)
		}
		if _, dup := seen[docID]; dup {
			continue
		}
		seen[docID] = struct{}{}
		res, err := s.content.AttachDeckInTx(txCtx, actor, tid, docID, contentapp.AttachDeckOptions{AccessMode: accessMode})
		if err != nil {
			return nil, err
		}
		attachedDocs = append(attachedDocs, domain.AttachedDocSummary{
			ID:         res.DeckID,
			Title:      res.Title,
			AccessMode: domain.DeckAccessMode(res.EffectiveAccessMode),
		})
	}
	return attachedDocs, nil
}

type declaredRepoEntry struct {
	Name string
	Path string
}

func normalizeSlashPath(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}

func normalizeRepoKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "-", "_")
}

func extractDeclaredRepos(rawCaps []byte) []declaredRepoEntry {
	if len(rawCaps) == 0 {
		return nil
	}
	caps := domain.ReadCapabilities(rawCaps)
	out := make([]declaredRepoEntry, 0)
	seen := make(map[string]struct{})
	add := func(name, p string) {
		name = strings.TrimSpace(name)
		p = normalizeSlashPath(p)
		if name == "" && p == "" {
			return
		}
		key := name + "|" + p
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, declaredRepoEntry{Name: name, Path: p})
	}
	for _, item := range caps.RepositoryEntries() {
		repo, text := apiv3.DecodeStoredRepository(item)
		if text != "" {
			add(text, "")
			continue
		}
		add(repo.Name, repo.Path)
	}
	return out
}

func pathMatchesRepoRef(cleanPath, rawRef string, loose bool) bool {
	if cleanPath == "" || rawRef == "" {
		return false
	}
	cleanRef := strings.TrimPrefix(normalizeSlashPath(rawRef), "./")
	if cleanRef == "" {
		return false
	}
	if !loose {
		if cleanPath == cleanRef {
			return true
		}
		return strings.HasSuffix(cleanPath, "/"+cleanRef)
	}
	lp := normalizeRepoKey(cleanPath)
	lr := normalizeRepoKey(cleanRef)
	return lp == lr || strings.HasSuffix(lp, "/"+lr)
}

// resolveLaunchRepository maps a caller-provided project reference (bare name,
// case/dash variant, nested relative suffix like "infra/forge-locale", or full
// path) to the canonical repository name declared by the connector, or to a
// confirmed repository folder path from inventory_choices.
func resolveLaunchRepository(
	rawRepo string,
	installations []domain.Installation,
	targetInstID *int64,
	choices []domain.InventoryChoice,
) (string, string) {
	repo, repoPath, matched := resolveDeclaredLaunchRepository(rawRepo, installations, targetInstID, choices)
	if matched {
		return repo, repoPath
	}
	return strings.TrimSpace(rawRepo), ""
}

// orderedDeclaredRepos collects declared repositories, prioritizing the
// target installation.
func orderedDeclaredRepos(installations []domain.Installation, targetInstID *int64) []declaredRepoEntry {
	ordered := make([]declaredRepoEntry, 0)
	if targetInstID != nil {
		for _, inst := range installations {
			if inst.ID == *targetInstID {
				ordered = append(ordered, extractDeclaredRepos(inst.Capabilities)...)
				break
			}
		}
	}
	for _, inst := range installations {
		if targetInstID != nil && inst.ID == *targetInstID {
			continue
		}
		ordered = append(ordered, extractDeclaredRepos(inst.Capabilities)...)
	}
	return ordered
}

// matchDeclaredRepoByName matches a declared repository by exact name, then
// by normalized name (case and dash/underscore).
func matchDeclaredRepoByName(ordered []declaredRepoEntry, trimmed string) (string, bool) {
	for _, e := range ordered {
		if e.Name != "" && e.Name == trimmed {
			return e.Name, true
		}
	}
	targetKey := normalizeRepoKey(trimmed)
	for _, e := range ordered {
		if e.Name != "" && normalizeRepoKey(e.Name) == targetKey {
			return e.Name, true
		}
	}
	return "", false
}

// matchDeclaredRepoByPath matches a declared repository by exact or suffix
// path, loose suffix first only when no exact match exists.
func matchDeclaredRepoByPath(ordered []declaredRepoEntry, trimmed string) (string, string, bool) {
	for _, loose := range []bool{false, true} {
		for _, e := range ordered {
			if pathMatchesRepoRef(e.Path, trimmed, loose) {
				if e.Name != "" {
					return e.Name, "", true
				}
				return "", e.Path, true
			}
		}
	}
	return "", "", false
}

func confirmedRepositoryPaths(choices []domain.InventoryChoice) []string {
	confirmedPaths := make([]string, 0)
	for _, c := range choices {
		if toolaccounts.NormalizeChoiceKind(c.Kind) == "repository" && toolaccounts.NormalizeChoiceState(c.State) == "confirmed" {
			if p := normalizeSlashPath(c.Key); p != "" {
				confirmedPaths = append(confirmedPaths, p)
			}
		}
	}
	return confirmedPaths
}

func matchConfirmedRepoPath(confirmedPaths []string, trimmed string) (string, bool) {
	for _, loose := range []bool{false, true} {
		for _, p := range confirmedPaths {
			if pathMatchesRepoRef(p, trimmed, loose) {
				return p, true
			}
		}
	}
	targetKey := normalizeRepoKey(trimmed)
	for _, p := range confirmedPaths {
		if normalizeRepoKey(path.Base(p)) == targetKey {
			return p, true
		}
	}
	return "", false
}

func formatLaunchBriefSummary(role, tool, machine string) string {
	var summary string
	switch {
	case role != "" && tool != "" && machine != "":
		summary = fmt.Sprintf("Launch brief: %s (%s, %s)", role, tool, machine)
	case tool != "" && machine != "":
		summary = fmt.Sprintf("Launch brief (%s, %s)", tool, machine)
	default:
		summary = "Launch brief"
	}
	runes := []rune(summary)
	if len(runes) > 200 {
		return string(runes[:199]) + "…"
	}
	return summary
}
