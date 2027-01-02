package worker

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	handoffapp "odea/server/internal/app/handoff"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

const (
	// Stable PostgreSQL advisory lock keys for multi-instance worker mutual exclusion.
	lockKeyWakeups           int64 = 0x61676f7261000001
	lockKeyGateways          int64 = 0x61676f7261000002
	lockKeySecrets           int64 = 0x61676f7261000003
	lockKeyCreditFailover    int64 = 0x61676f7261000004
	lockKeyEndWithoutThread  int64 = 0x61676f7261000005
	lockKeySilentLaunch      int64 = 0x61676f7261000006
	lockKeyDeckReading       int64 = 0x61676f7261000007
	lockKeySweeper           int64 = 0x61676f7261000008
	lockKeyStuckSessions     int64 = 0x61676f7261000009
	lockKeyThreadZDR         int64 = 0x61676f726100000a
	lockKeyWarmHibernate     int64 = 0x61676f726100000b
	lockKeyAutoAnswers       int64 = 0x61676f726100000c
	lockKeyAutoHandoffQueue  int64 = 0x61676f726100000d
	lockKeyRequestFollowup   int64 = 0x61676f726100000e
	lockKeyUpdateCheck       int64 = 0x61676f726100000f
	lockKeyContentEncryption int64 = 0x61676f7261000010
	lockKeyQuestionExpiry    int64 = 0x61676f7261000011
	lockKeyCrewChanges       int64 = 0x61676f7261000012
	lockKeySeatWaits         int64 = 0x61676f7261000013
	lockKeyHandoffEnds       int64 = 0x61676f7261000014

	defaultAutoHandoffQueueInterval = 5 * time.Second
	questionExpiryInterval          = 5 * time.Second
	crewChangesInterval             = 5 * time.Second
	handoffEndsInterval             = 15 * time.Second

	creditAlertTTL = 90 * 24 * time.Hour
	creditAlertCap = 4096

	// skippedTickAlertThreshold is the number of consecutive lock skips after
	// which a worker loop reports an error: one skip is normal mutual exclusion,
	// a run of them means the sweep is halted.
	skippedTickAlertThreshold = 3

	// slowTickThreshold is the tick duration above which a tick is logged even
	// without effect: a tick that runs for seconds and changes nothing is news.
	slowTickThreshold = time.Second
)

type Config struct {
	FastInterval             time.Duration
	AutoHandoffQueueInterval time.Duration
	SweeperInterval          time.Duration
	DisableSweeper           bool
	StaggerLoops             bool
	WakeupBatchLimit         int
	WarmHibernateBatchLimit  int
	EndWithoutThreadGrace    time.Duration
	SilentLaunchDelay        time.Duration
	SilentLaunchWindow       time.Duration
	FilingBreadcrumbDelay    time.Duration
	ColdCloseAfter           time.Duration
	NoAgentCloseAfter        time.Duration
	ArchiveAfter             time.Duration
	SessionExpireAfter       time.Duration
	SessionExpireByAdapter   map[string]time.Duration
	OrphanRequestedTimeout   time.Duration
	OrphanInProgressTimeout  time.Duration
	HandoffGentleEndMaxWait  time.Duration
	ActivityRetentionDays    int
	AuthRetentionDays        int
	LoadRetentionDays        int
	PurgeMaxRows             int
	StuckSessionThreshold    time.Duration
	// Location is the instance time zone of recurring wake-ups (nil: UTC).
	Location *time.Location
	// AutoAnswerNotBefore is the earliest departure of an automatic answer:
	// the start of the server plus domain.AutoAnswerDelay (zero: set by Run).
	AutoAnswerNotBefore time.Time
}

func DefaultConfig() Config {
	return Config{
		FastInterval:             60 * time.Second,
		AutoHandoffQueueInterval: defaultAutoHandoffQueueInterval,
		SweeperInterval:          10 * time.Minute,
		StaggerLoops:             true,
		WakeupBatchLimit:         100,
		WarmHibernateBatchLimit:  DefaultWarmHibernateBatchLimit,
		EndWithoutThreadGrace:    30 * time.Minute,
		SilentLaunchDelay:        90 * time.Second,
		SilentLaunchWindow:       30 * time.Minute,
		FilingBreadcrumbDelay:    2 * time.Minute,
		ColdCloseAfter:           72 * time.Hour,
		NoAgentCloseAfter:        domain.NoAgentCloseAfter,
		ArchiveAfter:             240 * time.Hour,
		SessionExpireAfter:       720 * time.Hour,
		OrphanRequestedTimeout:   10 * time.Minute,
		OrphanInProgressTimeout:  15 * time.Minute,
		HandoffGentleEndMaxWait:  domain.HandoffSoftEndMax,
		ActivityRetentionDays:    7,
		AuthRetentionDays:        90,
		LoadRetentionDays:        int(apiv3.MachineLoadRetention / (24 * time.Hour)),
		PurgeMaxRows:             10000,
		StuckSessionThreshold:    DefaultStuckSessionThreshold,
	}
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if c.FastInterval <= 0 {
		c.FastInterval = d.FastInterval
	}
	if c.AutoHandoffQueueInterval <= 0 {
		c.AutoHandoffQueueInterval = d.AutoHandoffQueueInterval
	}
	if c.FastInterval < c.AutoHandoffQueueInterval {
		c.AutoHandoffQueueInterval = c.FastInterval
	}
	if c.SweeperInterval <= 0 && !c.DisableSweeper {
		c.SweeperInterval = d.SweeperInterval
	}
	if c.WakeupBatchLimit <= 0 {
		c.WakeupBatchLimit = d.WakeupBatchLimit
	}
	if c.WarmHibernateBatchLimit <= 0 {
		c.WarmHibernateBatchLimit = d.WarmHibernateBatchLimit
	}
	if c.EndWithoutThreadGrace <= 0 {
		c.EndWithoutThreadGrace = d.EndWithoutThreadGrace
	}
	if c.SilentLaunchDelay <= 0 {
		c.SilentLaunchDelay = d.SilentLaunchDelay
	}
	if c.SilentLaunchWindow <= 0 {
		c.SilentLaunchWindow = d.SilentLaunchWindow
	}
	if c.FilingBreadcrumbDelay <= 0 {
		c.FilingBreadcrumbDelay = d.FilingBreadcrumbDelay
	}
	if c.ColdCloseAfter <= 0 {
		c.ColdCloseAfter = d.ColdCloseAfter
	}
	if c.NoAgentCloseAfter <= 0 {
		c.NoAgentCloseAfter = d.NoAgentCloseAfter
	}
	if c.ArchiveAfter <= 0 {
		c.ArchiveAfter = d.ArchiveAfter
	}
	if c.SessionExpireAfter <= 0 {
		c.SessionExpireAfter = d.SessionExpireAfter
	}
	if c.OrphanRequestedTimeout <= 0 {
		c.OrphanRequestedTimeout = d.OrphanRequestedTimeout
	}
	if c.OrphanInProgressTimeout <= 0 {
		c.OrphanInProgressTimeout = d.OrphanInProgressTimeout
	}
	if c.HandoffGentleEndMaxWait <= 0 {
		c.HandoffGentleEndMaxWait = d.HandoffGentleEndMaxWait
	}
	if c.ActivityRetentionDays <= 0 {
		c.ActivityRetentionDays = d.ActivityRetentionDays
	}
	if c.AuthRetentionDays <= 0 {
		c.AuthRetentionDays = d.AuthRetentionDays
	}
	if c.LoadRetentionDays <= 0 {
		c.LoadRetentionDays = d.LoadRetentionDays
	}
	if c.PurgeMaxRows <= 0 {
		c.PurgeMaxRows = d.PurgeMaxRows
	}
	if c.StuckSessionThreshold <= 0 {
		c.StuckSessionThreshold = d.StuckSessionThreshold
	}
	return c
}

type pendingThreadEvent struct {
	ThreadID     int64
	Event        domain.LiveEvent
	SkipMachines bool
}

type pendingMachineEvent struct {
	MachineID    int64
	Event        domain.LiveEvent
	DeliveryOnly bool
}

type Stores struct {
	Locks              workerports.LockRepository
	ThreadOutputs      workerports.ThreadOutputRepository
	Wakeups            workerports.WakeupRepository
	Gateways           workerports.GatewayRepository
	Secrets            workerports.SecretRepository
	SecretApprovals    workerports.SecretApprovalRepository
	Actions            workerports.ActionRepository
	CreditRead         workerports.CreditFailoverReadRepository
	CreditOwnerConfig  workerports.CreditOwnerConfigRepository
	CreditArbitration  workerports.CreditArbitrationRepository
	CreditRescue       workerports.CreditRescueRepository
	CreditHandoffCtx   workerports.CreditHandoffContextRepository
	ParentOutage       workerports.ParentOutageRepository
	ThreadlessSessions workerports.ThreadlessSessionRepository
	SilentLaunches     workerports.SilentLaunchRepository
	DeckFilings        workerports.DeckFilingRepository
	WarmHibernate      workerports.WarmHibernateRepository
	ThreadFreshness    workerports.ThreadFreshnessRepository
	AgentlessThreads   workerports.AgentlessThreadRepository
	ThreadEndings      workerports.ThreadEndingRepository
	SessionExpiry      workerports.SessionExpiryRepository
	HandoffSweep       workerports.HandoffSweepRepository
	HandoffActionSweep workerports.HandoffActionSweepRepository
	Cleanup            workerports.CleanupRepository
	AccessExpiry       workerports.AccessExpiryRepository
	StuckSessions      workerports.StuckSessionRepository
	ProjectMarks       ports.ProjectMarksRepository
	ThreadZDR          ports.ThreadZDRNoticeRepository
	AutoAnswers        workerports.AutoAnswerRepository
	RequestFollowups   workerports.RequestFollowupRepository
	QuestionExpiries   workerports.QuestionExpiryRepository
	KeyCredit          *shared.KeyCredit
}

type WarmHibernateOrchestrator interface {
	RequestHandoff(ctx context.Context, actor domain.Actor, sessionID int64, in handoffapp.RequestHandoffInput) (domain.Handoff, error)
	WakeHibernatedHandoffsForThread(ctx context.Context, threadID int64, excludeSessionID *int64) (int, error)
	WakeHibernatedHandoffsForMessage(ctx context.Context, threadID int64, excludeSessionID *int64, msg domain.Message, replyParentSession *int64, humanAuthor bool) (int, []domain.SleepingSession, error)
	WakeHibernatedLineOfSession(ctx context.Context, threadID, sessionID int64) (int, error)
	RetryWaitingHibernatedHandoffs(ctx context.Context) (int, error)
}

type deliveryStateSide interface {
	GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error)
}

type launchSide interface {
	// EndSleepingSession ends a sleeping session on behalf of the
	// end-without-thread loop. It reports false when a wake-up claimed the
	// session first: the wake-up wins, and there is nothing left to end.
	EndSleepingSession(ctx context.Context, sessionID int64, reason string, now time.Time) (bool, error)
	RetryDeferred(ctx context.Context) (int, error)
}

type AutoHandoffQueueDrainer interface {
	DrainAutoHandoffQueue(ctx context.Context) (int, error)
}

type HandoffLaunchRetrier interface {
	RetryRejectedHandoffLaunch(ctx context.Context, handoffID, rejectedActionID int64, reasonCode, reason string) (bool, error)
}

type livenessStore interface {
	ports.PresenceStore
	ports.KVStore
	ports.ExpiryPurger
}

type Service struct {
	tx                   ports.TxManager
	stores               Stores
	bus                  ports.EventBus
	ephemeral            livenessStore
	clock                ports.Clock
	logger               *slog.Logger
	cfg                  Config
	stuck                *StuckSessionDetector
	gestures             shared.GestureRule
	warmHibernate        WarmHibernateOrchestrator
	launches             launchSide
	deliveryStates       deliveryStateSide
	handoffRescuer       handoffapp.ExpiredHandoffRescuer
	handoffLaunchRetrier HandoffLaunchRetrier
	handoffNoteReminder  handoffapp.HandoffNoteReminderSweeper
	subscriptionRequests subscriptionRequestExpirer
	autoHandoffDrainer   AutoHandoffQueueDrainer
	contentEncryption    ContentEncryptionRunner
	crewChanges          CrewChangeRunner
	seatWaits            SeatWaitFollower
	updateCheck          *UpdateChecker
	ticks                workerports.TickMetrics

	mu                   sync.Mutex
	creditAlertsSent     map[creditAlertKey]time.Time
	creditResetWakesSent map[creditResetWakeKey]time.Time
	skippedTicks         map[string]int
}

func (s *Service) SetStuckDetector(d *StuckSessionDetector) {
	if s == nil {
		return
	}
	s.stuck = d
}

func (s *Service) SetTickMetrics(m workerports.TickMetrics) {
	if s == nil {
		return
	}
	s.ticks = m
}

func (s *Service) SetWarmHibernateOrchestrator(orch WarmHibernateOrchestrator, launches launchSide, deliveryStates deliveryStateSide) {
	if s == nil {
		return
	}
	s.warmHibernate = orch
	s.launches = launches
	s.deliveryStates = deliveryStates
}

func (s *Service) SetExpiredHandoffRescuer(r handoffapp.ExpiredHandoffRescuer) {
	if s == nil {
		return
	}
	s.handoffRescuer = r
}

func (s *Service) SetHandoffLaunchRetrier(r HandoffLaunchRetrier) {
	if s == nil {
		return
	}
	s.handoffLaunchRetrier = r
}

func (s *Service) SetHandoffNoteReminderSweeper(r handoffapp.HandoffNoteReminderSweeper) {
	if s == nil {
		return
	}
	s.handoffNoteReminder = r
}

type subscriptionRequestExpirer interface {
	ExpireSubscriptionRequests(ctx context.Context, now time.Time) (int, error)
}

func (s *Service) SetSubscriptionRequestExpirer(e subscriptionRequestExpirer) {
	if s == nil {
		return
	}
	s.subscriptionRequests = e
}

func (s *Service) SetAutoHandoffQueueDrainer(d AutoHandoffQueueDrainer) {
	if s == nil {
		return
	}
	s.autoHandoffDrainer = d
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	bus ports.EventBus,
	ephemeral livenessStore,
	clk ports.Clock,
	logger *slog.Logger,
	cfg Config,
) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		tx:                   tx,
		stores:               stores,
		bus:                  bus,
		ephemeral:            ephemeral,
		clock:                clk,
		logger:               logger,
		cfg:                  cfg.withDefaults(),
		creditAlertsSent:     make(map[creditAlertKey]time.Time),
		creditResetWakesSent: make(map[creditResetWakeKey]time.Time),
		skippedTicks:         make(map[string]int),
	}
}

func (s *Service) AutoAnswerNotBefore() time.Time { return s.cfg.AutoAnswerNotBefore }

// Run starts all fast loops and the periodic sweeper and blocks until ctx is
// cancelled and every worker goroutine has exited cleanly.
func (s *Service) Run(ctx context.Context) {
	if s.cfg.AutoAnswerNotBefore.IsZero() {
		s.cfg.AutoAnswerNotBefore = s.clock.Now().UTC().Add(domain.AutoAnswerDelay)
	}

	type loopSpec struct {
		name     string
		interval time.Duration
		offset   time.Duration
		fn       func(context.Context) (int, error)
	}

	fastLoops := []loopSpec{
		{name: "wakeups", interval: s.cfg.FastInterval, fn: s.RunWakeupsTick},
		{name: "secrets", interval: s.cfg.FastInterval, fn: s.RunSecretsTick},
		{name: "deck_reading", interval: s.cfg.FastInterval, fn: s.RunDeckReadingTick},
		{name: "end_without_thread", interval: s.cfg.FastInterval, fn: s.RunEndWithoutThreadTick},
		{name: "silent_launch", interval: s.cfg.FastInterval, fn: s.RunSilentLaunchTick},
		{name: "request_followup", interval: s.cfg.FastInterval, fn: s.RunRequestFollowupTick},
		{name: "question_expiry", interval: questionExpiryInterval, fn: s.RunQuestionExpiryTick},
		{name: "crew_changes", interval: crewChangesInterval, fn: s.RunCrewChangesTick},
		{name: "handoff_ends", interval: min(handoffEndsInterval, s.cfg.FastInterval), fn: s.RunHandoffEndsTick},
		{name: "seat_waits", interval: s.cfg.FastInterval, fn: s.RunSeatWaitsTick},
		{name: "gateways", interval: s.cfg.FastInterval, fn: s.RunGatewaysTick},
		{name: "credit_failover", interval: s.cfg.FastInterval, fn: s.RunCreditFailoverTick},
		{name: "stuck_sessions", interval: s.cfg.FastInterval, fn: s.RunStuckSessionsTick},
		{name: "thread_zdr", interval: s.cfg.FastInterval, fn: s.RunThreadZDRTick},
		{name: "warm_hibernate", interval: s.cfg.FastInterval, fn: s.RunWarmHibernateTick},
		{name: "auto_answers", interval: s.cfg.FastInterval, fn: s.RunAutoAnswerTick},
		{name: "deferred_retries", interval: s.cfg.FastInterval, fn: s.RunDeferredRetriesTick},
		{name: "content_encryption", interval: s.cfg.FastInterval, fn: s.RunContentEncryptionTick},
		{name: "update_check", interval: s.cfg.FastInterval, fn: s.RunUpdateCheckTick},
	}

	if s.cfg.StaggerLoops && len(fastLoops) > 1 {
		step := s.cfg.FastInterval / time.Duration(len(fastLoops))
		for i := range fastLoops {
			fastLoops[i].offset = time.Duration(i) * step
		}
	}

	loops := fastLoops
	if s.cfg.AutoHandoffQueueInterval > 0 {
		loops = append(loops, loopSpec{
			name:     "auto_handoff_queue",
			interval: s.cfg.AutoHandoffQueueInterval,
			offset:   0,
			fn:       s.RunAutoHandoffQueueTick,
		})
	}
	if !s.cfg.DisableSweeper && s.cfg.SweeperInterval > 0 {
		loops = append(loops, loopSpec{
			name:     "sweeper",
			interval: s.cfg.SweeperInterval,
			offset:   0,
			fn:       s.RunSweeperTick,
		})
	}

	var wg sync.WaitGroup
	for _, lp := range loops {
		lp := lp
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.runPeriodicLoop(ctx, lp.name, lp.interval, lp.offset, lp.fn)
		}()
	}

	<-ctx.Done()
	wg.Wait()
}

func (s *Service) runPeriodicLoop(
	ctx context.Context,
	name string,
	interval, initialDelay time.Duration,
	fn func(context.Context) (int, error),
) {
	if initialDelay > 0 {
		timer := time.NewTimer(initialDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}

	runOnce := func() { s.runTick(ctx, name, fn) }

	runOnce()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runOnce()
		}
	}
}

func (s *Service) runTick(ctx context.Context, name string, fn func(context.Context) (int, error)) {
	// A panic in one tick must not kill the server: the loop reports it and
	// keeps its cadence on the next tick.
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("worker loop tick panicked",
				slog.String("loop", name),
				slog.Any("panic", r),
				slog.String("stack", string(debug.Stack())),
			)
		}
	}()
	start := s.clock.Now()
	n, err := fn(ctx)
	if err != nil && ctx.Err() != nil {
		// The shutdown interrupted the tick: it is neither a failure nor a timing.
		return
	}
	dur := s.clock.Now().Sub(start)
	if s.ticks != nil {
		s.ticks.ObserveWorkerTick(name, dur)
	}
	if err != nil {
		s.logger.Error("worker loop tick failed",
			slog.String("loop", name),
			slog.String("error", err.Error()),
			slog.Float64("duration_ms", durationMs(dur)),
		)
		return
	}
	if tickIsLogged(n, dur) {
		s.logger.Info("worker loop tick completed",
			slog.String("loop", name),
			slog.Int("effects", n),
			slog.Float64("duration_ms", durationMs(dur)),
		)
	}
}

func tickIsLogged(effects int, dur time.Duration) bool {
	return effects > 0 || dur > slowTickThreshold
}

func durationMs(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// A lock held by a neighbouring instance is normal mutual exclusion and stays silent;
// only a run of consecutive skips (the sweep is halted) deserves an error line.
func (s *Service) withTickLock(ctx context.Context, loop string, lockKey int64, fn func(ctx context.Context) error) (bool, error) {
	acquired, err := s.stores.Locks.WithAdvisoryLock(ctx, lockKey, fn)
	if acquired || err != nil {
		s.resetSkippedTicks(loop)
		return acquired, err
	}
	if n := s.recordSkippedTick(loop); n >= skippedTickAlertThreshold {
		s.logger.Error("worker loop tick skipped repeatedly, advisory lock held by another instance",
			slog.String("loop", loop),
			slog.Int("consecutive_skips", n),
		)
	}
	return false, nil
}

func (s *Service) recordSkippedTick(loop string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.skippedTicks[loop]++
	return s.skippedTicks[loop]
}

func (s *Service) resetSkippedTicks(loop string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.skippedTicks, loop)
}
