package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/reqcache"
)

type bundleSessionJSONRow struct {
	ID                 int64            `json:"id"`
	AgentID            int64            `json:"agent_id"`
	MachineID          int64            `json:"machine_id"`
	OwnerUserID        int64            `json:"owner_user_id"`
	OwnerDisplayName   string           `json:"owner_display_name"`
	Code               string           `json:"code"`
	Role               string           `json:"role"`
	AgentName          string           `json:"agent_name"`
	Repo               string           `json:"repo"`
	AgentType          string           `json:"agent_type"`
	StartedAt          time.Time        `json:"started_at"`
	EndedAt            *time.Time       `json:"ended_at"`
	LastSeenAt         time.Time        `json:"last_seen_at"`
	WakeMode           string           `json:"wake_mode"`
	Model              *string          `json:"model"`
	Reasoning          *string          `json:"reasoning"`
	DeliveryBlocked    *string          `json:"delivery_blocked"`
	Deliverer          *string          `json:"deliverer"`
	DelivererAt        *time.Time       `json:"deliverer_at"`
	HeartbeatAt        *time.Time       `json:"heartbeat_at"`
	ContextUsed        *int             `json:"context_used"`
	ContextMax         *int             `json:"context_max"`
	MetricNature       *string          `json:"metric_nature"`
	MetricState        *string          `json:"metric_state"`
	MetricReason       *string          `json:"metric_reason"`
	MeasuredAt         *time.Time       `json:"measured_at"`
	MeasuredFor        *time.Time       `json:"measured_for"`
	RelaunchOf         *int64           `json:"relaunch_of"`
	Machine            string           `json:"machine"`
	ToolAccountID      *int64           `json:"tool_account_id"`
	AccountProvider    string           `json:"account_provider"`
	AccountLabel       string           `json:"account_label"`
	Hibernated         bool             `json:"hibernated"`
	HibernatedAt       *time.Time       `json:"hibernated_at"`
	SpawnParentCode    *string          `json:"spawn_parent_code"`
	HandoffNote        *string          `json:"handoff_note"`
	HandoffKeyID       *string          `json:"handoff_key_id"`
	HandoffOwnerUserID int64            `json:"handoff_owner_user_id"`
	HandoffState       string           `json:"handoff_state"`
	RepositoryID       *int64           `json:"repository_id"`
	RepoRemote         string           `json:"repo_remote"`
	RepoRoot           string           `json:"repo_root"`
	CWD                string           `json:"cwd"`
	AgentRepo          string           `json:"agent_repo"`
	Parameters         *json.RawMessage `json:"parameters"`
	Adapter            string           `json:"adapter"`
	InstallationID     *int64           `json:"installation_id"`
	AccountType        string           `json:"account_type"`
	PromptCacheTTL     string           `json:"prompt_cache_ttl"`
	LastCacheWrite5m   int64            `json:"last_cache_write_5m"`
	LastCacheWrite1h   int64            `json:"last_cache_write_1h"`
}

type bundleCreditJSONRow struct {
	OwnerUserID           int64            `json:"owner_user_id"`
	ToolAccountID         int64            `json:"tool_account_id"`
	Provider              string           `json:"provider"`
	Type                  string           `json:"type"`
	BillingTier           string           `json:"billing_tier"`
	BillingTierOverride   string           `json:"billing_tier_override"`
	Capabilities          *json.RawMessage `json:"capabilities"`
	Suspended             bool             `json:"suspended"`
	Resumed               bool             `json:"resumed"`
	SwitchesSessionsSince *time.Time       `json:"switches_sessions_since"`
	Scope                 *string          `json:"scope"`
	WindowName            *string          `json:"window_name"`
	Utilization           *float64         `json:"utilization"`
	ResetsAt              *time.Time       `json:"resets_at"`
	MeasuredAt            *time.Time       `json:"measured_at"`
}

type bundleInstallationJSONRow struct {
	ID               int64           `json:"id"`
	MachineID        int64           `json:"machine_id"`
	Tool             string          `json:"tool"`
	ToolAccountID    *int64          `json:"tool_account_id"`
	ParallelAccounts *bool           `json:"parallel_accounts"`
	Accounts         json.RawMessage `json:"accounts"`
}

type bundleProjectRepoJSONRow struct {
	OwnerUserID      int64    `json:"owner_user_id"`
	ID               int64    `json:"id"`
	CanonicalKey     string   `json:"canonical_key"`
	DisplayName      string   `json:"display_name"`
	SheetTitle       string   `json:"sheet_title"`
	MergedIntoID     *int64   `json:"merged_into_id"`
	ResponderAgentID *int64   `json:"responder_agent_id"`
	Spaces           []string `json:"spaces"`
	AllSpaces        bool     `json:"all_spaces"`
}

type bundleOverviewRawPayloads struct {
	sessions, launcherNodes, workBuckets, threadCounts          []byte
	declaredModels, toolOutages, creditRows, deliveryInsts      []byte
	levelOverrides, levelChoices                                []byte
	projectRepos, projectAliases, projectForges, projectPresenc []byte
}

func (r *UIRepo) LoadOverviewSessionsBundle(ctx context.Context, req uiports.UIOverviewSessionsBundleRequest) (uiports.UIOverviewSessionsBundle, error) {
	var raw bundleOverviewRawPayloads
	err := r.q(ctx).QueryRow(
		ctx,
		loadOverviewSessionsBundleSQL(),
		req.UserID,
		req.Now,
		req.PresenceCut,
		req.WindowStart,
		req.AllTime,
		req.RecentCutoff,
		req.WorkWindowStart,
		req.WorkBuckets,
		float64(domain.OverviewWorkBucketMin*60),
		domain.WallThreshold,
		req.Now.Add(-domain.CreditMeasureMaxAge),
	).Scan(
		&raw.sessions, &raw.launcherNodes, &raw.workBuckets, &raw.threadCounts,
		&raw.declaredModels, &raw.toolOutages, &raw.creditRows, &raw.deliveryInsts,
		&raw.levelOverrides, &raw.levelChoices,
		&raw.projectRepos, &raw.projectAliases, &raw.projectForges, &raw.projectPresenc,
	)
	if err != nil {
		return uiports.UIOverviewSessionsBundle{}, fmt.Errorf("load overview sessions bundle: %w", err)
	}
	return decodeOverviewSessionsBundle(ctx, req, raw, r.crypto)
}

func decodeOverviewSessionsBundle(ctx context.Context, req uiports.UIOverviewSessionsBundleRequest, raw bundleOverviewRawPayloads, crypto contentCrypto) (uiports.UIOverviewSessionsBundle, error) {
	bundle := uiports.UIOverviewSessionsBundle{Loaded: true}
	var metas []deliverySessionMeta
	var err error
	bundle.Sessions, bundle.SessionExtras, metas, err = decodeBundleSessions(raw.sessions, reqcache.SessionExtrasFrom(ctx), crypto)
	if err != nil {
		return uiports.UIOverviewSessionsBundle{}, err
	}
	if bundle.LauncherNodes, bundle.WorkBuckets, bundle.ThreadCounts, err = decodeBundleGraphAndCounts(raw); err != nil {
		return uiports.UIOverviewSessionsBundle{}, err
	}
	if bundle.DeclaredModels, bundle.ToolOutages, err = decodeBundleMachineSideData(raw); err != nil {
		return uiports.UIOverviewSessionsBundle{}, err
	}
	if bundle.LevelOverrides, bundle.LevelChoices, err = decodeBundleLevels(raw); err != nil {
		return uiports.UIOverviewSessionsBundle{}, err
	}
	if bundle.DeliveryStates, err = buildBundleDeliveryStates(raw.creditRows, raw.deliveryInsts, metas, req.Now); err != nil {
		return uiports.UIOverviewSessionsBundle{}, err
	}
	indexes, respByOwner, err := buildBundleProjectIndexes(ctx, req.UserID, bundle.Sessions, raw)
	if err != nil {
		return uiports.UIOverviewSessionsBundle{}, err
	}
	bundle.OwnerProjectIndex = indexes[req.UserID]
	bundle.ForeignPublicNames = resolveBundleForeignPublicNames(req.UserID, bundle.Sessions, bundle.SessionExtras, indexes, respByOwner)
	return bundle, nil
}

func decodeBundleSessions(raw []byte, cache *reqcache.SessionExtras, crypto contentCrypto) ([]uiports.UIOverviewSessionRow, []uiports.OverviewSessionExtraRow, []deliverySessionMeta, error) {
	var parsed []bundleSessionJSONRow
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, nil, nil, fmt.Errorf("decode bundle sessions: %w", err)
	}
	rows := make([]uiports.UIOverviewSessionRow, 0, len(parsed))
	extras := make([]uiports.OverviewSessionExtraRow, 0, len(parsed))
	var liveStates []domain.DeliverySessionState
	var liveMetas []deliverySessionMeta
	for _, r := range parsed {
		var handoffNoteChars *int
		if r.HandoffNote != nil {
			plainNote, err := crypto.openHandoffOptText(r.HandoffOwnerUserID, "handoff_note", r.HandoffKeyID, r.HandoffNote)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("open bundle session %d handoff note: %w", r.ID, err)
			}
			n := utf8.RuneCountInString(*plainNote)
			handoffNoteChars = &n
		}
		sr := uiports.UIOverviewSessionRow{
			ID: r.ID, AgentID: r.AgentID, MachineID: r.MachineID, OwnerUserID: r.OwnerUserID,
			OwnerDisplayName: r.OwnerDisplayName, Code: r.Code, Role: r.Role,
			Handle:    domain.FormatAgentHandle(r.AgentName, r.Machine, r.AgentType == domain.AgentTypeHuman),
			AgentName: r.AgentName, Repo: r.Repo, AgentType: r.AgentType,
			StartedAt: r.StartedAt, EndedAt: r.EndedAt, LastSeenAt: r.LastSeenAt,
			WakeMode: domain.WakeMode(r.WakeMode), Model: r.Model, Reasoning: r.Reasoning,
			DeliveryBlocked: r.DeliveryBlocked, Deliverer: r.Deliverer, DelivererAt: r.DelivererAt,
			HeartbeatAt: r.HeartbeatAt, ContextUsed: r.ContextUsed, ContextMax: r.ContextMax,
			MetricNature: r.MetricNature, MetricState: r.MetricState, MetricReason: r.MetricReason,
			MeasuredAt: r.MeasuredAt, MeasuredFor: r.MeasuredFor, RelaunchOf: r.RelaunchOf,
			Machine: r.Machine, ToolAccountID: r.ToolAccountID, AccountProvider: r.AccountProvider,
			AccountLabel: r.AccountLabel, Hibernated: r.Hibernated, HibernatedAt: r.HibernatedAt,
			SpawnParentCode: r.SpawnParentCode, HandoffNoteChars: handoffNoteChars,
			HandoffState: r.HandoffState, AccountType: domain.ToolAccountType(r.AccountType), PromptCacheTTL: domain.CacheWriteTTL(r.PromptCacheTTL),
			LastCacheWrite5m: r.LastCacheWrite5m, LastCacheWrite1h: r.LastCacheWrite1h,
		}
		var params []byte
		if r.Parameters != nil {
			params = []byte(*r.Parameters)
		}
		extra := uiports.OverviewSessionExtraRow{
			SessionID: r.ID,
			Input: domain.SessionProjectInput{
				RepositoryID: r.RepositoryID, Remote: r.RepoRemote, RepoRoot: r.RepoRoot,
				CWD: r.CWD, AgentRepo: r.AgentRepo, MachineID: r.MachineID,
			},
			MachineOwner: r.OwnerUserID,
			Parameters:   params,
		}
		rows = append(rows, sr)
		extras = append(extras, extra)
		if cache != nil {
			cache.Put(r.ID, reqcache.SessionExtra{
				Input: extra.Input, MachineOwner: extra.MachineOwner, Parameters: extra.Parameters, Found: true,
			})
		}
		if r.EndedAt == nil || r.Hibernated {
			st := domain.DeliverySessionState{
				SessionID: r.ID, AgentID: r.AgentID, MachineID: r.MachineID,
				OwnerUserID: r.OwnerUserID, Code: r.Code, WakeMode: sr.WakeMode,
			}
			if r.Deliverer != nil {
				st.Deliverer = *r.Deliverer
			}
			if r.DeliveryBlocked != nil {
				st.DeliveryBlocked = *r.DeliveryBlocked
			}
			liveStates = append(liveStates, st)
			model := ""
			if r.Model != nil {
				model = *r.Model
			}
			liveMetas = append(liveMetas, deliverySessionMeta{
				adapter: r.Adapter, agentType: r.AgentType, model: model,
				toolAccountID: r.ToolAccountID, installationID: r.InstallationID,
			})
		}
	}
	for i := range liveStates {
		liveMetas[i].state = &liveStates[i]
	}
	return rows, extras, liveMetas, nil
}

func decodeBundleGraphAndCounts(raw bundleOverviewRawPayloads) ([]uiports.UIOverviewLauncherNode, []uiports.UIOverviewSessionWorkBucket, []uiports.UIOverviewSessionThreadCountRow, error) {
	var rawNodes []struct {
		SessionID     int64  `json:"session_id"`
		Code          string `json:"code"`
		RelaunchOf    *int64 `json:"relaunch_of"`
		SpawnParentID *int64 `json:"spawn_parent_id"`
	}
	if err := json.Unmarshal(raw.launcherNodes, &rawNodes); err != nil {
		return nil, nil, nil, fmt.Errorf("decode bundle launcher nodes: %w", err)
	}
	nodes := make([]uiports.UIOverviewLauncherNode, 0, len(rawNodes))
	for _, n := range rawNodes {
		nodes = append(nodes, uiports.UIOverviewLauncherNode{
			SessionID: n.SessionID, Code: n.Code, RelaunchOf: n.RelaunchOf, SpawnParentID: n.SpawnParentID,
		})
	}
	var rawWork []struct {
		SessionID      int64      `json:"session_id"`
		OwnerUserID    int64      `json:"owner_user_id"`
		Bucket         int        `json:"bucket"`
		WorkingSeconds int        `json:"working_seconds"`
		ContextTokens  *int64     `json:"context_tokens"`
		ContextAt      *time.Time `json:"context_at"`
	}
	if err := json.Unmarshal(raw.workBuckets, &rawWork); err != nil {
		return nil, nil, nil, fmt.Errorf("decode bundle work buckets: %w", err)
	}
	work := make([]uiports.UIOverviewSessionWorkBucket, 0, len(rawWork))
	for _, w := range rawWork {
		work = append(work, uiports.UIOverviewSessionWorkBucket{
			SessionID: w.SessionID, OwnerUserID: w.OwnerUserID, Bucket: w.Bucket,
			WorkingSeconds: w.WorkingSeconds, ContextTokens: w.ContextTokens, ContextAt: w.ContextAt,
		})
	}
	var rawCounts []struct {
		SessionID int64 `json:"session_id"`
		ThreadID  int64 `json:"thread_id"`
		Count     int   `json:"count"`
		Recent    int   `json:"recent"`
	}
	if err := json.Unmarshal(raw.threadCounts, &rawCounts); err != nil {
		return nil, nil, nil, fmt.Errorf("decode bundle thread counts: %w", err)
	}
	counts := make([]uiports.UIOverviewSessionThreadCountRow, 0, len(rawCounts))
	for _, c := range rawCounts {
		counts = append(counts, uiports.UIOverviewSessionThreadCountRow{
			SessionID: c.SessionID, ThreadID: c.ThreadID, Count: c.Count, Recent: c.Recent,
		})
	}
	return nodes, work, counts, nil
}

func decodeBundleMachineSideData(raw bundleOverviewRawPayloads) ([]uiports.UIOverviewDeclaredModelsRow, []uiports.UIOverviewToolOutageRow, error) {
	var rawModels []struct {
		MachineID    int64           `json:"machine_id"`
		Tool         string          `json:"tool"`
		ModelsRaw    json.RawMessage `json:"models_raw"`
		Capabilities json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal(raw.declaredModels, &rawModels); err != nil {
		return nil, nil, fmt.Errorf("decode bundle declared models: %w", err)
	}
	models := make([]uiports.UIOverviewDeclaredModelsRow, 0, len(rawModels))
	for _, m := range rawModels {
		if resolved := installationDeclaredModelsRaw(m.ModelsRaw, m.Capabilities); len(resolved) > 0 {
			models = append(models, uiports.UIOverviewDeclaredModelsRow{
				MachineID: m.MachineID, Tool: m.Tool, ModelsRaw: resolved,
			})
		}
	}
	var rawOutages []struct {
		MachineID int64  `json:"machine_id"`
		Tool      string `json:"tool"`
	}
	if err := json.Unmarshal(raw.toolOutages, &rawOutages); err != nil {
		return nil, nil, fmt.Errorf("decode bundle tool outages: %w", err)
	}
	outages := make([]uiports.UIOverviewToolOutageRow, 0, len(rawOutages))
	for _, o := range rawOutages {
		outages = append(outages, uiports.UIOverviewToolOutageRow{MachineID: o.MachineID, Tool: o.Tool})
	}
	return models, outages, nil
}

func decodeBundleLevels(raw bundleOverviewRawPayloads) (map[int64][]domain.UserLevelOverride, map[int64][]domain.LevelModelChoice, error) {
	var rawOv []struct {
		OwnerUserID int64     `json:"owner_user_id"`
		Tool        string    `json:"tool"`
		Provider    string    `json:"provider"`
		ModelID     string    `json:"model_id"`
		Rank        int       `json:"rank"`
		UpdatedAt   time.Time `json:"updated_at"`
	}
	if err := json.Unmarshal(raw.levelOverrides, &rawOv); err != nil {
		return nil, nil, fmt.Errorf("decode bundle level overrides: %w", err)
	}
	overrides := make(map[int64][]domain.UserLevelOverride)
	for _, ov := range rawOv {
		overrides[ov.OwnerUserID] = append(overrides[ov.OwnerUserID], domain.UserLevelOverride{
			OwnerUserID: ov.OwnerUserID, Tool: ov.Tool, Provider: ov.Provider,
			ModelID: ov.ModelID, Rank: ov.Rank, UpdatedAt: ov.UpdatedAt,
		})
	}
	var rawChoices []struct {
		OwnerUserID int64   `json:"owner_user_id"`
		Tool        string  `json:"tool"`
		Provider    string  `json:"provider"`
		QuotaKey    string  `json:"quota_key"`
		LevelRank   int     `json:"level_rank"`
		ModelID     *string `json:"model_id"`
	}
	if err := json.Unmarshal(raw.levelChoices, &rawChoices); err != nil {
		return nil, nil, fmt.Errorf("decode bundle level choices: %w", err)
	}
	choices := make(map[int64][]domain.LevelModelChoice)
	for _, c := range rawChoices {
		choice := domain.LevelModelChoice{Tool: c.Tool, Provider: c.Provider, QuotaKey: c.QuotaKey, LevelRank: c.LevelRank}
		choice.SetStoredModel(c.ModelID)
		choices[c.OwnerUserID] = append(choices[c.OwnerUserID], choice)
	}
	return overrides, choices, nil
}

func buildBundleDeliveryStates(rawCredit, rawInst []byte, metas []deliverySessionMeta, now time.Time) (map[int64]domain.DeliverySessionState, error) {
	out := make(map[int64]domain.DeliverySessionState, len(metas))
	if len(metas) == 0 {
		return out, nil
	}
	var creditRows []bundleCreditJSONRow
	if err := json.Unmarshal(rawCredit, &creditRows); err != nil {
		return nil, fmt.Errorf("decode bundle credit rows: %w", err)
	}
	accounts := make(map[int64][]domain.ToolAccount)
	windows := make(map[int64][]domain.QuotaWindow)
	for _, r := range creditRows {
		acc := domain.ToolAccount{
			OwnerUserID: r.OwnerUserID, ID: r.ToolAccountID, Provider: r.Provider, Type: r.Type,
			BillingTier: domain.BillingTier(r.BillingTier), BillingTierOverride: domain.BillingTier(r.BillingTierOverride),
			Suspended: r.Suspended, Resumed: r.Resumed, SwitchesSessionsSince: r.SwitchesSessionsSince,
		}
		if r.Capabilities != nil {
			acc.Capabilities = []byte(*r.Capabilities)
		}
		owned := accounts[acc.OwnerUserID]
		if len(owned) == 0 || owned[len(owned)-1].ID != acc.ID {
			accounts[acc.OwnerUserID] = append(owned, acc)
		}
		if r.Scope != nil && r.WindowName != nil && r.MeasuredAt != nil {
			windows[acc.OwnerUserID] = append(windows[acc.OwnerUserID], domain.QuotaWindow{
				ToolAccountID: acc.ID, Scope: *r.Scope, WindowName: *r.WindowName,
				Utilization: r.Utilization, ResetsAt: r.ResetsAt, MeasuredAt: *r.MeasuredAt,
			})
		}
	}
	credit := make(map[int64]ownerDeliveryCredit)
	for ownerID, owned := range accounts {
		held := append(windows[ownerID], domain.BackoffQuotaWindows(owned, now)...)
		if board := domain.NewCreditBoard(owned, held, nil, now); !board.Quiet() {
			credit[ownerID] = ownerDeliveryCredit{accounts: owned, board: board}
		}
	}
	if len(credit) > 0 {
		var instRows []bundleInstallationJSONRow
		if err := json.Unmarshal(rawInst, &instRows); err != nil {
			return nil, fmt.Errorf("decode bundle delivery installations: %w", err)
		}
		installations := make([]domain.Installation, 0, len(instRows))
		for _, r := range instRows {
			accs, err := decodeInstallationAccountLinks([]byte(r.Accounts))
			if err != nil {
				return nil, fmt.Errorf("decode accounts of installation %d: %w", r.ID, err)
			}
			installations = append(installations, domain.Installation{
				ID: r.ID, MachineID: r.MachineID, Tool: r.Tool, ToolAccountID: r.ToolAccountID,
				ParallelAccounts: r.ParallelAccounts, Accounts: accs,
			})
		}
		markDeliveryCredit(metas, credit, installations, now)
	}
	for _, m := range metas {
		out[m.state.SessionID] = *m.state
	}
	return out, nil
}

func buildBundleProjectIndexes(ctx context.Context, userID int64, sessions []uiports.UIOverviewSessionRow, raw bundleOverviewRawPayloads) (map[int64]*domain.ProjectIndex, map[int64]map[int64]int64, error) {
	ownerSet := make(map[int64]struct{})
	var ownerIDs []int64
	addOwner := func(oid int64) {
		if oid <= 0 {
			return
		}
		if _, dup := ownerSet[oid]; dup {
			return
		}
		ownerSet[oid] = struct{}{}
		ownerIDs = append(ownerIDs, oid)
	}
	addOwner(userID)
	for _, sr := range sessions {
		addOwner(sr.OwnerUserID)
	}
	reposByOwner, respByOwner, err := decodeBundleProjectRepos(raw.projectRepos)
	if err != nil {
		return nil, nil, err
	}
	aliasesByOwner, forgeByOwner, presencesByOwner, err := decodeBundleProjectMaps(raw)
	if err != nil {
		return nil, nil, err
	}
	indexes := make(map[int64]*domain.ProjectIndex, len(ownerIDs))
	cache := reqcache.ProjectIndexesFrom(ctx)
	for _, oid := range ownerIDs {
		if cache != nil {
			if cached, ok := cache.Get(oid); ok {
				indexes[oid] = cached.Index
				respByOwner[oid] = cached.Responders
				continue
			}
		}
		idx := domain.NewProjectIndex(reposByOwner[oid], aliasesByOwner[oid], forgeByOwner[oid], presencesByOwner[oid])
		indexes[oid] = idx
		if cache != nil {
			cache.Put(oid, reqcache.OwnerIndex{Index: idx, Responders: respByOwner[oid]})
		}
	}
	return indexes, respByOwner, nil
}

func decodeBundleProjectRepos(raw []byte) (map[int64][]domain.ProjectIndexRepo, map[int64]map[int64]int64, error) {
	var parsed []bundleProjectRepoJSONRow
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, nil, fmt.Errorf("decode bundle project repos: %w", err)
	}
	reposByOwner := make(map[int64][]domain.ProjectIndexRepo)
	respByOwner := make(map[int64]map[int64]int64)
	for _, r := range parsed {
		reposByOwner[r.OwnerUserID] = append(reposByOwner[r.OwnerUserID], domain.ProjectIndexRepo{
			ID: r.ID, CanonicalKey: r.CanonicalKey, DisplayName: r.DisplayName,
			SheetTitle: r.SheetTitle, MergedIntoID: r.MergedIntoID, Spaces: r.Spaces, AllSpaces: r.AllSpaces,
		})
		if r.ResponderAgentID != nil && *r.ResponderAgentID > 0 {
			if respByOwner[r.OwnerUserID] == nil {
				respByOwner[r.OwnerUserID] = make(map[int64]int64)
			}
			if _, exists := respByOwner[r.OwnerUserID][*r.ResponderAgentID]; !exists {
				respByOwner[r.OwnerUserID][*r.ResponderAgentID] = r.ID
			}
		}
	}
	return reposByOwner, respByOwner, nil
}

func decodeBundleProjectMaps(raw bundleOverviewRawPayloads) (map[int64]map[string]int64, map[int64]map[string]string, map[int64][]domain.ProjectIndexPresence, error) {
	var rawAliases []struct {
		OwnerUserID  int64  `json:"owner_user_id"`
		AliasKey     string `json:"alias_key"`
		RepositoryID int64  `json:"repository_id"`
	}
	if err := json.Unmarshal(raw.projectAliases, &rawAliases); err != nil {
		return nil, nil, nil, fmt.Errorf("decode bundle project aliases: %w", err)
	}
	aliasesByOwner := make(map[int64]map[string]int64)
	for _, a := range rawAliases {
		if aliasesByOwner[a.OwnerUserID] == nil {
			aliasesByOwner[a.OwnerUserID] = make(map[string]int64)
		}
		aliasesByOwner[a.OwnerUserID][a.AliasKey] = a.RepositoryID
	}
	var rawForge []struct {
		OwnerUserID   int64  `json:"owner_user_id"`
		AliasHost     string `json:"alias_host"`
		CanonicalHost string `json:"canonical_host"`
	}
	if err := json.Unmarshal(raw.projectForges, &rawForge); err != nil {
		return nil, nil, nil, fmt.Errorf("decode bundle forge aliases: %w", err)
	}
	forgeByOwner := make(map[int64]map[string]string)
	for _, f := range rawForge {
		if forgeByOwner[f.OwnerUserID] == nil {
			forgeByOwner[f.OwnerUserID] = make(map[string]string)
		}
		forgeByOwner[f.OwnerUserID][f.AliasHost] = f.CanonicalHost
	}
	var rawPres []struct {
		OwnerUserID  int64  `json:"owner_user_id"`
		RepositoryID int64  `json:"repository_id"`
		MachineID    int64  `json:"machine_id"`
		Path         string `json:"path"`
	}
	if err := json.Unmarshal(raw.projectPresenc, &rawPres); err != nil {
		return nil, nil, nil, fmt.Errorf("decode bundle project presences: %w", err)
	}
	presencesByOwner := make(map[int64][]domain.ProjectIndexPresence)
	for _, p := range rawPres {
		presencesByOwner[p.OwnerUserID] = append(presencesByOwner[p.OwnerUserID], domain.ProjectIndexPresence{
			RepositoryID: p.RepositoryID, MachineID: p.MachineID, Path: p.Path,
		})
	}
	return aliasesByOwner, forgeByOwner, presencesByOwner, nil
}

func resolveBundleForeignPublicNames(
	userID int64,
	rows []uiports.UIOverviewSessionRow,
	extras []uiports.OverviewSessionExtraRow,
	indexes map[int64]*domain.ProjectIndex,
	respByOwner map[int64]map[int64]int64,
) map[int64]domain.PublicAgentName {
	lastIdxByAgent := make(map[int64]int)
	var foreignOwners []int64
	ownerSeen := make(map[int64]struct{})
	for i, sr := range rows {
		if sr.OwnerUserID == userID || sr.AgentID <= 0 || domain.IsHumanAgentType(sr.AgentType) || domain.IsGuestAgentType(sr.AgentType) {
			continue
		}
		lastIdxByAgent[sr.AgentID] = i
		if sr.OwnerUserID > 0 {
			if _, dup := ownerSeen[sr.OwnerUserID]; !dup {
				ownerSeen[sr.OwnerUserID] = struct{}{}
				foreignOwners = append(foreignOwners, sr.OwnerUserID)
			}
		}
	}
	out := make(map[int64]domain.PublicAgentName, len(lastIdxByAgent))
	if len(lastIdxByAgent) == 0 {
		return out
	}
	responders := mergeResponderRepos(foreignOwners, respByOwner)
	for aid, idx := range lastIdxByAgent {
		sr := rows[idx]
		in := extras[idx].Input
		sd := publicAgentSeed{
			agentID: sr.AgentID, agentType: sr.AgentType, machineID: sr.MachineID,
			agentRepo: in.AgentRepo, ownerID: sr.OwnerUserID, ownerName: sr.OwnerDisplayName,
			repoID: in.RepositoryID, remote: in.Remote, repoRoot: in.RepoRoot, cwd: in.CWD,
		}
		out[aid] = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
			SheetTitle:       publicAgentSheetTitle(aid, &sd, indexes, responders),
			OwnerDisplayName: sr.OwnerDisplayName,
			AgentType:        sr.AgentType,
		})
	}
	return out
}
