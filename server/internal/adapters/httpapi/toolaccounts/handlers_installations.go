package toolaccounts

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type rawInstallationAccount struct {
	_              struct{}          `api:"name=InstallationAccountIn"`
	Provider       string            `json:"provider"`
	AccountKey     string            `json:"account_key"`
	AccountLabel   string            `json:"account_label"`
	AccountType    string            `json:"account_type"`
	BillingTier    string            `json:"billing_tier"`
	Models         []json.RawMessage `json:"models" api:"items=string|@modelShape"`
	MaxSlots       *int              `json:"max_slots"`
	AvailableSlots *int              `json:"available_slots"`
	Available      *bool             `json:"available"`
	Status         string            `json:"status"`
	Warm           *bool             `json:"warm"`
}

func installationAccountInputs(accounts []rawInstallationAccount) []toolaccountsapp.InstallationAccountInput {
	var accountsIn []toolaccountsapp.InstallationAccountInput
	for _, a := range accounts {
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
		accountsIn = append(accountsIn, toolaccountsapp.InstallationAccountInput{
			Provider:       a.Provider,
			AccountKey:     strings.TrimSpace(a.AccountKey),
			AccountLabel:   strings.TrimSpace(a.AccountLabel),
			AccountType:    strings.TrimSpace(a.AccountType),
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
	Scopes                 *apiv3.MachineScopes       `json:"scopes" api:"null"`
	Linger                 *apiv3.LingerState         `json:"linger" api:"null"`
	Installations          []rawInstallation          `json:"installations" api:"required,max=20"`
}

// machineDeclaration is nil when the body says nothing about the machine itself.
func machineDeclaration(body connectorInstallationsBody, localAllowedGlobalMCPs *[]string, now time.Time) *toolaccountsapp.MachineDeclaration {
	hasContract := len(body.Contract) > 0 && string(body.Contract) != "null"
	var linger apiv3.LingerState
	if body.Linger != nil {
		linger = domain.NormalizeLingerState(*body.Linger)
	}
	if !hasContract && len(body.Connector) == 0 && len(body.Machine) == 0 && len(body.Roots) == 0 &&
		len(body.Inventory) == 0 && len(body.System) == 0 && localAllowedGlobalMCPs == nil && body.Scopes == nil && linger == "" {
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
		Linger:                 linger,
	}
	mergeMachineDeclarationCaps(&machCaps, body.Machine)
	capsBytes, _ := json.Marshal(machCaps)
	var sysBytes []byte
	if len(body.System) > 0 {
		if b, err := json.Marshal(body.System); err == nil {
			sysBytes = b
		}
	}
	return &toolaccountsapp.MachineDeclaration{Capabilities: capsBytes, System: sysBytes}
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
	items := make([]toolaccountsapp.InstallationItemInput, 0, len(body.Installations))
	for _, it := range body.Installations {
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
		if err == nil {
			caps, err = withPermissionEffect(caps, it.PermissionEffect)
		}
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Request body is not valid JSON.",
				"Send a valid JSON object matching the API contract.",
			).WithCause(err))
			return
		}
		items = append(items, toolaccountsapp.InstallationItemInput{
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
			VersionMajor:     it.VersionMajor,
			UntestedMajor:    it.UntestedMajor,
			InstalledMajors:  installedMajorInputs(it.InstalledMajors),

			AvailableVersion:   it.AvailableVersion,
			AvailableCheckedAt: it.AvailableCheckedAt,
		})
	}
	var machine *toolaccountsapp.MachineDeclaration
	if h.deps.DBReady && actor.MachineID > 0 {
		machine = machineDeclaration(body, localAllowedGlobalMCPs, h.deps.Clock.Now())
	}
	saved, err := h.deps.ToolAccounts.DeclareInstallations(r.Context(), actor, items, machine)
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

type rawInstalledMajor struct {
	_                struct{} `api:"name=InstalledMajorIn"`
	Major            string   `json:"major" api:"required,min=1,max=20"`
	Version          string   `json:"version" api:"required,min=1,max=40"`
	TestedMinVersion string   `json:"tested_min_version" api:"null"`
	TestedMaxVersion string   `json:"tested_max_version" api:"null"`
	CompatStatus     string   `json:"compat_status" api:"null"`
	UntestedMajor    bool     `json:"untested_major" api:"default=false"`
	IsDefault        bool     `json:"is_default" api:"default=false"`
}

func installedMajorInputs(raw []rawInstalledMajor) []toolaccountsapp.InstalledMajorInput {
	if len(raw) == 0 {
		return nil
	}
	out := make([]toolaccountsapp.InstalledMajorInput, 0, len(raw))
	for _, m := range raw {
		out = append(out, toolaccountsapp.InstalledMajorInput{
			Major:            m.Major,
			Version:          m.Version,
			TestedMinVersion: m.TestedMinVersion,
			TestedMaxVersion: m.TestedMaxVersion,
			CompatStatus:     m.CompatStatus,
			UntestedMajor:    m.UntestedMajor,
			IsDefault:        m.IsDefault,
		})
	}
	return out
}

type rawInstallation struct {
	_                  struct{}                     `api:"name=agora__v3__machines__InstallationIn,title=InstallationIn"`
	Tool               string                       `json:"tool" api:"required,max=40,min=1"`
	Version            string                       `json:"version" api:"null,max=40"`
	Provider           string                       `json:"provider" api:"null"`
	AccountKey         string                       `json:"account_key" api:"hidden"`
	AccountLabel       string                       `json:"account_label" api:"hidden"`
	AccountType        string                       `json:"account_type" api:"hidden"`
	Accounts           []rawInstallationAccount     `json:"accounts" api:"null"`
	Capabilities       map[string]json.RawMessage   `json:"capabilities" api:"hidden"`
	Present            map[string]json.RawMessage   `json:"present" api:"type=@capabilityMap"`
	Missing            map[string]json.RawMessage   `json:"missing" api:"type=@stringMap"`
	MissingKinds       map[string]string            `json:"missing_kinds" api:"type=@stringMap"`
	Models             []json.RawMessage            `json:"models" api:"max=300,items=string|@modelShape,itemmax=100,itemmin=1"`
	Subscription       string                       `json:"subscription" api:"null"`
	Repositories       []json.RawMessage            `json:"repositories" api:"max=500,items=string|@repositoryShape"`
	Permission         string                       `json:"permission" api:"null,max=40"`
	PermissionEffect   apiv3.PermissionEffect       `json:"permission_effect" api:"null"`
	Stale              []json.RawMessage            `json:"stale" api:"max=50,items=@staleShape"`
	Gaps               []json.RawMessage            `json:"gaps" api:"max=10,items=@gapShape"`
	TestedMinVersion   string                       `json:"tested_min_version" api:"null"`
	TestedMaxVersion   string                       `json:"tested_max_version" api:"null"`
	CompatStatus       string                       `json:"compat_status" api:"null"`
	VersionMajor       string                       `json:"version_major" api:"null,max=20"`
	UntestedMajor      bool                         `json:"untested_major" api:"default=false"`
	InstalledMajors    []rawInstalledMajor          `json:"installed_majors" api:"null"`
	MCP                *apiv3.InstallationMCP       `json:"mcp" api:"null"`
	ParallelAccounts   *bool                        `json:"parallel_accounts"`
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
