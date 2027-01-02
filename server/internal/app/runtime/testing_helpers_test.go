package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	runtimeports "odea/server/internal/ports/runtime"
	"odea/shared/apiv3"
)

type stubTxManager struct{}

func (stubTxManager) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (stubTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubClock struct {
	now time.Time
}

func (c *stubClock) Now() time.Time { return c.now }

type recordingEventBus struct {
	events []ports.Event
}

func (b *recordingEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *recordingEventBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

type quietNeighbours struct{}

func (quietNeighbours) AutoSuccessorConfig(context.Context, int64) domain.UserAutoSuccessorConfig {
	return domain.UserAutoSuccessorConfig{}
}

func (quietNeighbours) MaybeTriggerAutoHandoffs(_ context.Context, _ domain.Actor, items []AutoHandoffMetricItem, _ domain.UserAutoSuccessorConfig, _ time.Time) []bool {
	return make([]bool, len(items))
}

func (quietNeighbours) WaitConnectorEvents(context.Context, domain.Actor, time.Duration) (ConnectorWaitResult, error) {
	return ConnectorWaitResult{}, nil
}

func (quietNeighbours) MaybeRecordLaunchConfigDrift(context.Context, domain.Actor, ConnectorSessionMetricInput, string, string, time.Time) {
}

func (quietNeighbours) TerminateSession(context.Context, domain.Actor, int64, string) (domain.Action, error) {
	return domain.Action{}, nil
}

type stubWaitRepo struct {
	runtimeports.PermissionWaitRepository
	runtimeports.PermissionRequestLifecycleRepository
	runtimeports.TurnWaitRepository
	lockedSessions   []int64
	followedSessions []int64
}

func (r *stubWaitRepo) LockSessionRows(_ context.Context, sessionIDs []int64) error {
	r.lockedSessions = append(r.lockedSessions, sessionIDs...)
	return nil
}

func (r *stubWaitRepo) ListOpenPermissionWaitsBatch(_ context.Context, sessionIDs []int64) (map[int64][]domain.OpenPermissionWait, error) {
	r.followedSessions = append(r.followedSessions, sessionIDs...)
	return map[int64][]domain.OpenPermissionWait{}, nil
}

func (r *stubWaitRepo) PermissionWaitExistsForKey(context.Context, int64, string) (bool, error) {
	return false, nil
}

func (r *stubWaitRepo) CreatePermissionWait(context.Context, int64, string, *domain.PermissionBlock, time.Time) (int64, error) {
	return 0, nil
}

func (r *stubWaitRepo) ListOpenPermissionRequestsBatch(context.Context, []int64) (map[int64][]domain.PermissionRequest, error) {
	return map[int64][]domain.PermissionRequest{}, nil
}

func (r *stubWaitRepo) CreateTurnWait(_ context.Context, sessionID, threadID, lineID int64, messageIDs []int64, since, now time.Time) (domain.TurnWait, error) {
	return domain.TurnWait{SessionID: sessionID, ThreadID: threadID, LineID: lineID, MessageIDs: messageIDs, Since: since, CreatedAt: now}, nil
}

func waitStores(repo *stubWaitRepo) Stores {
	return Stores{PermissionWaits: repo, PermissionLifecycle: repo, TurnWaits: repo}
}

type stubSessions map[int64]domain.SessionDetail

func (s stubSessions) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if sess, ok := s[id]; ok {
		return sess, nil
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

type stubThreads struct {
	messagingports.ThreadQueryRepository
	messagingports.TeamMembershipRepository
	messagingports.MessageReadRepository
	messagingports.MessageWriteRepository
	messagingports.ParticipantReadRepository
	threads      map[int64]domain.Thread
	messages     map[int64]domain.Message
	participants map[[3]int64]bool
}

func (r *stubThreads) GetThread(_ context.Context, threadID int64) (domain.Thread, error) {
	if th, ok := r.threads[threadID]; ok {
		return th, nil
	}
	return domain.Thread{}, domain.ErrNotFound
}

func (r *stubThreads) IsTeamMember(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r *stubThreads) GetMessage(_ context.Context, msgID int64) (domain.Message, error) {
	if m, ok := r.messages[msgID]; ok {
		return m, nil
	}
	return domain.Message{}, domain.ErrNotFound
}

func (r *stubThreads) FindParticipant(_ context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	sid := int64(0)
	if sessionID != nil {
		sid = *sessionID
	}
	if r.participants[[3]int64{threadID, agentID, sid}] {
		return domain.ThreadParticipant{ThreadID: threadID, AgentID: agentID, SessionID: sessionID}, true, nil
	}
	return domain.ThreadParticipant{}, false, nil
}

func (r *stubThreads) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return nil, nil
}

func (r *stubThreads) CreateMessage(_ context.Context, m domain.Message) (domain.Message, error) {
	m.ID = 1
	return m, nil
}

func (r *stubThreads) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func messagingOn(repo *stubThreads) *messagingapp.Service {
	return messagingapp.NewService(nil, messagingapp.Stores{
		ThreadQueries:    repo,
		TeamMembership:   repo,
		MessageReads:     repo,
		MessageWrites:    repo,
		ParticipantReads: repo,
		ThreadZDR:        repo,
	}, nil, nil, nil)
}

func assertRefusal(t *testing.T, err error, wantStatus int, wantCode apiv3.RefusalCode) {
	t.Helper()
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal (%d/%s), got %T: %v", wantStatus, wantCode, err, err)
	}
	if ref.HTTPStatus() != wantStatus || ref.Code != wantCode {
		t.Fatalf("got refusal %d/%s (%s), want %d/%s", ref.HTTPStatus(), ref.Code, ref.Why, wantStatus, wantCode)
	}
}
