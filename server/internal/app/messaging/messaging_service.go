package messaging

// Messaging service: construction, inputs, publishing and audience helpers.

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

// HibernatedHandoffWaker wakes hibernated handoffs linked to an open thread
// when a real human message arrives, or an agent message that asks them
// something.
type HibernatedHandoffWaker interface {
	WakeHibernatedHandoffsForThread(ctx context.Context, threadID int64, excludeSessionID *int64) (int, error)
	WakeHibernatedHandoffsForMessage(ctx context.Context, threadID int64, excludeSessionID *int64, msg domain.Message, replyParentSession *int64, humanAuthor bool) (int, []domain.SleepingSession, error)
}

type Stores struct {
	TeamMembership        messagingports.TeamMembershipRepository
	ThreadGrants          messagingports.ThreadGrantRepository
	Availability          messagingports.AvailabilityRepository
	AgentResolution       messagingports.AgentResolutionRepository
	AgentIdentity         messagingports.AgentIdentityRepository
	PendingInvites        messagingports.PendingAgentInviteRepository
	OfflineInvitations    messagingports.OfflineInvitationRepository
	ThreadQueries         messagingports.ThreadQueryRepository
	ThreadWrites          messagingports.ThreadWriteRepository
	ThreadLifecycle       messagingports.ThreadLifecycleRepository
	ParticipantReads      messagingports.ParticipantReadRepository
	ParticipantWrites     messagingports.ParticipantWriteRepository
	MessageReads          messagingports.MessageReadRepository
	MessageWrites         messagingports.MessageWriteRepository
	Requests              messagingports.RequestRepository
	OpenRequests          messagingports.ThreadOpenRequestsRepository
	QuestionTiming        messagingports.QuestionTimingRepository
	Announcements         messagingports.AnnouncementRepository
	Reactions             messagingports.ReactionRepository
	Wakeups               messagingports.WakeupRepository
	Receipts              messagingports.ReceiptRepository
	MessageDelivery       messagingports.MessageDeliveryRepository
	Conduct               messagingports.GovernanceConductRepository
	Reminders             messagingports.ReminderReader
	Decisions             messagingports.DecisionRepository
	RequestDetail         messagingports.RequestDetailRepository
	RequestLeave          messagingports.RequestLeaveRepository
	ThreadDecisions       messagingports.ThreadDecisionsRepository
	ThreadMetadataActions messagingports.ThreadMetadataActionsRepository
	MessageHide           messagingports.MessageHideRepository
	ThreadActivity        messagingports.ThreadActivityRepository
	ThreadDetailData      messagingports.ThreadDetailDataRepository
	ThreadTakeovers       messagingports.ThreadTakeoverRepository
	ThreadShades          messagingports.ThreadShadeRepository
	ThreadListViewer      messagingports.ThreadListViewerRepository
	ThreadListStats       messagingports.ThreadListStatsRepository
	ThreadListBundle      messagingports.ThreadListBundleRepository
	ThreadEntry           messagingports.ThreadEntryRepository
	ThreadEntryRequests   messagingports.ThreadEntryRequestsRepository
	ThreadMandate         messagingports.ThreadMandateRepository
	ThreadState           messagingports.ThreadStateRepository
	ThreadSteps           messagingports.ThreadStepRepository
	StepsReminders        messagingports.StepsReminderRepository
	ThreadIdentities      messagingports.ThreadIdentityLookupRepository
	ThreadInvites         messagingports.ThreadInvitesDeliveryRepository
	ThreadMessagesContext messagingports.ThreadMessagesContextRepository
	MessagePayloadData    messagingports.MessagePayloadDataRepository
	ThreadRead            messagingports.ThreadReadRepository
	ThreadView            messagingports.ThreadViewRepository
	UIPostRecipient       messagingports.UIPostRecipientRepository
	UIPostContext         messagingports.UIPostContextRepository
	PublicAgentNames      ports.PublicAgentNameResolver
	ThreadZDR             ports.ThreadZDRRepository
}

// Service implements use cases for threads, participants, messages,
// requests, reactions, wakeups, and real-time event fan-out.
type Service struct {
	tx              ports.TxManager
	stores          Stores
	auth            messagingports.UserLookup
	bus             ports.EventBus
	clock           ports.Clock
	conduct         domain.ConductConfig
	content         *contentapp.Service
	conductRepo     ports.ConductRepository
	hibernatedWaker HibernatedHandoffWaker
	ephemeral       ports.PresenceStore
	logger          *slog.Logger
	location        *time.Location
	secretKeys      domain.SecretKeyRing
}

// SetSecretKeys attaches the AEAD key ring used to decrypt attachment names.
func (s *Service) SetSecretKeys(ring domain.SecretKeyRing) {
	s.secretKeys = ring
}

// SetHibernatedHandoffWaker attaches an optional waker notified after a real
// message commits in an open, non-archived thread.
func (s *Service) SetHibernatedHandoffWaker(w HibernatedHandoffWaker) {
	s.hibernatedWaker = w
}

func (s *Service) SetLocation(loc *time.Location) {
	s.location = loc
}

func (s *Service) SetLogger(logger *slog.Logger) {
	s.logger = logger
}

// SetContentService wires an optional contentapp.Service so CreateThread can attach
// existing documents (--doc) atomically inside the thread-creation transaction.
func (s *Service) SetContentService(c *contentapp.Service) {
	s.content = c
}

// SetConductConfig overrides the write-time conduct thresholds used on
// message creation (for example, setting JournalRefuseAt > 0 to enforce 422).
func (s *Service) SetConductConfig(cfg domain.ConductConfig) {
	s.conduct = cfg
}

// SetConductRepository attaches the optional persistence adapter used to
// record conduct reminders, follow-ups, and guardrail refusals.
func (s *Service) SetConductRepository(repo ports.ConductRepository) {
	s.conductRepo = repo
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	auth messagingports.UserLookup,
	bus ports.EventBus,
	clk ports.Clock,
) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	return &Service{
		tx:      tx,
		stores:  stores,
		auth:    auth,
		bus:     bus,
		clock:   clk,
		conduct: domain.DefaultConductConfig(),
	}
}

type CreateThreadInput struct {
	Subject      string
	Goal         string
	Participants []string
	Access       string
	TeamID       *int64
	RefersTo     *int64
	HumanQuote   string
	DocIDs       []int64
	DocReadOnly  bool
	// WithoutMe opens the thread for its participants without its creator entering it.
	WithoutMe bool
}

type ListThreadsInput struct {
	State    string
	View     string
	Limit    int
	AfterID  int64
	BeforeID int64
}

type ThreadPage struct {
	Items      []domain.ThreadDetail
	Total      int
	HasMore    bool
	NextCursor string
}

type InviteParticipantInput struct {
	ThreadID int64
	AgentRef string
	History  bool
	Reason   string
}

// InviteParticipantResult holds the invited participant and whether it was newly added,
// or the pending invite when owner approval is required.
type InviteParticipantResult struct {
	Participant   domain.ThreadParticipant
	Added         bool
	Thread        domain.ThreadDetail
	Pending       bool
	PendingInvite *domain.PendingAgentInvite

	// Offline is set when the target agent has no live session: the invitation
	// waits for its next session instead of adding a participant.
	Offline              bool
	OfflineInvitationID  int64
	OfflineExpiresAt     time.Time
	OfflineTargetAgentID int64
	OfflineTargetHandle  string
	Warning              string
}

const offlineInvitationTTL = 168 * time.Hour

// DecidePendingInviteInput holds parameters for a human owner deciding a pending team invite.
type DecidePendingInviteInput struct {
	InviteID  int64
	Action    string
	Direction string
}

type DecidePendingInviteResult struct {
	Invite        domain.PendingAgentInvite
	Action        string
	Direction     string
	Participant   *domain.ThreadParticipant
	SystemMessage *domain.Message
}

type PostMessageInput struct {
	ThreadID   int64
	Content    string
	Summary    string
	ReplyTo    *int64
	ReplyToSet bool
	// ReplyToFile is one file of the replied message; it needs an explicit ReplyTo.
	ReplyToFile       *int64
	Files             []int64
	IsRequest         bool
	RequestRecipients []string
	Question          bool
	Announcement      bool
	AnswerMode        string
	Urgency           string
	ExpiresIn         string
	Options           []string
	Recommended       *int
	Confidence        *string
	Stakes            *string
	Replaces          []int64
	Additional        bool
	Confirm           bool
	// ForAgent and ForSession are the already-resolved recipient ids of the
	// 'for' address of a human interface post: the interface handler resolves
	// the address with its own rules and passes the ids here.
	ForAgent   *int64
	ForSession *int64
	// ViewingDoc is the document the human was viewing when posting (write-only).
	ViewingDoc *int64
	// AuthorParticipant adds the posting author to the thread participants
	// inside the transaction, before the message audience is computed. Set by
	// the human interface post handler only.
	AuthorParticipant bool
}

type ListMessagesInput struct {
	ThreadID      int64
	IncludeHidden bool
	Limit         int
	AfterID       int64
	BeforeID      int64
}

type MessagePage struct {
	Items        []domain.Message
	Total        int
	HasMore      bool
	NextCursor   string
	ReadsFrom    int64
	ReceivedUpto int64
}

type UpdateRequestStatusInput struct {
	MessageID  int64
	State      string
	ETAMinutes *int
	Result     string
}

type UpdateRequestStatusResult struct {
	ThreadID  int64
	RequestID int64
	Status    domain.RequestStatus
	All       []domain.RequestStatus
}

type ReactionInput struct {
	ThreadID  int64
	MessageID int64
	Emoji     string
}

type ReactionResult struct {
	ThreadID  int64
	MessageID int64
	Emoji     string
	Set       bool
	Changed   bool
	Groups    []domain.ReactionGroup
}

type CreateWakeupInput struct {
	ThreadID      int64
	Body          string
	In            string
	To            string
	At            string
	Every         string
	EveryInterval string
	Until         string
	Times         *int
}

type CreateWakeupResult struct {
	Wakeup          domain.Wakeup
	SystemMessageID int64
}

type DeleteWakeupResult struct {
	ThreadID        int64
	Number          int
	SystemMessageID int64
}

type CloseThreadInput struct {
	ThreadID   int64
	Conclusion string
	Confirm    bool
}

type ReopenThreadInput struct {
	ThreadID int64
	Reason   string
}

// PublishThreadWakeup fans out a best-effort wakeup event for a thread to its
// thread channel, all participating machines, owning/participating users, and team.
func (s *Service) PublishThreadWakeup(
	ctx context.Context,
	threadID int64,
	live domain.LiveEvent,
	at time.Time,
) {
	s.publishThreadAudience(ctx, threadID, live, at, true)
}

func (s *Service) publishThreadAudience(ctx context.Context, threadID int64, live domain.LiveEvent, occurredAt time.Time, wakeMachines bool) {
	if s == nil || s.bus == nil || threadID <= 0 || s.stores.ThreadQueries == nil || s.stores.ParticipantReads == nil {
		return
	}
	thread, err := s.stores.ThreadQueries.GetThread(ctx, threadID)
	if err != nil {
		return
	}
	parts, err := s.stores.ParticipantReads.ListParticipants(ctx, threadID)
	if err != nil {
		parts = nil
	}
	notifyMach, notifyUsers := collectAudience(thread, parts)
	if !wakeMachines {
		notifyMach = nil
	}
	s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, live, occurredAt)
}

// ResolvePublicAgentNames delegates batch public-name resolution to the
// repository port so adapters share a single PostgreSQL implementation.
func (s *Service) ResolvePublicAgentNames(
	ctx context.Context,
	agentIDs []int64,
	sessionByAgent map[int64]int64,
) map[int64]domain.PublicAgentName {
	if s == nil || len(agentIDs) == 0 {
		return nil
	}
	return s.stores.PublicAgentNames.ResolvePublicAgentNames(ctx, agentIDs, sessionByAgent)
}

// ResolveThreadAgentIDsByRefs delegates thread-scoped legacy handle and bare
// agent name resolution to the repository port.
func (s *Service) ResolveThreadAgentIDsByRefs(
	ctx context.Context,
	threadID int64,
	handles []string,
	bareNames []string,
) []int64 {
	if s == nil || threadID <= 0 || (len(handles) == 0 && len(bareNames) == 0) {
		return nil
	}
	return s.stores.PublicAgentNames.ResolveThreadAgentIDsByRefs(ctx, threadID, handles, bareNames)
}

func (s *Service) publishThreadEvent(
	ctx context.Context,
	th domain.Thread,
	machineIDs []int64,
	userIDs []int64,
	live domain.LiveEvent,
	at time.Time,
) {
	if s.bus == nil {
		return
	}
	ev, err := ports.NewEvent(live, "", at)
	if err != nil || len(ev.Payload) > apiv3.EventPayloadMaxBytes {
		return
	}

	channels := make([]string, 0, 1+len(machineIDs)+len(userIDs))
	channels = append(channels, fmt.Sprintf("thread_%d", th.ID))
	for _, mid := range machineIDs {
		if mid > 0 {
			channels = append(channels, fmt.Sprintf("machine_%d", mid))
		}
	}
	for _, uid := range userIDs {
		if uid > 0 {
			channels = append(channels, fmt.Sprintf("user_%d", uid))
		}
	}
	if th.PublishesToTeamChannel() {
		channels = append(channels, fmt.Sprintf("team_%d", *th.TeamID))
	}

	for _, ch := range channels {
		// Best-effort at-most-once fan-out after the PostgreSQL transaction
		// has already committed; clients catch up via durable cursors.
		ev.Channel = ch
		_ = s.bus.Publish(ctx, ch, ev)
	}
}

func collectAudience(th domain.Thread, parts []domain.ThreadParticipant) ([]int64, []int64) {
	machSeen := make(map[int64]struct{}, len(parts))
	userSeen := make(map[int64]struct{}, len(parts)+1)
	machines := make([]int64, 0, len(parts))
	users := make([]int64, 0, len(parts)+1)

	if th.OwnerUserID != nil && *th.OwnerUserID > 0 {
		userSeen[*th.OwnerUserID] = struct{}{}
		users = append(users, *th.OwnerUserID)
	}
	for _, p := range parts {
		if p.MachineID > 0 {
			if _, ok := machSeen[p.MachineID]; !ok {
				machSeen[p.MachineID] = struct{}{}
				machines = append(machines, p.MachineID)
			}
		}
		if p.OwnerUserID > 0 {
			if _, ok := userSeen[p.OwnerUserID]; !ok {
				userSeen[p.OwnerUserID] = struct{}{}
				users = append(users, p.OwnerUserID)
			}
		}
	}
	return machines, users
}

func mergeUniqueInt64(base, extra []int64) []int64 {
	if len(extra) == 0 {
		return base
	}
	seen := make(map[int64]struct{}, len(base)+len(extra))
	out := make([]int64, 0, len(base)+len(extra))
	for _, v := range base {
		if v <= 0 {
			continue
		}
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	for _, v := range extra {
		if v <= 0 {
			continue
		}
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out
}

func participantKey(agentID int64, sessionID *int64) string {
	if sessionID != nil {
		return fmt.Sprintf("%d:%d", agentID, *sessionID)
	}
	return fmt.Sprintf("%d:0", agentID)
}

func appendUniqueInt64(list []int64, val int64) []int64 {
	if val <= 0 {
		return list
	}
	for _, existing := range list {
		if existing == val {
			return list
		}
	}
	return append(list, val)
}

func (s *Service) enrichMessages(ctx context.Context, msgs []domain.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	statusesByMsg, err := s.stores.Requests.ListRequestStatusesByMessages(ctx, ids)
	if err != nil {
		return err
	}
	reactionsByMsg, err := s.stores.Reactions.ListReactionsByMessages(ctx, ids)
	if err != nil {
		return err
	}
	for i := range msgs {
		msgs[i].RequestStatuses = statusesByMsg[msgs[i].ID]
		msgs[i].Reactions = reactionsByMsg[msgs[i].ID]
	}
	return nil
}
