package main

import "odea/server/internal/adapters/httpapi/httpx"

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/adapters/s3"
	"odea/server/internal/adapters/valkey"
	authapp "odea/server/internal/app/auth"
	contentapp "odea/server/internal/app/content"
	incidentsapp "odea/server/internal/app/incidents"
	machinesapp "odea/server/internal/app/machines"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	projectsapp "odea/server/internal/app/projects"
	sessionapp "odea/server/internal/app/session"
	uiapp "odea/server/internal/app/ui"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// buildInfo is the version and commit the server reports.
type buildInfo struct {
	version string
	commit  string
}

// buildHandler wires the HTTP handler and, when a database is configured,
// the worker service. Without a database it only serves the health routes.
func buildHandler(ctx, runCtx context.Context, cfg config, clk ports.Clock, logger *slog.Logger, cleanups *cleanupStack, build buildInfo) (http.Handler, *workerapp.Service, error) {
	if cfg.DatabaseURL == "" {
		return httpapi.NewRouter(httpapi.Dependencies{
			Version:       build.version,
			Commit:        build.commit,
			Clock:         clk,
			Logger:        logger,
			ShutdownCtx:   runCtx,
			PasskeyRPID:   cfg.PasskeyRPID,
			PasskeyOrigin: cfg.PublicURL,
			PublicURL:     cfg.PublicURL,
			StaticDir:     cfg.StaticDir,
			BinariesDir:   cfg.BinariesDir,
		}), nil, nil
	}
	return buildDatabaseHandler(ctx, runCtx, cfg, clk, logger, cleanups, build)
}

// connectDatabase opens the PostgreSQL pool and applies the migrations when
// requested.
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

// openEventBackends builds the event bus and the ephemeral store of the
// deployment profile: Valkey for the cluster profile, PostgreSQL otherwise.
func openEventBackends(ctx context.Context, cfg config, pool *pgxpool.Pool, clk ports.Clock, cleanups *cleanupStack) (ports.EventBus, ports.EphemeralStore, error) {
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

// openObjectStore builds the attachment store: S3 when an endpoint is set,
// in memory otherwise.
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

// loadSecretKeys parses the configured secret key, or generates an ephemeral
// one when none is set.
func loadSecretKeys(cfg config, logger *slog.Logger) (domain.SecretKeyRing, error) {
	if cfg.SecretKeyHex != "" {
		secretKeys, err := domain.NewSecretKeyRingFromHex(cfg.SecretKeyID, cfg.SecretKeyHex)
		if err != nil {
			return domain.SecretKeyRing{}, fmt.Errorf("parse ODEA_SECRET_KEY: %w", err)
		}
		return secretKeys, nil
	}
	logger.Warn("ODEA_SECRET_KEY not set; using ephemeral in-memory AEAD key")
	secretKeys, err := domain.NewEphemeralSecretKeyRing(cfg.SecretKeyID)
	if err != nil {
		return domain.SecretKeyRing{}, fmt.Errorf("generate ephemeral secret key: %w", err)
	}
	return secretKeys, nil
}

// repositories groups the PostgreSQL repositories the services share.
type repositories struct {
	txMgr         *postgres.TxManager
	auth          *postgres.AuthRepo
	machine       *postgres.MachineRepo
	session       *postgres.SessionRepo
	gateway       *postgres.GatewayRepo
	messaging     *postgres.MessagingRepo
	content       *postgres.ContentRepo
	orchestration *postgres.OrchestrationRepo
	projects      *postgres.ProjectsRepo
	ui            *postgres.UIRepo
	worker        *postgres.WorkerRepo
	incident      *postgres.IncidentRepo
	conduct       *postgres.ConductRepo
}

func newRepositories(pool *pgxpool.Pool) repositories {
	return repositories{
		txMgr:         postgres.NewTxManager(pool),
		auth:          postgres.NewAuthRepo(pool),
		machine:       postgres.NewMachineRepo(pool),
		session:       postgres.NewSessionRepo(pool),
		gateway:       postgres.NewGatewayRepo(pool),
		messaging:     postgres.NewMessagingRepo(pool),
		content:       postgres.NewContentRepo(pool),
		orchestration: postgres.NewOrchestrationRepo(pool),
		projects:      postgres.NewProjectsRepo(pool),
		ui:            postgres.NewUIRepo(pool),
		worker:        postgres.NewWorkerRepo(pool),
		incident:      postgres.NewIncidentRepo(pool),
		conduct:       postgres.NewConductRepo(pool),
	}
}

// services groups the application services the HTTP layer and the worker use.
type services struct {
	auth          *authapp.Service
	enrollment    *machinesapp.EnrollmentService
	machines      *machinesapp.Service
	sessions      *sessionapp.Service
	messaging     *messagingapp.Service
	content       *contentapp.Service
	orchestration *orchestrationapp.Service
	projects      *projectsapp.Service
	ui            *uiapp.Service
}

// stores groups the infrastructure the services are built on.
type stores struct {
	eventBus   ports.EventBus
	ephemeral  ports.EphemeralStore
	objStore   ports.ObjectStore
	secretKeys domain.SecretKeyRing
}

// newMessagingService wires the messaging use cases onto the messaging repository.
func newMessagingService(cfg config, logger *slog.Logger, clk ports.Clock, repos repositories, st stores) *messagingapp.Service {
	messagingSvc := messagingapp.NewService(repos.txMgr, messagingapp.Stores{
		TeamScope:          repos.messaging,
		Availability:       repos.messaging,
		Agents:             repos.messaging,
		Invitations:        repos.messaging,
		Threads:            repos.messaging,
		Participants:       repos.messaging,
		Messages:           repos.messaging,
		Requests:           repos.messaging,
		Announcements:      repos.messaging,
		Reactions:          repos.messaging,
		Wakeups:            repos.messaging,
		Receipts:           repos.messaging,
		Conduct:            repos.messaging,
		Decisions:          repos.messaging,
		RequestDetail:      repos.messaging,
		ThreadDecisions:    repos.messaging,
		ThreadActions:      repos.messaging,
		ThreadActivity:     repos.messaging,
		ThreadDetailList:   repos.messaging,
		ThreadEntryMandate: repos.messaging,
		ThreadIdentities:   repos.messaging,
		ThreadInvites:      repos.messaging,
		ThreadMessages:     repos.messaging,
		ThreadRead:         repos.messaging,
		ThreadView:         repos.messaging,
		UIMessagePost:      repos.messaging,
		PublicAgentNames:   repos.messaging,
		ThreadZDR:          repos.messaging,
	}, repos.auth, st.eventBus, clk)
	messagingSvc.SetConductRepository(repos.conduct)
	messagingSvc.SetLogger(logger)
	messagingSvc.SetLocation(cfg.Location)
	return messagingSvc
}

func newOrchestrationService(
	logger *slog.Logger,
	clk ports.Clock,
	repos repositories,
	st stores,
	messagingSvc *messagingapp.Service,
	contentSvc *contentapp.Service,
) *orchestrationapp.Service {
	orchestrationSvc := orchestrationapp.NewService(repos.txMgr, orchestrationapp.Stores{
		ToolAccounts:        repos.orchestration,
		Installations:       repos.orchestration,
		InstallAccounts:     repos.orchestration,
		Launches:            repos.orchestration,
		LaunchApprovals:     repos.orchestration,
		Actions:             repos.orchestration,
		Handoffs:            repos.orchestration,
		HandoffCore:         repos.orchestration,
		HandoffContext:      repos.orchestration,
		HandoffReminders:    repos.orchestration,
		WarmHibernate:       repos.orchestration,
		ConnectorConfig:     repos.orchestration,
		ConnectorBatch:      repos.orchestration,
		Permissions:         repos.orchestration,
		PermissionWaits:     repos.orchestration,
		PermissionLifecycle: repos.orchestration,
		Reconnect:           repos.orchestration,
		MachineTokens:       repos.orchestration,
		Delivery:            repos.orchestration,
		DeliveryParity:      repos.orchestration,
		Secrets:             repos.orchestration,
		Compactions:         repos.orchestration,
		Levels:              repos.orchestration,
		LevelsPanel:         repos.orchestration,
		Authz:               repos.orchestration,
		Routing:             repos.orchestration,
		AccountMerge:        repos.orchestration,
		ProjectMarks:        repos.orchestration,
		ThreadZDR:           repos.orchestration,
	}, repos.machine, repos.session, messagingSvc, st.eventBus, clk)
	messagingSvc.SetHibernatedHandoffWaker(orchestrationSvc)
	orchestrationSvc.SetContentService(contentSvc)
	orchestrationSvc.SetSecretKeys(st.secretKeys)
	orchestrationSvc.SetConductRepository(repos.conduct)
	orchestrationSvc.SetLogger(logger)
	return orchestrationSvc
}

func newUIService(clk ports.Clock, repos repositories) *uiapp.Service {
	return uiapp.NewService(uiapp.Stores{
		Views:               repos.ui,
		TeamContexts:        repos.ui,
		ToolAccountActions:  repos.ui,
		MachineActions:      repos.ui,
		Operations:          repos.ui,
		ThreadSettings:      repos.ui,
		Launch:              repos.ui,
		Erase:               repos.ui,
		Invitations:         repos.ui,
		OrgAdmin:            repos.ui,
		OrgMembers:          repos.ui,
		AvailabilitiesRead:  repos.ui,
		AvailabilitiesWrite: repos.ui,
		Questions:           repos.ui,
		QuestionReminders:   repos.ui,
		ThreadAdmin:         repos.ui,
		MessageThread:       repos.ui,
		ForgeAliases:        repos.ui,
		DataMarks:           repos.ui,
		Boot:                repos.ui,
		Actions:             repos.ui,
		Events:              repos.ui,
		Presets:             repos.ui,
		Account:             repos.ui,
		People:              repos.ui,
		Machines:            repos.ui,
		AutoHandoff:         repos.ui,
		Quotas:              repos.ui,
		Recent:              repos.ui,
		ForYouSections:      repos.ui,
		ForYouThreads:       repos.ui,
		OverviewSessions:    repos.ui,
		OverviewThreads:     repos.ui,
		OverviewSharing:     repos.ui,
		Browse:              repos.ui,
		Visibility:          repos.ui,
		ProjectIndex:        repos.ui,
		ThreadContext:       repos.ui,
	}, clk, ServerVersion)
}

func newServices(cfg config, logger *slog.Logger, clk ports.Clock, repos repositories, st stores) services {
	authSvc := authapp.NewService(repos.txMgr, authapp.Stores{
		Users:          repos.auth,
		Sessions:       repos.auth,
		EmailAuth:      repos.auth,
		Passkeys:       repos.auth,
		AdminTelemetry: repos.auth,
		AdminRefusals:  repos.auth,
		Machines:       repos.machine,
		SessionsLookup: repos.session,
		Gateways:       repos.gateway,
	}, clk)
	enrollSvc := machinesapp.NewEnrollmentService(repos.txMgr, repos.auth, machinesapp.EnrollmentStores{
		Machines:      repos.machine,
		Tokens:        repos.machine,
		Lifecycle:     repos.machine,
		Enrollments:   repos.machine,
		Installations: repos.machine,
	}, clk)
	machineSvc := machinesapp.NewService(machinesapp.Stores{
		Machines:      repos.machine,
		Overview:      repos.machine,
		RepoApprovals: repos.machine,
		AdminDetails:  repos.machine,
	})
	sessionSvc := sessionapp.NewService(repos.txMgr, sessionapp.Stores{
		Lifecycle:    repos.session,
		Queries:      repos.session,
		News:         repos.session,
		Welcome:      repos.session,
		Activity:     repos.session,
		Capabilities: repos.session,
		Pulse:        repos.session,
		Support:      repos.session,
		UIList:       repos.session,
		Usage:        repos.session,
		UsageBatch:   repos.session,
		AdminMeta:    repos.session,
		ThreadZDR:    repos.session,
	}, st.ephemeral, clk, ServerVersion)
	messagingSvc := newMessagingService(cfg, logger, clk, repos, st)
	sessionSvc.SetLocation(cfg.Location)
	contentSvc := contentapp.NewService(repos.txMgr, contentapp.Stores{
		Threads:           repos.content,
		Documents:         repos.content,
		Attachments:       repos.content,
		AttachmentArchive: repos.content,
		Decks:             repos.content,
		DeckReads:         repos.content,
		Blocks:            repos.content,
		BlockReads:        repos.content,
		BlockMoves:        repos.content,
		BlockPanels:       repos.content,
		BlockArchives:     repos.content,
		BlockCorrections:  repos.content,
		ProposalAccepts:   repos.content,
		BlockEdits:        repos.content,
		DeckFileMessages:  repos.content,
		DeckInserts:       repos.content,
		DeckReviews:       repos.content,
		DeckThreads:       repos.content,
		Breadcrumbs:       repos.content,
		Gateways:          repos.content,
		GatewayProposals:  repos.content,
		Proposals:         repos.content,
		Remarks:           repos.content,
		RemarkResolves:    repos.content,
		Secrets:           repos.content,
		Support:           repos.content,
		Warnings:          repos.content,
		UIDocActions:      repos.content,
		UIDocReads:        repos.content,
	}, st.objStore, clk, st.secretKeys)
	contentSvc.SetEventBus(st.eventBus)
	messagingSvc.SetContentService(contentSvc)
	contentSvc.SetThreadReadChecker(messagingSvc.CanReadThread)
	orchestrationSvc := newOrchestrationService(logger, clk, repos, st, messagingSvc, contentSvc)
	uiSvc := newUIService(clk, repos)
	wireEphemeralStores(st.ephemeral, authSvc, messagingSvc, orchestrationSvc, uiSvc)
	sessionSvc.SetSpawnAttacher(orchestrationSvc)
	return services{
		auth:          authSvc,
		enrollment:    enrollSvc,
		machines:      machineSvc,
		sessions:      sessionSvc,
		messaging:     messagingSvc,
		content:       contentSvc,
		orchestration: orchestrationSvc,
		projects: projectsapp.NewService(repos.txMgr, projectsapp.Stores{
			Projects:     repos.projects,
			Repositories: repos.projects,
			Sheets:       repos.projects,
			Presence:     repos.projects,
			Governance:   repos.projects,
			Services:     repos.projects,
			Spaces:       repos.projects,
			Views:        repos.projects,
		}, clk),
		ui: uiSvc,
	}
}

// newWorkerConfig applies the configured overrides to the default worker
// configuration.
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

// workerParts groups the worker service with what the router also needs.
type workerParts struct {
	svc       *workerapp.Service
	metrics   *httpx.Metrics
	incidents *incidentsapp.Service
}

func newWorker(cfg config, clk ports.Clock, logger *slog.Logger, pool *pgxpool.Pool, repos repositories, svcs services, st stores) workerParts {
	workerCfg := newWorkerConfig(cfg)
	workerSvc := workerapp.NewService(repos.txMgr, workerapp.Stores{
		Locks:              repos.worker,
		ThreadOutputs:      repos.worker,
		Wakeups:            repos.worker,
		Gateways:           repos.worker,
		Secrets:            repos.worker,
		Actions:            repos.worker,
		CreditRead:         repos.worker,
		CreditArbitration:  repos.worker,
		CreditRescue:       repos.worker,
		ThreadlessSessions: repos.worker,
		SilentLaunches:     repos.worker,
		DeckFilings:        repos.worker,
		WarmHibernate:      repos.worker,
		ThreadFreshness:    repos.worker,
		SessionExpiry:      repos.worker,
		HandoffSweep:       repos.worker,
		Cleanup:            repos.worker,
		StuckSessions:      repos.worker,
		ProjectMarks:       repos.worker,
		ThreadZDR:          repos.worker,
	}, st.eventBus, st.ephemeral, clk, logger, workerCfg)
	workerSvc.SetWarmHibernateOrchestrator(svcs.orchestration)
	workerSvc.SetExpiredHandoffRescuer(svcs.orchestration)
	workerSvc.SetHandoffNoteReminderSweeper(svcs.orchestration)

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

	incidentSvc := incidentsapp.NewService(repos.incident, clk, logger, metrics)
	svcs.orchestration.SetIncidentService(incidentSvc)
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
	return workerParts{svc: workerSvc, metrics: metrics, incidents: incidentSvc}
}

// buildDatabaseHandler wires every dependency on the configured database and
// returns the full API handler with the worker service.
func buildDatabaseHandler(ctx, runCtx context.Context, cfg config, clk ports.Clock, logger *slog.Logger, cleanups *cleanupStack, build buildInfo) (http.Handler, *workerapp.Service, error) {
	pool, err := connectDatabase(ctx, cfg, logger, cleanups)
	if err != nil {
		return nil, nil, err
	}
	eventBus, ephemeral, err := openEventBackends(ctx, cfg, pool, clk, cleanups)
	if err != nil {
		return nil, nil, err
	}
	repos := newRepositories(pool)
	objStore, err := openObjectStore(ctx, cfg, logger, cleanups)
	if err != nil {
		return nil, nil, err
	}
	secretKeys, err := loadSecretKeys(cfg, logger)
	if err != nil {
		return nil, nil, err
	}

	st := stores{eventBus: eventBus, ephemeral: ephemeral, objStore: objStore, secretKeys: secretKeys}
	svcs := newServices(cfg, logger, clk, repos, st)
	worker := newWorker(cfg, clk, logger, pool, repos, svcs, st)

	handler := httpapi.NewRouter(newHTTPDependencies(
		cfg, clk, logger, runCtx,
		func(checkCtx context.Context) error { return pool.Ping(checkCtx) },
		pool != nil,
		postgres.NewCommandUsageRepo(pool),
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
	repos repositories,
	svcs services,
	worker workerParts,
	st stores,
	build buildInfo,
) httpapi.Dependencies {
	return httpapi.Dependencies{
		Version:          build.version,
		Commit:           build.commit,
		Clock:            clk,
		Location:         cfg.Location,
		Logger:           logger,
		Metrics:          worker.metrics,
		ShutdownCtx:      runCtx,
		ReadyCheck:       readyCheck,
		DBReady:          dbReady,
		Auth:             svcs.auth,
		Enrollment:       svcs.enrollment,
		Machines:         svcs.machines,
		Sessions:         svcs.sessions,
		Messaging:        svcs.messaging,
		Content:          svcs.content,
		Orchestration:    svcs.orchestration,
		Projects:         svcs.projects,
		UI:               svcs.ui,
		Incidents:        worker.incidents,
		Conduct:          repos.conduct,
		CommandUsage:     cmdUsage,
		PublicAgentNames: repos.messaging,
		TeamContexts:     repos.ui,
		EventBus:         st.eventBus,
		Ephemeral:        st.ephemeral,
		PasskeyRPID:      cfg.PasskeyRPID,
		PasskeyOrigin:    cfg.PublicURL,
		PublicURL:        cfg.PublicURL,
		StaticDir:        cfg.StaticDir,
		BinariesDir:      cfg.BinariesDir,
	}
}
