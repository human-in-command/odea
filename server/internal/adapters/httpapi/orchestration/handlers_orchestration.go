package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleStartReconnect(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body startReconnectBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	created, err := h.deps.Orchestration.StartReconnectStream(r.Context(), actor, body.MachineID, body.ID, body.Tool)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	flow := ReconnectStreamToJSON(created)
	httpx.WriteJSON(w, http.StatusCreated, apiv3.ReconnectFlowResponse{Flow: &flow})
}

type sessionPathCandidate struct {
	id     int64
	handle string
	code   string
	role   string
	byCode bool
	isLive bool
}

func splitSessionPathRef(ref string) (handle, code string) {
	handle, code = "", ref
	if idx := strings.IndexByte(ref, '#'); idx >= 0 {
		handle = strings.TrimSpace(ref[:idx])
		code = strings.TrimSpace(ref[idx+1:])
	}
	return handle, code
}

func ambiguousSessionRoleError(code string, byRole []sessionPathCandidate) error {
	items := make([]string, 0, len(byRole))
	for _, c := range byRole {
		items = append(items, fmt.Sprintf("%s#%s %q", c.handle, c.code, c.role))
	}
	return domain.Conflict(
		apiv3.CodeSessionAmbiguous,
		fmt.Sprintf("Role %q matches %d live sessions.", code, len(byRole)),
		"Address one session with its #<code>: "+strings.Join(items, ", ")+".",
	)
}

func (h *Handler) loadSessionPathCandidates(ctx context.Context, actor domain.Actor, ref, handle, code string) (byCode, byRole []sessionPathCandidate, err error) {
	rows, err := h.deps.Orchestration.ListSessionPathCandidates(ctx, actor.UserID, code, handle)
	if err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		c := sessionPathCandidate{id: row.ID, handle: row.Handle, code: row.Code, role: row.Role, byCode: row.ByCode, isLive: row.IsLive}
		if handle != "" && !strings.EqualFold(c.handle, handle) {
			continue
		}
		if c.byCode {
			byCode = append(byCode, c)
		} else {
			byRole = append(byRole, c)
		}
	}
	return byCode, byRole, nil
}

func (h *Handler) ResolveSessionPathID(ctx context.Context, actor domain.Actor, raw string) (int64, error) {
	ref := strings.TrimSpace(raw)
	if ref == "" {
		return 0, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Invalid session_id: must be a positive integer, session code, or active role.",
			"Provide a valid session identifier in the path.",
			apiv3.FieldProblem{Name: "session_id", Problem: "required"},
		)
	}
	var (
		parsedID  int64
		isNumeric bool
	)
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if id <= 0 {
			return 0, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Invalid session_id: must be a positive integer.",
				"Provide a positive numeric ID, session code, or active role.",
				apiv3.FieldProblem{Name: "session_id", Problem: "must be > 0"},
			)
		}
		parsedID = id
		isNumeric = true
	}
	if h.deps.DBReady && h.deps.Orchestration != nil {
		// Qualified forms: "#code" or "agent@machine#code".
		handle, code := splitSessionPathRef(ref)
		byCode, byRole, err := h.loadSessionPathCandidates(ctx, actor, ref, handle, code)
		if err != nil {
			return 0, err
		}
		if len(byCode) > 0 {
			return byCode[0].id, nil
		}
		if isNumeric {
			return parsedID, nil
		}
		if len(byRole) == 1 {
			return byRole[0].id, nil
		}
		if len(byRole) > 1 {
			return 0, ambiguousSessionRoleError(code, byRole)
		}
	}
	if isNumeric {
		return parsedID, nil
	}
	return 0, domain.NotFound(
		apiv3.CodeUnknownSession,
		"Session was not found.",
		"Verify the session ID, #<code> or agent@machine#<code>.",
	)
}

type rawInstallationAccount struct {
	Provider       string            `json:"provider"`
	AccountKey     string            `json:"account_key"`
	Key            string            `json:"key"`
	AccountLabel   string            `json:"account_label"`
	Label          string            `json:"label"`
	AccountType    string            `json:"account_type"`
	Type           string            `json:"type"`
	BillingTier    string            `json:"billing_tier"`
	Models         []json.RawMessage `json:"models"`
	MaxSlots       *int              `json:"max_slots"`
	AvailableSlots *int              `json:"available_slots"`
	Available      *bool             `json:"available"`
	Status         string            `json:"status"`
	Warm           *bool             `json:"warm"`
}

type rawInstallation struct {
	_                  struct{}                     `api:"name=agora__v3__machines__InstallationIn,title=InstallationIn"`
	Tool               string                       `json:"tool" api:"required,max=40,min=1"`
	Version            string                       `json:"version" api:"null,max=40"`
	Provider           string                       `json:"provider" api:"hidden"`
	AccountKey         string                       `json:"account_key" api:"hidden"`
	AccountLabel       string                       `json:"account_label" api:"hidden"`
	AccountType        string                       `json:"account_type" api:"hidden"`
	Accounts           []rawInstallationAccount     `json:"accounts" api:"hidden"`
	Capabilities       map[string]json.RawMessage   `json:"capabilities" api:"hidden"`
	Present            map[string]json.RawMessage   `json:"present" api:"type=@capabilityMap"`
	Missing            map[string]json.RawMessage   `json:"missing" api:"type=@stringMap"`
	MissingKinds       map[string]string            `json:"missing_kinds" api:"hidden"`
	Models             []json.RawMessage            `json:"models" api:"max=300,items=string|@modelShape,itemmax=100,itemmin=1"`
	Subscription       string                       `json:"subscription" api:"hidden"`
	Repositories       []json.RawMessage            `json:"repositories" api:"max=500,items=string|@repositoryShape"`
	Permission         string                       `json:"permission" api:"null,max=40"`
	Stale              []json.RawMessage            `json:"stale" api:"max=50,items=@staleShape"`
	Gaps               []json.RawMessage            `json:"gaps" api:"max=10,items=@gapShape"`
	TestedMinVersion   string                       `json:"tested_min_version" api:"hidden"`
	TestedMaxVersion   string                       `json:"tested_max_version" api:"hidden"`
	CompatStatus       string                       `json:"compat_status" api:"hidden"`
	MCP                *apiv3.InstallationMCP       `json:"mcp" api:"hidden"`
	ParallelAccounts   *bool                        `json:"parallel_accounts" api:"hidden"`
	AcceptedAccess     *[]apiv3.AcceptedAccess      `json:"accepted_access" api:"items=@acceptedAccessShape,null"`
	ManagedAccounts    []apiv3.ManagedAccountModels `json:"managed_accounts" api:"items=@managedAccountModelsShape,null"`
	LaunchConsent      *apiv3.LaunchConsent         `json:"launch_consent" api:"type=@launchConsentShape,null"`
	AvailableVersion   string                       `json:"available_version" api:"null,max=64"`
	AvailableCheckedAt string                       `json:"available_checked_at" api:"null,max=40"`
	// State is sent by the connector (`confirmed` on a tool it found) but not
	// stored yet: declared here so the wire test sees it, and reported for the
	// maintainer to decide what the server keeps of it.

	State *string `json:"state" api:"enum=detected|confirmed|excluded"`
}

func installationAccountInputs(accounts []rawInstallationAccount) []orchestrationapp.InstallationAccountInput {
	var accountsIn []orchestrationapp.InstallationAccountInput
	for _, a := range accounts {
		accKey := strings.TrimSpace(a.AccountKey)
		if accKey == "" {
			accKey = strings.TrimSpace(a.Key)
		}
		accLabel := strings.TrimSpace(a.AccountLabel)
		if accLabel == "" {
			accLabel = strings.TrimSpace(a.Label)
		}
		accType := strings.TrimSpace(a.AccountType)
		if accType == "" {
			accType = strings.TrimSpace(a.Type)
		}
		var models []any
		if a.Models != nil {
			models = make([]any, 0, len(a.Models))
			for _, raw := range a.Models {
				var v any
				if err := json.Unmarshal(raw, &v); err == nil {
					models = append(models, v)
				}
			}
		}
		accountsIn = append(accountsIn, orchestrationapp.InstallationAccountInput{
			Provider:       a.Provider,
			AccountKey:     accKey,
			AccountLabel:   accLabel,
			AccountType:    accType,
			BillingTier:    domain.BillingTier(a.BillingTier),
			Models:         models,
			MaxSlots:       a.MaxSlots,
			AvailableSlots: a.AvailableSlots,
			Available:      a.Available,
			Status:         a.Status,
			Warm:           a.Warm,
		})
	}
	return accountsIn
}

// connectorInstallationsBody is the body of PUT /api/v3/connector/installations.
// A field it does not read is ignored by the route, so that a newer connector
// still declares itself; the wire test decodes the connector's own payload
// strictly, so that a field added on one side only breaks the build.
type connectorInstallationsBody struct {
	_                      struct{}                   `api:"name=HostIn"`
	Contract               json.RawMessage            `json:"contract" api:"type=integer,null"`
	Connector              map[string]json.RawMessage `json:"connector" api:"type=@connectorShape,null,title=-"`
	Machine                map[string]json.RawMessage `json:"machine" api:"type=@machineShape,null,title=-"`
	Roots                  []json.RawMessage          `json:"roots" api:"max=20,items=string"`
	Inventory              map[string]json.RawMessage `json:"inventory" api:"null"`
	System                 map[string]json.RawMessage `json:"system" api:"null"`
	LocalAllowedGlobalMCPs *[]string                  `json:"local_allowed_global_mcps" api:"null"`
	Scopes                 *apiv3.MachineScopes       `json:"scopes" api:"hidden"`
	Installations          []rawInstallation          `json:"installations" api:"required,max=20"`
	Tools                  []rawInstallation          `json:"tools" api:"hidden"`
}

// machineDeclaration is nil when the body says nothing about the machine itself.
func machineDeclaration(body connectorInstallationsBody, localAllowedGlobalMCPs *[]string, now time.Time) *orchestrationapp.MachineDeclaration {
	hasContract := len(body.Contract) > 0 && string(body.Contract) != "null"
	if !hasContract && len(body.Connector) == 0 && len(body.Machine) == 0 && len(body.Roots) == 0 &&
		len(body.Inventory) == 0 && len(body.System) == 0 && localAllowedGlobalMCPs == nil && body.Scopes == nil {
		return nil
	}
	var contractRaw json.RawMessage
	if hasContract {
		contractRaw = body.Contract
	}
	machCaps := machineDeclarationCaps{
		DeclaredAt:             now.UTC().Format(time.RFC3339Nano),
		Contract:               contractRaw,
		Connector:              body.Connector,
		Roots:                  body.Roots,
		Inventory:              body.Inventory,
		LocalAllowedGlobalMCPs: localAllowedGlobalMCPs,
		Scopes:                 domain.NormalizeMachineScopes(body.Scopes),
	}
	mergeMachineDeclarationCaps(&machCaps, body.Machine)
	capsBytes, _ := json.Marshal(machCaps)
	var sysBytes []byte
	if len(body.System) > 0 {
		if b, err := json.Marshal(body.System); err == nil {
			sysBytes = b
		}
	}
	return &orchestrationapp.MachineDeclaration{Capabilities: capsBytes, System: sysBytes}
}

func (h *Handler) handlePutConnectorInstallations(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body connectorInstallationsBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var localAllowedGlobalMCPs *[]string
	if body.LocalAllowedGlobalMCPs != nil {
		clean, ref := domain.NormalizeGlobalMCPNameList(*body.LocalAllowedGlobalMCPs)
		if ref != nil {
			httpx.WriteError(w, r, h.deps.Logger, ref)
			return
		}
		localAllowedGlobalMCPs = &clean
	}
	raw := body.Installations
	if len(raw) == 0 {
		raw = body.Tools
	}
	items := make([]orchestrationapp.InstallationItemInput, 0, len(raw))
	for _, it := range raw {
		caps, err := buildInstallationCapsMap(
			it.Capabilities, it.Present, it.Missing, it.MissingKinds,
			it.Models, it.Subscription, it.Repositories, it.Permission, it.Stale, it.Gaps,
		)
		if err == nil {
			caps, err = withInstallationMCP(caps, it.MCP)
		}
		if err == nil {
			caps, err = withParallelAccounts(caps, it.ParallelAccounts)
		}
		if err == nil {
			caps, err = withAcceptedAccess(caps, it.AcceptedAccess)
		}
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Request body is not valid JSON.",
				"Send a valid JSON object matching the API contract.",
			).WithCause(err))
			return
		}
		items = append(items, orchestrationapp.InstallationItemInput{
			Tool:             it.Tool,
			ManagedAccounts:  it.ManagedAccounts,
			Version:          it.Version,
			Provider:         it.Provider,
			AccountKey:       it.AccountKey,
			AccountLabel:     it.AccountLabel,
			AccountType:      it.AccountType,
			Accounts:         installationAccountInputs(it.Accounts),
			Capabilities:     caps,
			LaunchConsent:    it.LaunchConsent.Normalized(),
			ParallelAccounts: it.ParallelAccounts,
			TestedMinVersion: it.TestedMinVersion,
			TestedMaxVersion: it.TestedMaxVersion,
			CompatStatus:     it.CompatStatus,

			AvailableVersion:   it.AvailableVersion,
			AvailableCheckedAt: it.AvailableCheckedAt,
		})
	}
	var machine *orchestrationapp.MachineDeclaration
	if h.deps.DBReady && actor.MachineID > 0 {
		machine = machineDeclaration(body, localAllowedGlobalMCPs, h.deps.Clock.Now())
	}
	saved, err := h.deps.Orchestration.DeclareInstallations(r.Context(), actor, items, machine)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out := make([]apiv3.Installation, 0, len(saved))
	for _, inst := range saved {
		out = append(out, InstallationToJSON(inst))
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorInstallationsResponse{Installations: out, Items: out})
}

func applyConnectorActionRepoFolderExclusion(params map[string]json.RawMessage) {
	folderStr := strings.TrimSpace(rawMapString(params, "folder"))
	if folderStr == "" {
		folderStr = strings.TrimSpace(rawMapString(params, "cwd"))
	}
	repoStr := strings.TrimSpace(rawMapString(params, "repository"))
	if repoStr == "" {
		repoStr = strings.TrimSpace(rawMapString(params, "repo"))
	}
	if folderStr != "" {
		setRawMapString(params, "folder", folderStr)
		delete(params, "repository")
		delete(params, "repo")
	} else if repoStr != "" {
		setRawMapString(params, "repository", repoStr)
		delete(params, "folder")
		delete(params, "cwd")
	}
}

func (h *Handler) buildSpawnInstruction(ctx context.Context, a domain.Action, params map[string]json.RawMessage) string {
	var threadID int64
	if a.OriginThreadID != nil && *a.OriginThreadID > 0 {
		threadID = *a.OriginThreadID
	} else if tidF, ok := rawMapFloat64(params, "thread_id"); ok && tidF > 0 {
		threadID = int64(tidF)
	}
	subject := rawMapString(params, "thread_subject")
	if subject == "" && threadID > 0 && h.deps.Orchestration != nil {
		subject = h.deps.Orchestration.ThreadSubject(ctx, threadID)
	}
	brief := rawMapString(params, "brief")
	if strings.TrimSpace(brief) == "" {
		brief = rawMapString(params, "instruction")
	}
	var briefMsgID int64
	if bmF, ok := rawMapFloat64(params, "brief_message_id"); ok && bmF > 0 {
		briefMsgID = int64(bmF)
	}
	instr := domain.FormatSpawnInstruction(threadID, subject, a.RequesterHandle, brief, briefMsgID)
	if raw, ok := params["attached_docs"]; ok {
		var rawDocs []struct {
			ID         float64 `json:"id"`
			Title      string  `json:"title"`
			AccessMode string  `json:"access_mode"`
		}
		if err := json.Unmarshal(raw, &rawDocs); err == nil && len(rawDocs) > 0 {
			docs := make([]domain.AttachedDocSummary, 0, len(rawDocs))
			for _, item := range rawDocs {
				if id := int64(item.ID); id > 0 {
					docs = append(docs, domain.AttachedDocSummary{ID: id, Title: item.Title, AccessMode: domain.DeckAccessMode(item.AccessMode)})
				}
			}
			instr = domain.AppendAttachedDocsToInstruction(instr, threadID, docs)
		}
	}
	return instr
}

// fullInstruction is a launch's whole brief: standard spawn briefs are wrapped
// in the instruction envelope, handoff and rescue briefs are left intact.
func (h *Handler) fullInstruction(ctx context.Context, a domain.Action, params map[string]json.RawMessage) string {
	if _, hasHandoff := params["handoff_id"]; !hasHandoff && !rawMapBool(params, "rescue") {
		return h.buildSpawnInstruction(ctx, a, params)
	}
	return rawMapString(params, "instruction")
}

// LaunchInstruction rebuilds the whole brief of the launch a session answers.
func (h *Handler) LaunchInstruction(ctx context.Context, l LaunchActionInput) string {
	params, ok := decodeJSONObjectMap(l.Parameters)
	if !ok {
		return ""
	}
	return h.fullInstruction(ctx, domain.Action{
		ID: l.ActionID, RequesterHandle: l.RequesterHandle, OriginThreadID: l.OriginThreadID,
	}, params)
}

// ConnectorActionToJSON formats a claimed action for the host connector wire
// protocol: resolves repository/folder mutual exclusion, wraps spawn briefs in
// the standard instruction envelope, and assigns a slugified tool session name.
func (h *Handler) ConnectorActionToJSON(ctx context.Context, a domain.Action) apiv3.Action {
	out := ActionToJSON(a)
	if a.Type != domain.ActionTypeSessionSpawn {
		return out
	}
	params, ok := decodeJSONObjectMap(out.Parameters)
	if !ok {
		return out
	}
	// Mutual exclusion: when folder is set, do not also send repository (and vice versa).
	applyConnectorActionRepoFolderExclusion(params)
	// Slugified session name for the tool ("agora-<action_id>-<short-role>").
	roleStr := rawMapString(params, "role")
	if strings.TrimSpace(roleStr) == "" {
		roleStr = rawMapString(params, "name")
	}
	setRawMapString(params, "name", domain.FormatSpawnSessionName(roleStr, a.ID))
	setRawMapString(params, "instruction", domain.LaunchCommandInstruction(h.fullInstruction(ctx, a, params)))
	if b, err := json.Marshal(params); err == nil {
		out.Parameters = b
	}
	return out
}
