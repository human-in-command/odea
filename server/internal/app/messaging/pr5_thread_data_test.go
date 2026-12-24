package messaging

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type stubPR5DataRepo struct {
	reqDetail       messagingports.RequestDetailRow
	readsFrom       int64
	reqStatuses     []messagingports.RequestStatusRaw
	decCount        int
	decRows         []messagingports.ThreadDecisionRaw
	userDisplay     string
	humanAgentID    int64
	repoColors      []messagingports.RepoColorRow
	guests          []messagingports.ThreadGuestRaw
	hibernated      []messagingports.HibernatedHandoffRaw
	visibleTo       []string
	pins            []messagingports.ThreadPinRow
	msgCounts       []messagingports.ThreadMessageCountRow
	openReqCounts   []messagingports.ThreadCountRow
	lastMsgs        []messagingports.ThreadLastMessageRaw
	goalCounts      []messagingports.ThreadCountRow
	nextWakeups     []messagingports.ThreadNextWakeupRaw
	teamID          *int64
	involvedAgents  []int64
	teamName        string
	attachments     []messagingports.MessageAttachmentRaw
	files           []messagingports.MessageFileRaw
	extras          []messagingports.MessageExtraRaw
	secrets         []messagingports.MessageSecretMetaRaw
	reactions       []domain.Reaction
	repoCalledCount int
}

func (s *stubPR5DataRepo) GetRequestDetailRow(context.Context, int64) (messagingports.RequestDetailRow, error) {
	return s.reqDetail, nil
}
func (s *stubPR5DataRepo) GetRequestParticipantReadsFrom(context.Context, int64, int64, int64) (int64, error) {
	return s.readsFrom, nil
}
func (s *stubPR5DataRepo) ListRequestStatusRows(context.Context, int64) ([]messagingports.RequestStatusRaw, error) {
	return s.reqStatuses, nil
}
func (s *stubPR5DataRepo) CountThreadDecisions(context.Context, int64) (int, error) {
	return s.decCount, nil
}
func (s *stubPR5DataRepo) ListThreadDecisionRows(context.Context, int64, int64, int) ([]messagingports.ThreadDecisionRaw, error) {
	return s.decRows, nil
}
func (s *stubPR5DataRepo) RecentThreadDecisionsCursor(context.Context, int64, int) (int64, error) {
	return 0, nil
}
func (s *stubPR5DataRepo) GetUserDisplayNameOrLogin(context.Context, int64) (string, error) {
	s.repoCalledCount++
	return s.userDisplay, nil
}
func (s *stubPR5DataRepo) GetDetailHumanAgentID(context.Context, int64) (int64, error) {
	s.repoCalledCount++
	return s.humanAgentID, nil
}
func (s *stubPR5DataRepo) GetHumanAgentIDForUser(context.Context, int64) (int64, error) {
	s.repoCalledCount++
	return s.humanAgentID, nil
}
func (s *stubPR5DataRepo) ListRepoColors(context.Context, int64) ([]messagingports.RepoColorRow, error) {
	s.repoCalledCount++
	return s.repoColors, nil
}
func (s *stubPR5DataRepo) ListThreadGuestsRaw(context.Context, int64) ([]messagingports.ThreadGuestRaw, error) {
	return s.guests, nil
}
func (s *stubPR5DataRepo) ListHibernatedHandoffs(context.Context, []int64) ([]messagingports.HibernatedHandoffRaw, error) {
	s.repoCalledCount++
	return s.hibernated, nil
}
func (s *stubPR5DataRepo) ListThreadVisibleToNames(context.Context, int64) ([]string, error) {
	return s.visibleTo, nil
}
func (s *stubPR5DataRepo) ListThreadPinsForUser(context.Context, int64, []int64) ([]messagingports.ThreadPinRow, error) {
	s.repoCalledCount++
	return s.pins, nil
}
func (s *stubPR5DataRepo) ListThreadMessageCounts(context.Context, []int64) ([]messagingports.ThreadMessageCountRow, error) {
	s.repoCalledCount++
	return s.msgCounts, nil
}
func (s *stubPR5DataRepo) ListThreadOpenRequestCounts(context.Context, []int64) ([]messagingports.ThreadCountRow, error) {
	s.repoCalledCount++
	return s.openReqCounts, nil
}
func (s *stubPR5DataRepo) ListThreadLastMessagesRaw(context.Context, []int64, int64) ([]messagingports.ThreadLastMessageRaw, error) {
	s.repoCalledCount++
	return s.lastMsgs, nil
}
func (s *stubPR5DataRepo) ListThreadGoalMessageCounts(context.Context, []int64, []time.Time) ([]messagingports.ThreadCountRow, error) {
	s.repoCalledCount++
	return s.goalCounts, nil
}
func (s *stubPR5DataRepo) ListThreadNextWakeupsRaw(context.Context, []int64) ([]messagingports.ThreadNextWakeupRaw, error) {
	s.repoCalledCount++
	return s.nextWakeups, nil
}
func (s *stubPR5DataRepo) GetThreadTeamID(context.Context, int64) (*int64, error) {
	return s.teamID, nil
}
func (s *stubPR5DataRepo) ListThreadInvolvedAgentIDs(context.Context, int64) ([]int64, error) {
	return s.involvedAgents, nil
}
func (s *stubPR5DataRepo) GetTeamThreadTeamName(context.Context, int64) (string, error) {
	return s.teamName, nil
}
func (s *stubPR5DataRepo) ListMessageAttachmentsRaw(context.Context, []int64) ([]messagingports.MessageAttachmentRaw, error) {
	s.repoCalledCount++
	return s.attachments, nil
}
func (s *stubPR5DataRepo) ListSeenReplyFiles(context.Context, []int64, int64, int64) (map[int64]domain.ReplyFile, error) {
	return nil, nil
}
func (s *stubPR5DataRepo) ListMessageFilesRaw(context.Context, []int64) ([]messagingports.MessageFileRaw, error) {
	s.repoCalledCount++
	return s.files, nil
}
func (s *stubPR5DataRepo) ListMessageExtrasRaw(context.Context, []int64) ([]messagingports.MessageExtraRaw, error) {
	s.repoCalledCount++
	return s.extras, nil
}
func (s *stubPR5DataRepo) ListThreadSecretMeta(context.Context, int64) ([]messagingports.MessageSecretMetaRaw, error) {
	return s.secrets, nil
}
func (s *stubPR5DataRepo) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return s.reactions, nil
}

func TestPR5ThreadDataDelegationsParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	teamID := int64(42)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubPR5DataRepo{
		reqDetail:      messagingports.RequestDetailRow{ThreadID: 1, ThreadSubject: "subj"},
		readsFrom:      5,
		reqStatuses:    []messagingports.RequestStatusRaw{{AgentID: 2, Name: "a", Mach: "m"}},
		decCount:       3,
		decRows:        []messagingports.ThreadDecisionRaw{{ID: 7, Text: "ok"}},
		userDisplay:    "Louis",
		humanAgentID:   9,
		repoColors:     []messagingports.RepoColorRow{{Repo: "odea", Slot: 1}},
		guests:         []messagingports.ThreadGuestRaw{{Name: "g1"}},
		hibernated:     []messagingports.HibernatedHandoffRaw{{SessionID: 10, ID: 11}},
		visibleTo:      []string{"Louis"},
		pins:           []messagingports.ThreadPinRow{{ThreadID: 1, Kind: "pin"}},
		msgCounts:      []messagingports.ThreadMessageCountRow{{ThreadID: 1, Count: 4}},
		openReqCounts:  []messagingports.ThreadCountRow{{ThreadID: 1, Count: 2}},
		lastMsgs:       []messagingports.ThreadLastMessageRaw{{ThreadID: 1, MessageID: 20}},
		goalCounts:     []messagingports.ThreadCountRow{{ThreadID: 1, Count: 5}},
		nextWakeups:    []messagingports.ThreadNextWakeupRaw{{ThreadID: 1, Body: "ping"}},
		teamID:         &teamID,
		involvedAgents: []int64{2, 3},
		teamName:       "core",
		attachments:    []messagingports.MessageAttachmentRaw{{AttID: 30, MsgID: 20}},
		files:          []messagingports.MessageFileRaw{{MsgID: 20, AttID: 30}},
		extras:         []messagingports.MessageExtraRaw{{ID: 20}},
		secrets:        []messagingports.MessageSecretMetaRaw{{MsgID: 20, RecCnt: 1}},
		reactions:      []domain.Reaction{{ID: 40, Emoji: "👍"}},
	}
	svc := NewService(nil, Stores{
		RequestDetail:         repo,
		ThreadDecisions:       repo,
		ThreadDetailData:      repo,
		ThreadListViewer:      repo,
		ThreadListStats:       repo,
		ThreadMessagesContext: repo,
		MessagePayloadData:    repo,
	}, nil, nil, nil)

	// Empty/non-positive inputs short-circuit without hitting repo.
	if _, _ = svc.GetUserDisplayNameOrLogin(ctx, 0); repo.repoCalledCount != 0 {
		t.Fatalf("expected userID<=0 short-circuit")
	}
	if _, _ = svc.GetDetailHumanAgentID(ctx, 0); repo.repoCalledCount != 0 {
		t.Fatalf("expected userID<=0 short-circuit")
	}
	if _, _ = svc.GetHumanAgentIDForUser(ctx, 0); repo.repoCalledCount != 0 {
		t.Fatalf("expected userID<=0 short-circuit")
	}
	if _, _ = svc.ListRepoColors(ctx, 0); repo.repoCalledCount != 0 {
		t.Fatalf("expected userID<=0 short-circuit")
	}
	if _, _ = svc.ListHibernatedHandoffs(ctx, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty sessionIDs short-circuit")
	}
	if _, _ = svc.ListThreadPinsForUser(ctx, 0, []int64{1}); repo.repoCalledCount != 0 {
		t.Fatalf("expected userID<=0 short-circuit")
	}
	if _, _ = svc.ListThreadPinsForUser(ctx, 1, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty threadIDs short-circuit")
	}
	if _, _ = svc.ListThreadMessageCounts(ctx, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty threadIDs short-circuit")
	}
	if _, _ = svc.ListThreadOpenRequestCounts(ctx, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty threadIDs short-circuit")
	}
	if _, _ = svc.ListThreadLastMessagesRaw(ctx, nil, 1); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty threadIDs short-circuit")
	}
	if _, _ = svc.ListThreadGoalMessageCounts(ctx, []int64{1}, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected mismatched goal slice short-circuit")
	}
	if _, _ = svc.ListThreadNextWakeupsRaw(ctx, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty threadIDs short-circuit")
	}
	if _, _ = svc.ListMessageAttachmentsRaw(ctx, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty msgIDs short-circuit")
	}
	if _, _ = svc.ListMessageFilesRaw(ctx, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty msgIDs short-circuit")
	}
	if _, _ = svc.ListMessageExtrasRaw(ctx, nil); repo.repoCalledCount != 0 {
		t.Fatalf("expected empty msgIDs short-circuit")
	}

	// Non-empty delegations return repository rows verbatim.
	if got, err := svc.GetRequestDetailRow(ctx, 1); err != nil || got.ThreadID != 1 {
		t.Fatalf("GetRequestDetailRow = %+v, %v", got, err)
	}
	if got, err := svc.GetRequestParticipantReadsFrom(ctx, 1, 2, 0); err != nil || got != 5 {
		t.Fatalf("GetRequestParticipantReadsFrom = %d, %v", got, err)
	}
	if got, err := svc.ListRequestStatusRows(ctx, 1); err != nil || len(got) != 1 {
		t.Fatalf("ListRequestStatusRows = %+v, %v", got, err)
	}
	if got, err := svc.CountThreadDecisions(ctx, 1); err != nil || got != 3 {
		t.Fatalf("CountThreadDecisions = %d, %v", got, err)
	}
	if got, err := svc.ListThreadDecisionRows(ctx, 1, 0, 10); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadDecisionRows = %+v, %v", got, err)
	}
	if got, err := svc.GetUserDisplayNameOrLogin(ctx, 1); err != nil || got != "Louis" {
		t.Fatalf("GetUserDisplayNameOrLogin = %q, %v", got, err)
	}
	if got, err := svc.GetDetailHumanAgentID(ctx, 1); err != nil || got != 9 {
		t.Fatalf("GetDetailHumanAgentID = %d, %v", got, err)
	}
	if got, err := svc.GetHumanAgentIDForUser(ctx, 1); err != nil || got != 9 {
		t.Fatalf("GetHumanAgentIDForUser = %d, %v", got, err)
	}
	if got, err := svc.ListRepoColors(ctx, 1); err != nil || len(got) != 1 {
		t.Fatalf("ListRepoColors = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadGuestsRaw(ctx, 1); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadGuestsRaw = %+v, %v", got, err)
	}
	if got, err := svc.ListHibernatedHandoffs(ctx, []int64{10}); err != nil || len(got) != 1 {
		t.Fatalf("ListHibernatedHandoffs = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadVisibleToNames(ctx, 1); err != nil || !reflect.DeepEqual(got, []string{"Louis"}) {
		t.Fatalf("ListThreadVisibleToNames = %v, %v", got, err)
	}
	if got, err := svc.ListThreadPinsForUser(ctx, 1, []int64{1}); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadPinsForUser = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadMessageCounts(ctx, []int64{1}); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadMessageCounts = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadOpenRequestCounts(ctx, []int64{1}); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadOpenRequestCounts = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadLastMessagesRaw(ctx, []int64{1}, 1); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadLastMessagesRaw = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadGoalMessageCounts(ctx, []int64{1}, []time.Time{now}); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadGoalMessageCounts = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadNextWakeupsRaw(ctx, []int64{1}); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadNextWakeupsRaw = %+v, %v", got, err)
	}
	if got, err := svc.GetThreadTeamID(ctx, 1); err != nil || got == nil || *got != 42 {
		t.Fatalf("GetThreadTeamID = %v, %v", got, err)
	}
	if got, err := svc.ListThreadInvolvedAgentIDs(ctx, 1); err != nil || len(got) != 2 {
		t.Fatalf("ListThreadInvolvedAgentIDs = %v, %v", got, err)
	}
	if got, err := svc.GetTeamThreadTeamName(ctx, 1); err != nil || got != "core" {
		t.Fatalf("GetTeamThreadTeamName = %q, %v", got, err)
	}
	if got, err := svc.ListMessageAttachmentsRaw(ctx, []int64{20}); err != nil || len(got) != 1 {
		t.Fatalf("ListMessageAttachmentsRaw = %+v, %v", got, err)
	}
	if got, err := svc.ListMessageFilesRaw(ctx, []int64{20}); err != nil || len(got) != 1 {
		t.Fatalf("ListMessageFilesRaw = %+v, %v", got, err)
	}
	if got, err := svc.ListMessageExtrasRaw(ctx, []int64{20}); err != nil || len(got) != 1 {
		t.Fatalf("ListMessageExtrasRaw = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadSecretMeta(ctx, 1); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadSecretMeta = %+v, %v", got, err)
	}
	if got, err := svc.ListThreadReactionsRaw(ctx, 1); err != nil || len(got) != 1 {
		t.Fatalf("ListThreadReactionsRaw = %+v, %v", got, err)
	}
}
