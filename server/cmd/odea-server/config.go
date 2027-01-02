package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/domain"
)

type runMode string

const (
	modeAPI    runMode = "api"
	modeWorker runMode = "worker"
	modeAll    runMode = "all"
)

type deployProfile string

const (
	profileSolo    deployProfile = "solo"
	profileCluster deployProfile = "cluster"
)

type config struct {
	Mode                      runMode
	Profile                   deployProfile
	ListenAddr                string
	DatabaseURL               string
	ValkeyAddr                string
	S3Endpoint                string
	S3AccessKey               string
	S3SecretKey               string
	S3Bucket                  string
	S3Region                  string
	S3UseSSL                  bool
	AttachmentsDir            string
	SecretKeyHex              string
	SecretKeyID               string
	SecretFormerKeys          string
	ContentEncryption         domain.ContentEncryptionMode
	ContentEncryptionExplicit bool
	PasskeyRPID               string
	PublicURL                 string
	StaticDir                 string
	BinariesDir               string
	ModelsDir                 string
	ThumbnailCacheDir         string
	AutoMigrate               bool
	UpdateCheck               bool
	ShutdownTimeout           time.Duration
	WorkerFastInterval        time.Duration
	SessionExpireAfter        time.Duration
	StuckSessionThreshold     time.Duration
	GoalReviewRefuseAt        int
	Location                  *time.Location
	TimezoneExplicit          bool
}

func envDuration(getenv func(string) string, key string, def time.Duration) (time.Duration, error) {
	raw := getenv(key)
	if raw == "" {
		return def, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

type durationDefaults struct {
	shutdown, workerFast, sessionExpiry, stuckThreshold time.Duration
}

func readDurationDefaults(getenv func(string) string) (durationDefaults, error) {
	var defaults durationDefaults
	var errs [4]error
	defaults.shutdown, errs[0] = envDuration(getenv, "ODEA_SHUTDOWN_TIMEOUT", 10*time.Second)
	defaults.workerFast, errs[1] = envDuration(getenv, "ODEA_WORKER_FAST_INTERVAL", 0)
	defaults.sessionExpiry, errs[2] = envDuration(getenv, "ODEA_SESSION_EXPIRY", 0)
	defaults.stuckThreshold, errs[3] = envDuration(getenv, "ODEA_STUCK_SESSION_THRESHOLD", 0)
	return defaults, errors.Join(errs[:]...)
}

func envCount(getenv func(string) string, key string, def int) (int, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

func validateServerOptions(modeRaw, profileRaw string, shutdown, workerFast, sessionExpiry, stuckThreshold time.Duration) (runMode, deployProfile, error) {
	mode := runMode(modeRaw)
	switch mode {
	case modeAPI, modeWorker, modeAll:
	default:
		return "", "", fmt.Errorf("unsupported mode %q: expected api, worker, or all", modeRaw)
	}

	profile := deployProfile(profileRaw)
	switch profile {
	case profileSolo, profileCluster:
	default:
		return "", "", fmt.Errorf("unsupported profile %q: expected solo or cluster", profileRaw)
	}

	if shutdown <= 0 {
		return "", "", fmt.Errorf("shutdown-timeout must be positive, got %s", shutdown)
	}
	if workerFast < 0 {
		return "", "", fmt.Errorf("worker-fast-interval must not be negative, got %s", workerFast)
	}
	if sessionExpiry < 0 {
		return "", "", fmt.Errorf("session-expiry must not be negative, got %s", sessionExpiry)
	}
	if stuckThreshold < 0 {
		return "", "", fmt.Errorf("stuck-session-threshold must not be negative, got %s", stuckThreshold)
	}
	return mode, profile, nil
}

func parseConfig(args []string, getenv func(string) string) (config, error) {
	defaultMode := getenv("ODEA_MODE")
	if defaultMode == "" {
		defaultMode = string(modeAll)
	}
	defaultProfile := getenv("ODEA_PROFILE")
	if defaultProfile == "" {
		defaultProfile = string(profileSolo)
	}
	defaultListen := getenv("ODEA_LISTEN_ADDR")
	if defaultListen == "" {
		defaultListen = getenv("ODEA_LISTEN")
	}
	if defaultListen == "" {
		defaultListen = "127.0.0.1:8080"
	}
	defaultDB := getenv("ODEA_DATABASE_URL")
	defaultValkey := getenv("ODEA_VALKEY_ADDR")
	s3Settings := readS3Settings(getenv)
	secretKeys, err := readSecretKeySettings(getenv)
	if err != nil {
		return config{}, err
	}
	defaultPasskeyRPID := getenv("ODEA_PASSKEY_RP_ID")
	defaultPublicURL := getenv("ODEA_PUBLIC_URL")
	dirDefaults := readDirSettings(getenv)
	defaultMigrate := parseBoolEnv(getenv("ODEA_AUTO_MIGRATE"))

	durations, err := readDurationDefaults(getenv)
	if err != nil {
		return config{}, err
	}
	defaultGoalReviewRefuseAt, err := envCount(getenv, "ODEA_GOAL_REVIEW_REFUSE_AT", domain.DefaultGoalReviewRefuseAt)
	if err != nil {
		return config{}, err
	}

	defaultTimezone := getenv("ODEA_TIMEZONE")

	fs := flag.NewFlagSet("odea-server", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	modeFlag := fs.String("mode", defaultMode, "server execution mode: api, worker, or all")
	profileFlag := fs.String("profile", defaultProfile, "deployment profile: solo or cluster")
	listenFlag := fs.String("listen", defaultListen, "HTTP listen address")
	dbFlag := fs.String("database-url", defaultDB, "PostgreSQL connection URL")
	valkeyFlag := fs.String("valkey-addr", defaultValkey, "Valkey address (cluster profile)")
	passkeyRPIDFlag := fs.String("passkey-rp-id", defaultPasskeyRPID, "optional WebAuthn passkey relying party ID")
	publicURLFlag := fs.String("public-url", defaultPublicURL, "optional public base URL (guest entry links and WebAuthn passkey origin)")
	staticDirFlag := fs.String("static-dir", dirDefaults.staticDir, "optional directory of web UI static files")
	binariesDirFlag := fs.String("binaries-dir", dirDefaults.binariesDir, "optional directory of published connector binaries and manifests")
	modelsDirFlag := fs.String("models-dir", dirDefaults.modelsDir, "optional directory of the instance's own model files (docs/reference/models.md)")
	thumbnailCacheDirFlag := fs.String("thumbnail-cache-dir", dirDefaults.thumbnailCacheDir, "optional directory for persisted attachment thumbnails")
	attachmentsDirFlag := fs.String("attachments-dir", dirDefaults.attachmentsDir, "optional directory for persistent local attachment storage")
	migrateFlag := fs.Bool("auto-migrate", defaultMigrate, "apply SQL migrations on startup")
	shutdownFlag := fs.Duration("shutdown-timeout", durations.shutdown, "graceful shutdown timeout")
	workerFastFlag := fs.Duration("worker-fast-interval", durations.workerFast, "optional fast worker loop interval override")
	sessionExpiryFlag := fs.Duration("session-expiry", durations.sessionExpiry, "optional idle session expiry duration override (default 720h)")
	stuckThresholdFlag := fs.Duration("stuck-session-threshold", durations.stuckThreshold, "optional stuck-session detection threshold override (default 30m)")

	goalReviewRefuseAtFlag := fs.Int("goal-review-refuse-at", defaultGoalReviewRefuseAt, "ignored stale goal reminders after which the pilot's messages are refused; 0 turns the refusal off")
	timezoneFlag := fs.String("timezone", defaultTimezone, "IANA time zone of the instance, such as America/Montreal (default UTC)")

	if err := fs.Parse(args); err != nil {
		return config{}, err
	}

	mode, profile, err := validateServerOptions(*modeFlag, *profileFlag, *shutdownFlag, *workerFastFlag, *sessionExpiryFlag, *stuckThresholdFlag)
	if err != nil {
		return config{}, err
	}

	if *goalReviewRefuseAtFlag < 0 {
		return config{}, fmt.Errorf("goal-review-refuse-at must not be negative, got %d", *goalReviewRefuseAtFlag)
	}

	location, err := loadLocation(*timezoneFlag)
	if err != nil {
		return config{}, err
	}

	if err := validateStorageConflict(s3Settings.endpoint, *attachmentsDirFlag); err != nil {
		return config{}, err
	}

	return config{
		Mode:                      mode,
		Profile:                   profile,
		ListenAddr:                *listenFlag,
		DatabaseURL:               strings.TrimSpace(*dbFlag),
		ValkeyAddr:                strings.TrimSpace(*valkeyFlag),
		S3Endpoint:                s3Settings.endpoint,
		S3AccessKey:               s3Settings.accessKey,
		S3SecretKey:               s3Settings.secretKey,
		S3Bucket:                  s3Settings.bucket,
		S3Region:                  s3Settings.region,
		S3UseSSL:                  s3Settings.useSSL,
		AttachmentsDir:            strings.TrimSpace(*attachmentsDirFlag),
		SecretKeyHex:              secretKeys.active,
		SecretKeyID:               secretKeys.activeID,
		SecretFormerKeys:          secretKeys.former,
		ContentEncryption:         secretKeys.contentEncryption,
		ContentEncryptionExplicit: secretKeys.contentEncryptionExplicit,
		PasskeyRPID:               strings.TrimSpace(*passkeyRPIDFlag),
		PublicURL:                 strings.TrimRight(strings.TrimSpace(*publicURLFlag), "/"),
		StaticDir:                 strings.TrimSpace(*staticDirFlag),
		BinariesDir:               strings.TrimSpace(*binariesDirFlag),
		ModelsDir:                 strings.TrimSpace(*modelsDirFlag),
		ThumbnailCacheDir:         strings.TrimSpace(*thumbnailCacheDirFlag),
		AutoMigrate:               *migrateFlag,
		UpdateCheck:               parseBoolEnv(getenv("ODEA_UPDATE_CHECK")),
		ShutdownTimeout:           *shutdownFlag,
		WorkerFastInterval:        *workerFastFlag,
		SessionExpireAfter:        *sessionExpiryFlag,
		StuckSessionThreshold:     *stuckThresholdFlag,
		GoalReviewRefuseAt:        *goalReviewRefuseAtFlag,
		Location:                  location,
		TimezoneExplicit:          strings.TrimSpace(*timezoneFlag) != "",
	}, nil
}

type dirEnvSettings struct {
	staticDir, binariesDir, modelsDir, thumbnailCacheDir, attachmentsDir string
}

func readDirSettings(getenv func(string) string) dirEnvSettings {
	return dirEnvSettings{
		staticDir:         getenv("ODEA_STATIC_DIR"),
		binariesDir:       getenv("ODEA_BINARIES_DIR"),
		modelsDir:         getenv("ODEA_MODELS_DIR"),
		thumbnailCacheDir: getenv("ODEA_THUMBNAIL_CACHE_DIR"),
		attachmentsDir:    getenv("ODEA_ATTACHMENTS_DIR"),
	}
}

func validateStorageConflict(s3Endpoint, attachmentsDir string) error {
	if strings.TrimSpace(s3Endpoint) != "" && strings.TrimSpace(attachmentsDir) != "" {
		return errors.New("ODEA_S3_ENDPOINT and ODEA_ATTACHMENTS_DIR cannot both be set")
	}
	return nil
}

type s3EnvSettings struct {
	endpoint, accessKey, secretKey, bucket, region string
	useSSL                                         bool
}

func readS3Settings(getenv func(string) string) s3EnvSettings {
	bucket := strings.TrimSpace(getenv("ODEA_S3_BUCKET"))
	if bucket == "" {
		bucket = "agora-attachments"
	}
	return s3EnvSettings{
		endpoint:  strings.TrimSpace(getenv("ODEA_S3_ENDPOINT")),
		accessKey: strings.TrimSpace(getenv("ODEA_S3_ACCESS_KEY")),
		secretKey: strings.TrimSpace(getenv("ODEA_S3_SECRET_KEY")),
		bucket:    bucket,
		region:    strings.TrimSpace(getenv("ODEA_S3_REGION")),
		useSSL:    parseBoolEnv(getenv("ODEA_S3_USE_SSL")),
	}
}

type secretKeySettings struct {
	active, activeID, former  string
	contentEncryption         domain.ContentEncryptionMode
	contentEncryptionExplicit bool
}

func readSecretKeySettings(getenv func(string) string) (secretKeySettings, error) {
	id := getenv("ODEA_SECRET_KEY_ID")
	if id == "" {
		id = "v1"
	}
	active := strings.TrimSpace(getenv("ODEA_SECRET_KEY"))
	rawMode := getenv("ODEA_CONTENT_ENCRYPTION")
	mode, err := domain.ParseContentEncryptionMode(rawMode)
	if err != nil {
		return secretKeySettings{}, err
	}
	if err := domain.ValidateContentEncryption(mode, domain.ContentKeyStateOf(active)); err != nil {
		return secretKeySettings{}, err
	}
	return secretKeySettings{
		active:                    active,
		activeID:                  strings.TrimSpace(id),
		former:                    strings.TrimSpace(getenv("ODEA_SECRET_FORMER_KEYS")),
		contentEncryption:         mode,
		contentEncryptionExplicit: strings.TrimSpace(rawMode) != "",
	}, nil
}

// loadLocation resolves the instance time zone. An unknown name stops the
// startup: a silent fallback would fire wake-ups at the wrong hour.
func loadLocation(raw string) (*time.Location, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return time.UTC, nil
	}
	// time.LoadLocation takes "Local" for the host's zone, which is not an IANA name.
	if strings.EqualFold(name, "local") {
		return nil, fmt.Errorf("unknown ODEA_TIMEZONE %q: expected an IANA name such as Europe/London", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown ODEA_TIMEZONE %q: expected an IANA name such as Europe/London: %w", name, err)
	}
	return loc, nil
}

func parseBoolEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
