// Declaration to Odea (PUT /api/v3/connector/installations): the fingerprint of the
// binary, the body of the declaration and its formatting (capabilities,
// spawned sessions, tree).
package connector

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/state"
	"odea/connector/internal/version"
	"odea/shared/apiv3"
)

// Fingerprint: the short fingerprint of the binary (12 characters of its
// sha256). The installed binary is read again at its fixed path
// (~/.odea/bin/odea): an update replaces it by rename, and /proc/self/exe
// would then follow the old file, now odea.precedent.
func Fingerprint() string {
	h := sha256.New()
	exe, err := os.Executable()
	if ch, e := state.Here(); err == nil && e == nil && filepath.Dir(exe) == ch.Bin {
		exe = ch.Binary
	}
	if err == nil {
		if f, err := os.Open(exe); err == nil {
			_, _ = io.Copy(h, f)
			f.Close()
		}
	}
	if err != nil {
		h.Write([]byte("absent"))
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func (c *Connector) machineDeclaration() (*OrderedMap[PresentCapability], *OrderedMap[string], *OrderedMap[string]) {
	return ToOrderedDeclarationWithKinds(contract.CapabilitiesOf(c.Machine, contract.LevelMachine, contract.ScopeMachine, c.Rules()))
}

func machineDecl(p *OrderedMap[PresentCapability], a, mk *OrderedMap[string]) MachineDeclarationPayload {
	out := MachineDeclarationPayload{Present: p, Missing: a}
	if mk != nil && mk.Len() > 0 {
		out.MissingKinds = mk
	}
	return out
}

// modelsView: the declared form of a catalogue — a bare string for a bare
// entry (the usual case), the described object `{id, label?, default?,
// window?}` otherwise: NO other field, the server route is `extra=forbid`
// (the pattern of the `modes` incident). The context window when the tool's
// source says it (0: the field stays absent). contract.MaxModels at most.
func modelsView(l []contract.CatalogModel) []any {
	out := []any{}
	for i, m := range l {
		if i >= contract.MaxModels {
			break
		}
		if m.Label == "" && !m.Default && m.Window == 0 {
			out = append(out, m.ID)
			continue
		}
		out = append(out, CatalogModelEntry{
			ID:      m.ID,
			Label:   m.Label,
			Default: m.Default,
			Window:  m.Window,
		})
	}
	return out
}

// toolSubscriptions: tool -> a fingerprint of the account it runs on, for the tools whose
// account is known for sure (one account, not excluded). Odea shares the models of a tool
// between the machines of one subscription; the account's identifier itself stays here. A
// tool whose models the user set in this machine's configuration is left out by the caller:
// that list is a choice.
func (c *Connector) toolSubscriptions() map[string]string {
	subs, _ := c.toolSubscriptionData()
	return subs
}

type resolvedToolAccount struct {
	provider contract.Provider
	account  contract.LocalAccount
	key      string
}

// toolSubscriptionData: the fingerprints above, and tool -> the provider of
// the account it runs on when every account serving it agrees on the provider
// (several accounts of one provider still name it). The provider is declared
// with the installation so Odea binds it to that provider's account, even
// when it is not the tool's native provider.
func (c *Connector) toolSubscriptionData() (map[string]string, map[string]string) {
	return c.toolSubscriptionDataFrom(c.accounts())
}

func (c *Connector) toolSubscriptionDataFrom(accounts []machineAccount) (map[string]string, map[string]string) {
	keys := map[string]string{}
	several := map[string]bool{}
	providers := map[string]string{}
	severalProviders := map[string]bool{}
	for _, x := range accounts {
		key := c.AccountKey(x.f, x.c)
		if key == "" || c.accountState(x.f, x.c) == "excluded" {
			continue
		}
		for _, tool := range x.c.Tools {
			if k, ok := keys[tool]; ok && k != key {
				several[tool] = true
			}
			keys[tool] = key
			if x.c.Provider != "" {
				if p, ok := providers[tool]; ok && p != x.c.Provider {
					severalProviders[tool] = true
				}
				providers[tool] = x.c.Provider
			}
		}
	}
	out := map[string]string{}
	for tool, key := range keys {
		if !several[tool] {
			sum := sha256.Sum256([]byte(key))
			out[tool] = hex.EncodeToString(sum[:8])
		}
	}
	for tool := range severalProviders {
		delete(providers, tool)
	}
	return out, providers
}

// toolAccountsMap groups non-excluded machine accounts with stable identifiers
// by the tool names they serve.
func (c *Connector) toolAccountsMap(accounts []machineAccount) map[string][]resolvedToolAccount {
	out := map[string][]resolvedToolAccount{}
	for _, x := range accounts {
		key := c.AccountKey(x.f, x.c)
		if key == "" || c.accountState(x.f, x.c) == "excluded" {
			continue
		}
		for _, tool := range x.c.Tools {
			out[tool] = append(out[tool], resolvedToolAccount{
				provider: x.f,
				account:  x.c,
				key:      key,
			})
		}
	}
	return out
}

// mergeCatalogModels merges per-account model lists into a single deduplicated
// installation catalog capped at contract.MaxModels.
func mergeCatalogModels(lists [][]contract.CatalogModel) []contract.CatalogModel {
	var out []contract.CatalogModel
	seen := map[string]bool{}
	for _, l := range lists {
		for _, m := range l {
			if m.ID == "" || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			out = append(out, m)
			if len(out) >= contract.MaxModels {
				return out
			}
		}
	}
	return out
}

func applyLocalAccountStatus(entry *InstallationAccountPayload, st *contract.LocalAccountStatus) {
	if st == nil {
		return
	}
	entry.Available = ptrBool(st.Available)
	if st.Status != "" {
		entry.Status = st.Status
	}
	if st.Warm != nil {
		w := *st.Warm
		entry.Warm = &w
	}
	if st.MaxSlots != nil && *st.MaxSlots > 0 {
		mx := *st.MaxSlots
		entry.MaxSlots = &mx
	}
	if st.AvailableSlots != nil && *st.AvailableSlots >= 0 {
		av := *st.AvailableSlots
		entry.AvailableSlots = &av
	}
}

func buildInstallationAccountEntry(ra resolvedToolAccount, multiCat contract.MultiAccountCatalog, hasMultiCat, singleAccount bool, fallbackModels []contract.CatalogModel) (InstallationAccountPayload, []contract.CatalogModel) {
	prov := cmp.Or(strings.TrimSpace(ra.account.Provider), strings.TrimSpace(ra.provider.Name()))
	accType := cmp.Or(strings.TrimSpace(ra.account.Type), "subscription")
	entry := InstallationAccountPayload{
		Provider:     prov,
		AccountKey:   ra.key,
		AccountLabel: ra.account.Label,
		AccountType:  accType,
		BillingTier:  strings.TrimSpace(ra.account.BillingTier),
	}
	var accModels []contract.CatalogModel
	switch {
	case len(ra.account.Models) > 0:
		accModels = ra.account.Models
	case hasMultiCat:
		accModels = multiCat.CatalogModelsFor(prov)
	case singleAccount && len(fallbackModels) > 0:
		accModels = fallbackModels
	}
	if len(accModels) > 0 {
		entry.Models = modelsView(accModels)
	}
	applyLocalAccountStatus(&entry, ra.account.LocalStatus)
	return entry, accModels
}

// buildInstallationAccounts builds the `accounts[]` payload expected by
// PUT /api/v3/connector/installations (#462), including per-account model
// catalogs and local capacity/readiness metadata.
func buildInstallationAccounts(tool contract.Tool, toolAccounts []resolvedToolAccount, fallbackModels []contract.CatalogModel) ([]InstallationAccountPayload, [][]contract.CatalogModel) {
	if len(toolAccounts) == 0 {
		return nil, nil
	}
	multiCat, hasMultiCat := tool.(contract.MultiAccountCatalog)
	out := make([]InstallationAccountPayload, 0, len(toolAccounts))
	perAccountModels := make([][]contract.CatalogModel, 0, len(toolAccounts))
	single := len(toolAccounts) == 1
	for _, ra := range toolAccounts {
		entry, accModels := buildInstallationAccountEntry(ra, multiCat, hasMultiCat, single, fallbackModels)
		if len(accModels) > 0 {
			perAccountModels = append(perAccountModels, accModels)
		}
		out = append(out, entry)
	}
	return out, perAccountModels
}

func (c *Connector) buildDeclarationInstallation(name string, excluded bool, subscriptions, providers map[string]string, accountsByTool map[string][]resolvedToolAccount) DeclarationInstallation {
	c.mu.Lock()
	i := c.installations[name]
	currentState := c.states[name]
	dep := c.repos[name].detail
	c.mu.Unlock()
	oc := c.toolConf(name)
	var ver *string
	if i != nil {
		ver = textOrNonePtr(i.Version)
	}
	p, a, mk := ToOrderedDeclarationWithKinds(c.InstallationCapabilities(name))
	depL := []DeclarationRepo{}
	modelList := []any{}
	staleList := []StaleDeclarationEntry{}
	gapList := []DeclarationGap{}
	var accountsList []InstallationAccountPayload
	var mcp *apiv3.InstallationMCP
	var consent *apiv3.LaunchConsent
	if !excluded {
		consent = c.installationConsent(name)
		for k, l := range dep {
			if k >= 500 {
				break
			}
			depL = append(depL, DeclarationRepo{Name: l.Name, Path: l.Path, Source: l.Source, ToApprove: l.ToApprove})
		}
		t := c.tool(name)
		toolAccounts := accountsByTool[name]
		var fallbackCatalog []contract.CatalogModel
		if aware, ok := t.(contract.AccountProvider); ok {
			aware.WireAccountProvider(providers[name])
		}
		if _, isMulti := t.(contract.MultiAccountCatalog); isMulti && len(toolAccounts) > 0 {
			var perAcc [][]contract.CatalogModel
			accountsList, perAcc = buildInstallationAccounts(t, toolAccounts, nil)
			modelList = modelsView(mergeCatalogModels(perAcc))
		} else {
			if cat, ok := t.(contract.ModelCatalog); ok {
				fallbackCatalog = cat.CatalogModels()
				modelList = modelsView(fallbackCatalog)
			}
			if len(toolAccounts) > 0 {
				accountsList, _ = buildInstallationAccounts(t, toolAccounts, fallbackCatalog)
			}
		}
		mcp = installationMCP(t)
		staleList = staleViewOf(c.Stale(name))
		gapList = gapsView(t)
	}
	entry := DeclarationInstallation{
		Tool:         name,
		Version:      ver,
		State:        textOrNonePtr(currentState),
		Repositories: depL,
		Permission:   cmp.Or(oc.Permission, "bypassPermissions"),
		Models:       modelList,
		Stale:        staleList,
		Gaps:         gapList,
		Provider:     providers[name],
		Accounts:     accountsList,

		OrderedCapabilities: OrderedCapabilities{Present: p, Missing: a},
	}
	entry.MCP = mcp
	entry.ParallelAccounts = parallelAccountsDeclared(c.tool(name))
	entry.LaunchConsent = consent
	applyTestedRange(&entry, compatibilityView(c.tool(name), i))
	if mk != nil && mk.Len() > 0 {
		entry.MissingKinds = mk
	}
	if len(modelList) > 0 && len(contract.ConfModels(oc)) == 0 {
		entry.Subscription = subscriptions[name]
	}
	return entry
}

// parallelAccountsDeclared is the fact a tool declares about running several
// accounts at once. It is always sent, false for a tool that does not declare
// it, so the server never has to guess from a tool name.
func parallelAccountsDeclared(t contract.Tool) *bool {
	v := contract.ToolSupportsParallelAccounts(t)
	return &v
}

// DeclarationBody follows `corps_declaration`.
func (c *Connector) DeclarationBody() *DeclarationBodyPayload {
	inst := []DeclarationInstallation{}
	c.mu.Lock()
	var excludedList []string
	for _, o := range c.Tools {
		if c.states[o.Name()] == "excluded" && c.installations[o.Name()] != nil {
			excludedList = append(excludedList, o.Name())
		}
	}
	names := append(c.servedLocked(), excludedList...)
	c.mu.Unlock()
	allAccounts := c.accounts()
	subscriptions, providers := c.toolSubscriptionDataFrom(allAccounts)
	accountsByTool := c.toolAccountsMap(allAccounts)
	for _, name := range names {
		inst = append(inst, c.buildDeclarationInstallation(name, contract.Contains(excludedList, name), subscriptions, providers, accountsByTool))
	}
	mp, ma, mk := c.machineDeclaration()
	roots := []string{}
	if r := c.Rules(); r != nil {
		roots = append(roots, r.Roots...)
	}
	return &DeclarationBodyPayload{
		Contract:      contract.CONTRACT,
		Connector:     DeclarationConnectorInfo{Version: version.Version, Fingerprint: c.Fingerprint},
		Machine:       machineDecl(mp, ma, mk),
		Roots:         roots,
		Inventory:     c.Inventory(),
		Installations: inst,
		System:        machine.SystemView(c.Machine.System()),

		LocalAllowedGlobalMCPs: c.localAllowedGlobalMCPs(),
	}
}

// localAllowedGlobalMCPs reads config.json's `allowed_global_mcps` for the
// declaration: nil when the key is absent, otherwise a (possibly empty) list
// of the names Odea accepts. A name Odea would refuse is left out here and
// stays allowed locally.
func (c *Connector) localAllowedGlobalMCPs() *[]string {
	list := mcpconf.ReadAllowedGlobals(c.Conf.GlobalMCPs())
	if list == nil {
		return nil
	}
	declared := make([]string, 0, len(list))
	for _, name := range list {
		if trimmed, problem := apiv3.ValidateGlobalMCPName(name); problem == apiv3.GlobalMCPNameValid {
			declared = append(declared, trimmed)
		}
	}
	return &declared
}

func allInstallationsHaveTool(insts []apiv3.Installation) bool {
	for _, inst := range insts {
		if inst.Tool == "" {
			return false
		}
	}
	return true
}

type rawDeclaredInstallation struct {
	Tool         json.RawMessage   `json:"tool"`
	Version      json.RawMessage   `json:"version"`
	State        json.RawMessage   `json:"state"`
	Repositories []json.RawMessage `json:"repositories"`
}

type rawDeclaredInstallationsResponse struct {
	Installations []rawDeclaredInstallation `json:"installations"`
	Ignored       []json.RawMessage         `json:"ignored"`
}

func hasLegacyDeclarationExtras(raw []byte) bool {
	var probe struct {
		Ignored       json.RawMessage `json:"ignored"`
		Installations []struct {
			State        json.RawMessage `json:"state"`
			Repositories json.RawMessage `json:"repositories"`
		} `json:"installations"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return false
	}
	if len(rawTrimmed(probe.Ignored)) > 0 {
		return true
	}
	for _, inst := range probe.Installations {
		if len(rawTrimmed(inst.State)) > 0 || len(rawTrimmed(inst.Repositories)) > 0 {
			return true
		}
	}
	return false
}

func decodeDeclaredInstallations(raw []byte, rep any) (lines, ignored []string) {
	payload := marshalRawFallback(raw, rep)
	if len(payload) == 0 {
		return nil, nil
	}
	var resp apiv3.ConnectorInstallationsResponse
	if json.Unmarshal(payload, &resp) == nil && allInstallationsHaveTool(resp.Installations) && !hasLegacyDeclarationExtras(payload) {
		for _, inst := range resp.Installations {
			ver := "None"
			if inst.Version != nil {
				ver = *inst.Version
			}
			lines = append(lines, fmt.Sprintf("%s %s (None, 0 repo(s))", inst.Tool, ver))
		}
		return lines, nil
	}
	var fallback rawDeclaredInstallationsResponse
	if json.Unmarshal(payload, &fallback) != nil {
		return nil, nil
	}
	for _, inst := range fallback.Installations {
		lines = append(lines, fmt.Sprintf("%s %s (%s, %d repo(s))",
			rawStr(inst.Tool), rawStr(inst.Version), rawStr(inst.State), len(inst.Repositories)))
	}
	for _, ig := range fallback.Ignored {
		ignored = append(ignored, rawStr(ig))
	}
	return lines, ignored
}

// Declare follows `declarer`.
func (c *Connector) Declare() error {
	body := c.DeclarationBody()
	raw, r, err := c.callRaw("PUT", "/api/v3/connector/installations", body)
	if err != nil {
		return err
	}
	c.noteDeclaredConsents(body)
	l, ignored := decodeDeclaredInstallations(raw, r)
	if len(l) == 0 {
		c.Journal("declare: no tool")
	} else {
		c.Journal("declare: " + strings.Join(l, ", "))
	}
	for _, x := range ignored {
		c.Journal("declaration: field ignored by Odea: " + x)
	}
	return nil
}

// sortList: the keys of a declaration, sorted (`sorted(presentes)`).
func sortList(o *OrderedMap[PresentCapability]) []string {
	k := o.Keys()
	sort.Strings(k)
	if k == nil {
		return []string{}
	}
	return k
}

// ToOrderedDeclaration: like contract.ToDeclaration, as ordered objects in
// the order of the vocabulary (the order of the methods of the Python
// interface): `{"present": {...}, "missing": {...}}`.
func ToOrderedDeclaration(states map[string]contract.State) (present *OrderedMap[PresentCapability], missing *OrderedMap[string]) {
	present, missing, _ = ToOrderedDeclarationWithKinds(states)
	return present, missing
}

// ToOrderedDeclarationWithKinds returns ordered present, missing, and
// missing_kinds objects in vocabulary order.
func ToOrderedDeclarationWithKinds(states map[string]contract.State) (present *OrderedMap[PresentCapability], missing, missingKinds *OrderedMap[string]) {
	present = NewOrderedMap[PresentCapability]()
	missing = NewOrderedMap[string]()
	missingKinds = NewOrderedMap[string]()
	d := contract.ToDeclaration(states)
	for _, c := range contract.Vocabulary {
		if v, ok := d.Present[c.ID]; ok {
			entry := PresentCapability{
				Via:         v.Via,
				Reliability: v.Reliability,
				Precision:   v.Precision,
			}
			// the sub-capabilities, in the entry itself.
			if len(v.Modes) > 0 {
				entry.Modes = append([]string(nil), v.Modes...)
			}
			present.Set(c.ID, entry)
		}
		if r, ok := d.Missing[c.ID]; ok {
			missing.Set(c.ID, r)
		}
		if k, ok := d.MissingKinds[c.ID]; ok {
			missingKinds.Set(c.ID, k)
		}
	}
	return present, missing, missingKinds
}

// launchedData follows `LaunchedSession.donnees`: the known fields only.
func launchedData(s *contract.LaunchedSession) LaunchedData {
	return LaunchedData{
		Job:        s.Job,
		Name:       s.Name,
		Via:        s.Via,
		SessionKey: s.SessionKey,
		PID:        s.PID,
		URL:        s.URL,
	}
}

// treeView: the JSON form of contract.Tree (Browse), empty fields omitted
// as in the former direct formatting as pyjson.Object.
func treeView(a *contract.Tree) TreeView {
	entries := make([]TreeEntryView, 0, len(a.Entries))
	for _, e := range a.Entries {
		entry := TreeEntryView{
			Name:       e.Name,
			Path:       e.Path,
			Repository: e.Repository,
		}
		if e.WithToApprove {
			v := e.ToApprove
			entry.ToApprove = &v
		}
		entries = append(entries, entry)
	}
	out := TreeView{
		Path:       textOrNonePtr(a.Path),
		Parent:     textOrNonePtr(a.Parent),
		Entries:    entries,
		Truncated:  a.Truncate,
		Repository: a.Repository,
	}
	if a.WithToApprove {
		v := a.ToApprove
		out.ToApprove = &v
	}
	return out
}

// gapsView: the deviations the tool's adapter declares
// (contract.ToolGaps), `[]` without them.
func gapsView(o contract.Tool) []DeclarationGap {
	out := []DeclarationGap{}
	if e, ok := o.(contract.ToolGaps); ok {
		for _, x := range e.Gaps() {
			out = append(out, DeclarationGap{
				Instruction: x.Instruction,
				Reading:     x.Reading,
				When:        x.When,
			})
		}
	}
	return out
}

// compatibilityView returns the wire-ready /api/v3/ compatibility payload for
// an installation, or nil when the tool is absent or declares no tested range.
func compatibilityView(o contract.Tool, inst *contract.Installation) *contract.Compatibility {
	if o == nil || inst == nil {
		return nil
	}
	comp := inst.Compatibility
	if comp.Status == "" {
		comp = contract.EvaluateCompatibility(o, inst.Version)
	}
	return comp.View()
}
