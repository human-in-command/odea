package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/adapters/s3"
	"odea/server/internal/adapters/valkey"
	authapp "odea/server/internal/app/auth"
	contentapp "odea/server/internal/app/content"
	handoffapp "odea/server/internal/app/handoff"
	incidentsapp "odea/server/internal/app/incidents"
	launchapp "odea/server/internal/app/launch"
	machinesapp "odea/server/internal/app/machines"
	memoryapp "odea/server/internal/app/memory"
	messagingapp "odea/server/internal/app/messaging"
	projectsapp "odea/server/internal/app/projects"
	runtimeapp "odea/server/internal/app/runtime"
	sessionapp "odea/server/internal/app/session"
	appshared "odea/server/internal/app/shared"
	structuresapp "odea/server/internal/app/structures"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	uiapp "odea/server/internal/app/ui"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
)

type buildInfo struct {
	version           string
	commit            string
	unknownMigrations []string
}

func buildHandler(ctx, runCtx context.Context, cfg config, clk ports.Clock, logger *slog.Logger, cleanups *cleanupStack, build buildInfo) (http.Handler, *workerapp.Service, error) {
	if err := prepareThumbnailCacheDir(cfg); err != nil {
		return nil, nil, err
	}
	if cfg.DatabaseURL == "" {
		return httpapi.NewRouter(httpapi.Dependencies{
			Version:           build.version,
			Commit:            build.commit,
			Clock:             clk,
			Logger:            logger,
			ShutdownCtx:       runCtx,
			PasskeyRPID:       cfg.PasskeyRPID,
			PasskeyOrigin:     cfg.PublicURL,
			PublicURL:         cfg.PublicURL,
			StaticDir:         cfg.StaticDir,
			BinariesDir:       cfg.BinariesDir,
			ThumbnailCacheDir: cfg.ThumbnailCacheDir,
		}), nil, nil
	}
	return buildDatabaseHandler(ctx, runCtx, cfg, clk, logger, cleanups, build)
}

func prepareThumbnailCacheDir(cfg config) error {
	if cfg.ThumbnailCacheDir == "" {
		return nil
	}
	if err := os.MkdirAll(cfg.ThumbnailCacheDir, 0o700); err != nil {
		return fmt.Errorf("thumbnail cache dir %q: %w", cfg.ThumbnailCacheDir, err)
	}
	return nil
}

func connectDatabase(ctx context.Context, cfg config, logger *slog.Logger, cleanups *cleanupStack) (*pgxpool.Pool, error) {
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	cleanups.add(pool.Close)

	if cfg.AutoMigrate {
		if err := postgres.Migrate(ctx, pool); err != nil {
			return nil, fmt.Errorf("auto-migrate database: %w", err)
		}
		logger.Info("database migrations verified")
	}
	return pool, nil
}

// The server starts anyway: refusing would block the way back from a newer version.
func warnNewerDatabase(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) []string {
	unknown, err := postgres.UnknownMigrations(ctx, pool)
	if err != nil {
		logger.Warn("database migrations not compared", slog.String("error", err.Error()))
		return nil
	}
	if len(unknown) > 0 {
		logger.Warn("database is newer than this server", slog.Any("unknown_migrations", unknown))
	}
	return unknown
}

func openEventBackends(ctx context.Context, cfg config, pool *pgxpool.Pool, clk ports.Clock, cleanups *cleanupStack) (ports.EventBus, ephemeralStore, error) {
	switch cfg.Profile {
	case profileCluster:
		if cfg.ValkeyAddr == "" {
			return nil, nil, fmt.Errorf("cluster profile requires ODEA_VALKEY_ADDR")
		}
		vkClient, err := valkey.NewClient(ctx, valkey.Config{
			Addresses: strings.Split(cfg.ValkeyAddr, ","),
		})
		if err != nil {
			return nil, nil, fmt.Errorf("connect valkey: %w", err)
		}
		cleanups.add(vkClient.Close)
		return valkey.NewEventBus(vkClient), valkey.NewEphemeralStore(vkClient), nil
	default:
		pgBus := postgres.NewEventBus(pool)
		cleanups.add(func() { _ = pgBus.Close() })
		return pgBus, postgres.NewEphemeralStore(pool, clk), nil
	}
}

func openObjectStore(ctx context.Context, cfg config, logger *slog.Logger, cleanups *cleanupStack) (ports.ObjectStore, error) {
	if cfg.S3Endpoint == "" {
		logger.Warn("ODEA_S3_ENDPOINT not set; using in-memory attachment store")
		return s3.NewMemoryObjectStore(), nil
	}
	s3Store, err := s3.NewObjectStore(s3.Config{
		Endpoint:  cfg.S3Endpoint,
		AccessKey: cfg.S3AccessKey,
		SecretKey: cfg.S3SecretKey,
		Bucket:    cfg.S3Bucket,
		Region:    cfg.S3Region,
		UseSSL:    cfg.S3UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("init s3 object store: %w", err)
	}
	if err := s3Store.EnsureBucket(ctx); err != nil {
		return nil, fmt.Errorf("ensure s3 bucket: %w", err)
	}
	cleanups.add(s3Store.CloseIdleConnections)
	return s3Store, nil
}

func loadSecretKeys(cfg config, logger *slog.Logger) (domain.SecretKeyRing, error) {
	ring, err := loadActiveSecretKey(cfg, logger)
	if err != nil {
		return domain.SecretKeyRing{}, err
	}
	if err := ring.AddFormerKeys(cfg.SecretFormerKeys); err != nil {
		return domain.SecretKeyRing{}, fmt.Errorf("parse ODEA_SECRET_FORMER_KEYS: %w", err)
	}
	return ring, nil
}

func loadActiveSecretKey(cfg config, logger *slog.Logger) (domain.SecretKeyRing, error) {
	state := domain.ContentKeyStateOf(cfg.SecretKeyHex)
	if err := domain.ValidateContentEncryption(cfg.ContentEncryption, state); err != nil {
		return domain.SecretKeyRing{}, err
	}
	if state == domain.ContentKeyLasting {
		ring, err := domain.NewSecretKeyRingFromHex(cfg.SecretKeyID, cfg.SecretKeyHex)
		if err != nil {
			return domain.SecretKeyRing{}, fmt.Errorf("parse ODEA_SECRET_KEY: %w", err)
		}
		return ring, nil
	}
	logger.Warn("ODEA_SECRET_KEY not set; this key is lost at restart, with pending one-time secrets, issued attachment download links and the display of pending gateway codes",
		slog.String("content_key", string(state)))
	ring, err := domain.NewEphemeralSecretKeyRing(cfg.SecretKeyID)
	if err != nil {
		return domain.SecretKeyRing{}, fmt.Errorf("generate ephemeral secret key: %w", err)
	}
	return ring, nil
}

type repositories struct {
	txMgr          *postgres.TxManager
	auth           *postgres.AuthRepo
	machine        *postgres.MachineRepo
	session        *postgres.SessionRepo
	sessionSecrets *postgres.SessionSecretRepo
	gateway        *postgres.GatewayRepo
	messaging      *postgres.MessagingRepo
	memoryRecall   *postgres.MemoryRecallRepo
	content        *postgres.ContentRepo
	orchestration  *postgres.OrchestrationRepo
	projects       *postgres.ProjectsRepo
	ui             *postgres.UIRepo
	worker         *postgres.WorkerRepo
	incident       *postgres.IncidentRepo
	conduct        *postgres.ConductRepo
	decisions      *postgres.MemoryDecisionsRepo
	memorySearch   *postgres.MemorySearchRepo
	structures     *postgres.StructureRepo
	crews          *postgres.CrewRepo
	observations   *postgres.StructureObservationRepo
	keyCredit      *appshared.KeyCredit
}

func newRepositories(pool *pgxpool.Pool, contentEncryption domain.ContentEncryptionMode, secretKeys domain.SecretKeyRing) repositories {
	return repositories{
		txMgr:          postgres.NewTxManager(pool),
		auth:           postgres.NewAuthRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		machine:        postgres.NewMachineRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		session:        postgres.NewSessionRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		sessionSecrets: postgres.NewSessionSecretRepo(pool),
		gateway:        postgres.NewGatewayRepo(pool),
		messaging:      postgres.NewMessagingRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		memoryRecall:   postgres.NewMemoryRecallRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		content:        postgres.NewContentRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		orchestration:  postgres.NewOrchestrationRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		projects:       postgres.NewProjectsRepo(pool),
		ui:             postgres.NewUIRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		worker:         postgres.NewWorkerRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		incident:       postgres.NewIncidentRepo(pool),
		conduct:        postgres.NewConductRepo(pool),
		decisions:      postgres.NewMemoryDecisionsRepo(pool, secretKeys),
		memorySearch:   postgres.NewMemorySearchRepo(pool, secretKeys),
		structures:     postgres.NewStructureRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		crews:          postgres.NewCrewRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
		observations:   postgres.NewStructureObservationRepo(pool).WithContentEncryption(contentEncryption, secretKeys),
	}
}

type services struct {
	auth         *authapp.Service
	enrollment   *machinesapp.EnrollmentService
	machines     *machinesapp.Service
	sessions     *sessionapp.Service
	messaging    *messagingapp.Service
	content      *contentapp.Service
	launches     *launchapp.Service
	toolAccounts *toolaccountsapp.Service
	handoffs     *handoffapp.Service
	runtime      *runtimeapp.Service
	projects     *projectsapp.Service
	ui           *uiapp.Service
	agreements   *structuresapp.AgreementDesk
	gestures     appshared.GestureRule
}

type ephemeralStore interface {
	httpapi.EphemeralStore
	ports.ExpiryPurger
}

type stores struct {
	eventBus          ports.EventBus
	ephemeral         ephemeralStore
	objStore          ports.ObjectStore
	secretKeys        domain.SecretKeyRing
	contentEncryption domain.ContentEncryptionMode
}

func newServices(cfg config, logger *slog.Logger, clk ports.Clock, repos repositories, st stores) services {
	authSvc := newAuthService(clk, repos.txMgr, repos.auth, repos.machine, repos.session, repos.gateway)
	keyState := domain.ContentKeyStateOf(cfg.SecretKeyHex)
	authSvc.SetContentEncryptionConfig(
		st.contentEncryption,
		domain.ResolveContentReencryptTarget(st.contentEncryption, cfg.ContentEncryptionExplicit),
		keyState,
		st.secretKeys.ActiveKeyID,
		st.secretKeys.FormerKeyIDs(),
	)
	enrollSvc := newEnrollmentService(clk, repos.txMgr, repos.auth, repos.machine)
	machineSvc := newMachinesService(logger, repos.txMgr, repos.machine)
	sessionSvc := newSessionService(clk, repos.txMgr, repos.session, repos.sessionSecrets, repos.orchestration, repos.observations, st.ephemeral)
	messagingSvc := newMessagingService(cfg, logger, clk, repos, st)
	sessionSvc.SetLocation(cfg.Location)
	contentSvc := newContentService(clk, repos, st)
	messagingSvc.SetContentService(contentSvc)
	contentSvc.SetThreadReadChecker(messagingSvc.CanReadThread)
	toolAccountsSvc := newToolAccountsService(logger, clk, repos, st)
	machineSvc.SetLaunchRules(toolAccountsSvc.LaunchRulesByOwner)
	launchSvc := newLaunchService(logger, clk, repos, st, messagingSvc, contentSvc, toolAccountsSvc)
	handoffSvc := newHandoffService(logger, clk, repos, st, messagingSvc, launchSvc)
	runtimeSvc := newRuntimeService(logger, clk, repos, st, messagingSvc, launchSvc, handoffSvc)
	if repos.orchestration != nil {
		repos.orchestration.WithContentEncryption(st.contentEncryption, st.secretKeys)
	}
	uiSvc := newUIService(clk, repos)
	uiSvc.SetSecretKeys(st.secretKeys)
	toolAccountsSvc.SetSubscriptionSettings(uiSvc)
	uiSvc.SetContentKeyState(keyState)
	toolAccountsSvc.SetContentKeyState(keyState)
	wireEphemeralStores(st.ephemeral, authSvc, messagingSvc, launchSvc, toolAccountsSvc, handoffSvc, runtimeSvc, uiSvc)
	sessionSvc.SetSpawnAttacher(launchSvc)
	sessionSvc.SetLaunchOrigins(repos.crews)
	gestures := appshared.NewGestureObserver(repos.txMgr, repos.observations, clk, logger)
	gestures.SetCrewThreads(repos.crews)
	agreements := structuresapp.NewAgreementDesk(repos.txMgr, structuresapp.AgreementStores{
		Agreements: repos.crews, Waits: repos.crews, Relays: repos.crews, Works: repos.observations, Crews: repos.crews, Locks: repos.crews, Seats: repos.crews, Callers: repos.crews,
		Names: repos.messaging,
	}, clk, logger)
	agreements.SetGestures(messagingSvc, launchSvc, messagingSvc)
	gestures.SetAgreementDesk(agreements)
	observeGestures(gestures, messagingSvc, contentSvc, launchSvc, handoffSvc, sessionSvc)
	return services{
		auth:         authSvc,
		enrollment:   enrollSvc,
		machines:     machineSvc,
		sessions:     sessionSvc,
		messaging:    messagingSvc,
		content:      contentSvc,
		launches:     launchSvc,
		toolAccounts: toolAccountsSvc,
		handoffs:     handoffSvc,
		runtime:      runtimeSvc,
		projects:     newProjectsService(repos.txMgr, repos.projects, repos.observations, clk),
		ui:           uiSvc,
		agreements:   agreements,
		gestures:     gestures,
	}
}

func newWorkerConfig(cfg config) workerapp.Config {
	workerCfg := workerapp.DefaultConfig()
	workerCfg.Location = cfg.Location
	if cfg.WorkerFastInterval > 0 {
		workerCfg.FastInterval = cfg.WorkerFastInterval
		if cfg.WorkerFastInterval < 10*time.Second {
			workerCfg.StaggerLoops = false
		}
	}
	if cfg.SessionExpireAfter > 0 {
		workerCfg.SessionExpireAfter = cfg.SessionExpireAfter
	}
	if cfg.StuckSessionThreshold > 0 {
		workerCfg.StuckSessionThreshold = cfg.StuckSessionThreshold
	}
	return workerCfg
}

type workerParts struct {
	svc       *workerapp.Service
	metrics   *httpx.Metrics
	incidents *incidentsapp.Service
	updates   *workerapp.UpdateChecker
}

func newWorker(cfg config, clk ports.Clock, logger *slog.Logger, pool *pgxpool.Pool, repos repositories, svcs services, st stores) workerParts {
	workerCfg := newWorkerConfig(cfg)
	workerCfg.AutoAnswerNotBefore = clk.Now().UTC().Add(domain.AutoAnswerDelay)
	workerSvc := workerapp.NewService(repos.txMgr, workerapp.Stores{
		KeyCredit:          repos.keyCredit,
		Locks:              repos.worker,
		ThreadOutputs:      repos.worker,
		Wakeups:            repos.worker,
		Gateways:           repos.worker,
		Secrets:            repos.worker,
		SecretApprovals:    repos.worker,
		Actions:            repos.worker,
		CreditRead:         repos.worker,
		CreditOwnerConfig:  repos.worker,
		CreditArbitration:  repos.worker,
		CreditRescue:       repos.worker,
		CreditHandoffCtx:   repos.worker,
		ParentOutage:       repos.worker,
		ThreadlessSessions: repos.worker,
		SilentLaunches:     repos.worker,
		DeckFilings:        repos.worker,
		WarmHibernate:      repos.worker,
		ThreadFreshness:    repos.worker,
		AgentlessThreads:   repos.worker,
		ThreadEndings:      repos.worker,
		SessionExpiry:      repos.worker,
		HandoffSweep:       repos.worker,
		HandoffActionSweep: repos.worker,
		Cleanup:            repos.worker,
		AccessExpiry:       repos.worker,
		StuckSessions:      repos.worker,
		ProjectMarks:       repos.worker,
		ThreadZDR:          repos.worker,
		AutoAnswers:        repos.worker,
		RequestFollowups:   repos.worker,
		QuestionExpiries:   repos.worker,
	}, st.eventBus, st.ephemeral, clk, logger, workerCfg)
	workerSvc.SetGestureObserver(svcs.gestures)
	workerSvc.SetWarmHibernateOrchestrator(svcs.handoffs, svcs.launches, svcs.toolAccounts)
	workerSvc.SetExpiredHandoffRescuer(svcs.handoffs)
	workerSvc.SetHandoffLaunchRetrier(svcs.handoffs)
	workerSvc.SetHandoffNoteReminderSweeper(svcs.handoffs)
	workerSvc.SetAutoHandoffQueueDrainer(svcs.handoffs)
	workerSvc.SetSubscriptionRequestExpirer(svcs.toolAccounts)
	keyState := domain.ContentKeyStateOf(cfg.SecretKeyHex)
	target := domain.ResolveContentReencryptTarget(st.contentEncryption, cfg.ContentEncryptionExplicit)
	if target != domain.ContentReencryptTargetSecrets || (keyState == domain.ContentKeyLasting && len(st.secretKeys.Keys) > 1) {
		workerSvc.SetContentEncryptionRunner(
			contentapp.NewReencryptor(repos.txMgr, repos.content, st.secretKeys).
				WithCredentialStore(repos.content).
				WithContentStore(repos.content).
				WithObjectStore(st.objStore).
				WithTarget(target).
				WithKeyState(keyState),
		)
	}

	metrics := httpx.NewMetrics(func() httpx.DBPoolStats {
		if pool == nil {
			return httpx.DBPoolStats{}
		}
		ps := pool.Stat()
		return httpx.DBPoolStats{
			AcquiredConns: ps.AcquiredConns(),
			IdleConns:     ps.IdleConns(),
			TotalConns:    ps.TotalConns(),
		}
	})

	workerSvc.SetTickMetrics(metrics)
	incidentSvc := incidentsapp.NewService(repos.incident, clk, logger, metrics)
	svcs.launches.SetIncidentService(incidentSvc)
	stuckDetector := workerapp.NewStuckSessionDetector(
		repos.worker,
		repos.incident,
		st.ephemeral,
		clk,
		logger,
		metrics,
		workerapp.StuckSessionConfig{
			Threshold: workerCfg.StuckSessionThreshold,
		},
	)
	workerSvc.SetStuckDetector(stuckDetector)
	updates := wireUpdateCheck(workerSvc, cfg.UpdateCheck, &http.Client{}, st.ephemeral, clk, resolveBuildVersion(ServerVersion))
	return workerParts{svc: workerSvc, metrics: metrics, incidents: incidentSvc, updates: updates}
}

func buildDatabaseHandler(ctx, runCtx context.Context, cfg config, clk ports.Clock, logger *slog.Logger, cleanups *cleanupStack, build buildInfo) (http.Handler, *workerapp.Service, error) {
	pool, err := connectDatabase(ctx, cfg, logger, cleanups)
	if err != nil {
		return nil, nil, err
	}
	build.unknownMigrations = warnNewerDatabase(ctx, pool, logger)
	effectiveEncryption, err := postgres.ResolveContentEncryptionInstallSetting(
		ctx, pool, cfg.ContentEncryptionExplicit, cfg.ContentEncryption, domain.ContentKeyStateOf(cfg.SecretKeyHex),
	)
	if err != nil {
		return nil, nil, err
	}
	cfg.ContentEncryption = effectiveEncryption
	eventBus, ephemeral, err := openEventBackends(ctx, cfg, pool, clk, cleanups)
	if err != nil {
		return nil, nil, err
	}
	secretKeys, err := loadSecretKeys(cfg, logger)
	if err != nil {
		return nil, nil, err
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(
		ctx, pool, domain.ContentKeyStateOf(cfg.SecretKeyHex), secretKeys, logger,
	); err != nil {
		return nil, nil, err
	}
	repos := newRepositories(pool, cfg.ContentEncryption, secretKeys)
	repos.keyCredit = &appshared.KeyCredit{Usage: repos.session, Location: cfg.Location, Logger: logger}
	objStore, err := openObjectStore(ctx, cfg, logger, cleanups)
	if err != nil {
		return nil, nil, err
	}

	st := stores{eventBus: eventBus, ephemeral: ephemeral, objStore: objStore, secretKeys: secretKeys, contentEncryption: cfg.ContentEncryption}
	svcs := newServices(cfg, logger, clk, repos, st)
	worker := newWorker(cfg, clk, logger, pool, repos, svcs, st)

	handler := httpapi.NewRouter(newHTTPDependencies(
		cfg, clk, logger, runCtx,
		func(checkCtx context.Context) error { return pool.Ping(checkCtx) },
		pool != nil,
		postgres.NewCommandUsageRepo(pool),
		postgres.NewMachineLoadRepo(pool),
		repos, svcs, worker, st, build,
	))
	return handler, worker.svc, nil
}

func newHTTPDependencies(
	cfg config,
	clk ports.Clock,
	logger *slog.Logger,
	runCtx context.Context,
	readyCheck func(context.Context) error,
	dbReady bool,
	cmdUsage ports.CommandUsageRepository,
	machineLoad machinesports.MachineLoadRepository,
	repos repositories,
	svcs services,
	worker workerParts,
	st stores,
	build buildInfo,
) httpapi.Dependencies {
	var autoAnswerNotBefore time.Time
	structures := newStructuresService(clk, repos, svcs.messaging, st.eventBus)
	structures.SetLocation(cfg.Location)
	structures.SetSessionStopper(svcs.launches)
	structures.SetCrewPauses(repos.crews, cfg.Location)
	structures.SetCrewFiller(repos.crews, svcs.launches)
	worker.svc.SetCrewChangeRunner(structures)
	follower := structuresapp.NewSeatFollower(repos.crews, repos.observations, svcs.agreements, st.eventBus, clk)
	follower.SetSleeperWaker(repos.crews, svcs.handoffs)
	follower.SetReinforcer(repos.crews, repos.crews, repos.crews, svcs.launches, svcs.launches)
	follower.SetCrewPause(repos.txMgr, repos.crews, svcs.toolAccounts, cfg.Location)
	worker.svc.SetSeatWaitFollower(follower)
	if worker.svc != nil {
		autoAnswerNotBefore = worker.svc.AutoAnswerNotBefore()
	}
	memory := memoryapp.NewService(svcs.messaging, memoryapp.NewDecisions(svcs.messaging, repos.decisions)).WithRecall(svcs.messaging, repos.memoryRecall)
	return httpapi.Dependencies{
		Version:           build.version,
		Commit:            build.commit,
		UnknownMigrations: build.unknownMigrations,
		Clock:             clk,
		Location:          cfg.Location,
		Logger:            logger,
		Metrics:           worker.metrics,
		ShutdownCtx:       runCtx,
		ReadyCheck:        readyCheck,
		DBReady:           dbReady,
		Auth:              svcs.auth,
		Enrollment:        svcs.enrollment,
		Machines:          svcs.machines,
		Sessions:          svcs.sessions,
		Messaging:         svcs.messaging,
		Content:           svcs.content,
		Launches:          svcs.launches,
		Handoffs:          svcs.handoffs,
		Runtime:           svcs.runtime,
		Projects:          svcs.projects,
		UI:                svcs.ui,
		Incidents:         worker.incidents,
		Memory:            memory,
		MemorySearch:      memoryapp.NewSearch(memory, svcs.messaging, repos.memorySearch),
		Structures:        structures,
		Agreements:        svcs.agreements,
		Conduct:           repos.conduct,
		CommandUsage:      cmdUsage,
		UpdateStatus:      worker.updates.Status,
		MachineLoad:       machineLoad,
		PublicAgentNames:  repos.messaging,
		TeamContexts:      repos.ui,
		EventBus:          st.eventBus,
		Ephemeral:         st.ephemeral,
		PasskeyRPID:       cfg.PasskeyRPID,
		PasskeyOrigin:     cfg.PublicURL,
		PublicURL:         cfg.PublicURL,
		SecretKeyState:    domain.ContentKeyStateOf(cfg.SecretKeyHex),
		TimezoneExplicit:  cfg.TimezoneExplicit,
		StaticDir:         cfg.StaticDir,
		BinariesDir:       cfg.BinariesDir,
		ThumbnailCacheDir: cfg.ThumbnailCacheDir,

		AutoAnswerNotBefore: autoAnswerNotBefore,
	}
}

func newStructuresService(clk ports.Clock, repos repositories, threads *messagingapp.Service, bus ports.EventBus) *structuresapp.Service {
	return structuresapp.NewService(repos.txMgr, structuresapp.Stores{
		Structures: repos.structures, Versions: repos.structures, Documents: repos.structures, ThreadAccess: threads,
		Crews: repos.crews, Locks: repos.crews, Seats: repos.crews, Loads: repos.crews, Changes: repos.crews, Callers: repos.crews,
		Owners: repos.session, Threads: repos.crews, ThreadEntries: repos.crews, ThreadLinks: repos.crews, CrewDocuments: repos.crews,
		PlanWakeups: repos.crews,
		Agreements:  repos.crews, Relays: repos.crews, Attention: repos.crews, Works: repos.observations, Readable: threads,
		Waiting: repos.crews, ReadyWaits: repos.crews, Places: repos.crews, Work: repos.crews, ThreadChanges: repos.crews, Occupants: repos.crews, Releases: repos.crews,
		Figures: repos.crews, RemovalPreview: repos.crews,
	}, bus, clk)
}
