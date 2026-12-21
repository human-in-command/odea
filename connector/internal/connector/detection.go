// Detection: the tools installed on the machine (version), the repositories
// of each spawning tool (discovery under the confirmed roots), and the
// inventory presented to Odea.
package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

// InventoryTool describes a tool entry in InventoryView.
type InventoryTool struct {
	Tool          string  `json:"tool"`
	State         string  `json:"state"`
	Installed     bool    `json:"installed"`
	Version       *string `json:"version"`
	SourceVersion *string `json:"source_version"`
}

// InventoryRoot describes a candidate root entry in InventoryView.
type InventoryRoot struct {
	Path  string `json:"path"`
	State string `json:"state"`
}

// InventoryAccount describes a detected account entry in InventoryView.
type InventoryAccount struct {
	Provider         string `json:"provider"`
	Label            string `json:"label"`
	State            string `json:"state"`
	StableIdentifier bool   `json:"stable_identifier"`
}

// InventoryView is the typed inventory payload sent in declarations and local diagnostics.
type InventoryView struct {
	Tools        []InventoryTool    `json:"tools"`
	Roots        []InventoryRoot    `json:"roots"`
	ToolAccounts []InventoryAccount `json:"tool_accounts"`
}

// AgoraDetectionView is the typed diagnostic payload returned by DetectionWithAgora.
type AgoraDetectionView struct {
	Declaration *DeclarationBodyPayload `json:"declaration"`
	Sessions    []*ItemView             `json:"sessions"`
	Accounts    []AccountItem           `json:"accounts"`
}

// LocalInstallationView describes a tool installation in LocalDetectionView.
type LocalInstallationView struct {
	State         string                         `json:"state"`
	Binary        *string                        `json:"binary"`
	Version       *string                        `json:"version"`
	Compatibility *contract.Compatibility        `json:"compatibility"`
	Present       *OrderedMap[PresentCapability] `json:"present"`
	Missing       *OrderedMap[string]            `json:"missing"`
	Repositories  int                            `json:"repositories"`
	Stale         []StaleDeclarationEntry        `json:"stale"`
}

// LocalSessionView describes a locally detected session in LocalDetectionView.
type LocalSessionView struct {
	Tool    string              `json:"tool"`
	PID     int                 `json:"pid"`
	Version *string             `json:"version"`
	Present []string            `json:"present"`
	Missing *OrderedMap[string] `json:"missing"`
	Metrics *MetricsView        `json:"metrics"`
}

// LocalAccountView describes a detected account in LocalDetectionView.
type LocalAccountView struct {
	Provider   string              `json:"provider"`
	Label      string              `json:"label"`
	State      string              `json:"state"`
	Identifier *string             `json:"identifier"`
	Present    []string            `json:"present"`
	Missing    *OrderedMap[string] `json:"missing"`
}

// LocalDetectionView is the typed diagnostic payload returned by LocalDetection.
type LocalDetectionView struct {
	System         json.Marshaler                     `json:"system"`
	MachineAdapter string                             `json:"machine_adapter"`
	Machine        MachineDeclarationPayload          `json:"machine"`
	Inventory      *InventoryView                     `json:"inventory"`
	Installations  *OrderedMap[LocalInstallationView] `json:"installations"`
	Sessions       []LocalSessionView                 `json:"sessions"`
	Accounts       []LocalAccountView                 `json:"accounts"`
}

// ServedTools follows `servis`: installed (or confirmed), not excluded.
func (c *Connector) ServedTools() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.servedLocked()
}

func (c *Connector) servedLocked() []string {
	var out []string
	for _, o := range c.Tools {
		n := o.Name()
		if c.states[n] != "excluded" && (c.installations[n] != nil || c.states[n] == "confirmed") {
			out = append(out, n)
		}
	}
	return out
}

// Detect follows `detecter`: the installed tools and their version.
func (c *Connector) Detect() bool {
	newOnesList := map[string]*contract.Installation{}
	for _, o := range c.Tools {
		i, err := detectOn(o)
		if err != nil {
			c.Journal(fmt.Sprintf("detection of %s failed (%s)", o.Name(), err))
			i = nil
		}
		newOnesList[o.Name()] = i
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	change := len(newOnesList) != len(c.installations)
	for k, v := range newOnesList {
		a, ok := c.installations[k]
		if !ok || (a == nil) != (v == nil) || (a != nil && *a != *v) {
			change = true
		}
	}
	c.installations = newOnesList
	return change
}

func detectOn(o contract.Tool) (i *contract.Installation, err error) {
	defer func() {
		if r := recover(); r != nil {
			i, err = nil, fmt.Errorf("%T", r)
		}
	}()
	i, err = o.DetectInstallation()
	if err == nil && i != nil {
		i.Compatibility = contract.EvaluateCompatibility(o, i.Version)
	}
	return i, err
}

type machineAccount struct {
	f contract.Provider
	c contract.LocalAccount
}

// accounts follows `comptes`: each detected account (excluded ones included).
// An account whose provider does not give the identity (empty `Identifier`:
// ZCode vault without plan key, Claude without `oauthAccount`…) is not
// declared — Odea turned it into an account local to this machine, one more
// fake account (`zai:machine:<name>`). One log line, once as long as it
// lasts; the tool's sessions do not depend on it.
func (c *Connector) accounts() []machineAccount {
	var out []machineAccount
	for _, f := range c.Providers {
		l, err := f.MachineAccounts()
		if err != nil {
			c.Journal(fmt.Sprintf("accounts %s unreadable (%s)", f.Name(), err))
			continue
		}
		absent := ""
		for _, x := range l {
			if f.Identifier(x) == "" {
				absent = x.Label
				continue
			}
			out = append(out, machineAccount{f, x})
		}
		c.withoutIdentity(f.Name(), absent)
	}
	return out
}

// withoutIdentity: the log line of an account not declared for lack of identity
// (`libelle`; "": none), said once as long as it lasts.
func (c *Connector) withoutIdentity(provider, label string) {
	c.mu.Lock()
	if c.missingIdentities == nil {
		c.missingIdentities = map[string]bool{}
	}
	already := c.missingIdentities[provider]
	c.missingIdentities[provider] = label != ""
	c.mu.Unlock()
	if label != "" && !already && c.Journal != nil {
		c.Journal(fmt.Sprintf("%s accounts: identity for account %q unreadable, no account declared (tool sessions still work)", provider, label))
	}
}

// Inventory follows `inventaire`.
func (c *Connector) Inventory() *InventoryView {
	c.mu.Lock()
	toolList := []InventoryTool{}
	for _, o := range c.Tools {
		n := o.Name()
		inst := c.installations[n]
		currentState := c.states[n]
		if currentState == "" {
			currentState = "detected"
		}
		if inst == nil && currentState == "detected" {
			continue
		}
		var v, sv *string
		if inst != nil {
			v, sv = textOrNonePtr(inst.Version), textOrNonePtr(inst.SourceVersion)
		}
		toolList = append(toolList, InventoryTool{
			Tool:          n,
			State:         currentState,
			Installed:     inst != nil,
			Version:       v,
			SourceVersion: sv,
		})
	}
	roots := []InventoryRoot{}
	if c.rules != nil {
		for _, r := range c.rules.Candidates {
			roots = append(roots, InventoryRoot{Path: r, State: ChosenState(c.choices, "roots", r)})
		}
	}
	c.mu.Unlock()
	accountList := []InventoryAccount{}
	for _, x := range c.accounts() {
		accountList = append(accountList, InventoryAccount{
			Provider:         x.f.Name(),
			Label:            x.c.Label,
			State:            c.accountState(x.f, x.c),
			StableIdentifier: x.f.Identifier(x.c) != "",
		})
	}
	return &InventoryView{Tools: toolList, Roots: roots, ToolAccounts: accountList}
}

// InstallationCapabilities follows `capacites_installation`: combines live
// installation-scope capabilities with static session-scope capabilities so
// Odea knows what an installed adapter supports even with zero open sessions.
func (c *Connector) InstallationCapabilities(name string) map[string]contract.State {
	o := c.tool(name)
	c.mu.Lock()
	inst := c.installations[name]
	currentState := c.states[name]
	c.mu.Unlock()
	states := contract.CapabilitiesOf(o, contract.LevelTool, contract.ScopeInstallation, inst)
	for k, v := range contract.StaticCapabilitiesOf(o, contract.LevelTool, contract.ScopeSession) {
		if _, exists := states[k]; !exists {
			states[k] = v
		}
	}
	if y, ok := states[CapLaunch].(contract.Yes); ok && c.StarterSupported() && !y.HasMode(StarterMode) {
		y.Modes = append(append([]string(nil), y.Modes...), StarterMode)
		states[CapLaunch] = y
	}
	if currentState == "" {
		currentState = "detected"
	}
	if currentState == "excluded" {
		for k := range states {
			states[k] = contract.No{Reason: IsExcluded, Kind: apiv3.CapabilityUnavailable}
		}
		return states
	}
	if currentState != "confirmed" {
		for _, k := range Operations {
			if _, ok := states[k].(contract.Yes); ok {
				states[k] = contract.No{Reason: ToConfirm, Kind: apiv3.CapabilityUnavailable}
			}
		}
	}
	return states
}

func decodeSessionFolders(raw []byte, rep any) []string {
	payload := marshalRawFallback(raw, rep)
	if len(payload) == 0 {
		return nil
	}
	var resp apiv3.ConnectorFoldersResponse
	if json.Unmarshal(payload, &resp) == nil {
		if len(resp.Folders) == 0 {
			return nil
		}
		return resp.Folders
	}
	var rawResp struct {
		Folders []json.RawMessage `json:"folders"`
	}
	if json.Unmarshal(payload, &rawResp) != nil {
		return nil
	}
	var out []string
	for _, entry := range rawResp.Folders {
		if s, ok := rawString(entry); ok {
			out = append(out, s)
		}
	}
	return out
}

// sessionFolders follows `dossiers_sessions`: nil if unreadable.
func (c *Connector) sessionFolders() ([]string, bool) {
	r := c.Rules()
	if r == nil || !r.Sessions {
		return []string{}, true
	}
	raw, rep, err := c.callRaw("GET", "/api/v3/connector/folders", nil)
	if err != nil {
		c.Journal(fmt.Sprintf("discovery: session folders unreadable (%s)", agoraErrorName(err)))
		return nil, false
	}
	return decodeSessionFolders(raw, rep), true
}

func agoraErrorName(err error) string {
	var r *api.Refusal
	if errors.As(err, &r) {
		return "RefusAgora"
	}
	return "AgoraInjoignable"
}

// Reread follows `relire`: discovery, then the files of the old Odea; true
// if something changed.
func (c *Connector) Reread(withAgora bool) bool {
	sessions, readList := []string{}, true
	if withAgora {
		sessions, readList = c.sessionFolders()
	}
	rules := c.Rules()
	change := false
	var launchers []string
	for _, n := range c.ServedTools() {
		if _, ok := c.tool(n).(contract.Launches); ok {
			launchers = append(launchers, n)
		}
	}
	confirmedChoices := c.confirmedRepositoryChoices(rules)
	newList := map[string]repos{}
	for _, name := range launchers {
		var explicitList []machine.Pair
		dep := c.toolConf(name).Repositories
		for _, k := range slices.Sorted(maps.Keys(dep)) {
			explicitList = append(explicitList, machine.Pair{Name: k, Path: machine.Expand(dep[k])})
		}
		lines := machine.Discover(rules, sessions, explicitList, confirmedChoices, c.Journal)
		if rules != nil {
			var guard []machine.Row
			for _, l := range lines {
				if l.Source == "configuration" || OutsideRootsExcluded(l.Path, rules) {
					guard = append(guard, l)
				}
			}
			lines = guard
		}
		lines = c.withoutStarter(lines)
		var judge func(string) bool
		if j, ok := c.tool(name).(contract.ApprovalJudge); ok {
			judge = j.ApprovalJudge()
		}
		for i := range lines {
			lines[i].ToApprove = judge != nil && !judge(lines[i].Path)
		}
		c.mu.Lock()
		before, already := c.repos[name]
		c.mu.Unlock()
		if !already || !equalLines(before.detail, lines) {
			change = true
		}
		ch := map[string]string{}
		for _, l := range lines {
			ch[l.Name] = l.Path
		}
		newList[name] = repos{lines, ch}
	}
	c.mu.Lock()
	for k, v := range newList {
		c.repos[k] = v
	}
	c.discoveredAt = time.Now()
	if !readList {
		period := 0.0
		if c.rules != nil {
			period = c.rules.EveryS
		}
		c.discoveredAt = c.discoveredAt.Add(-time.Duration(math.Max(0, period-60) * float64(time.Second)))
	}
	var report []string
	for _, o := range c.Tools {
		d, ok := c.repos[o.Name()]
		if !ok {
			continue
		}
		n := 0
		for _, l := range d.detail {
			if l.ToApprove {
				n++
			}
		}
		report = append(report, fmt.Sprintf("%s %d repo(s) (%d to approve)", o.Name(), len(d.detail), n))
	}
	c.mu.Unlock()
	if len(report) == 0 {
		c.Journal("discovery: no served tool")
	} else {
		c.Journal("discovery: " + strings.Join(report, ", "))
	}
	// the files of the old Odea, at the same pace, on the repositories just
	// read again.
	if c.detectStale() {
		change = true
	}
	return change
}

func equalLines(a, b []machine.Row) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Installations: what each tool detected (nil: absent), after Detect.
func (c *Connector) Installations() map[string]*contract.Installation {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]*contract.Installation{}
	for k, v := range c.installations {
		out[k] = v
	}
	return out
}

// -- odea etat --detecter (extracted from loops.go) --

// DetectionWithAgora: what the connector WOULD declare, with the user's
// choices and the sessions read from Odea, by GETs only (no write): the
// body of `PUT /api/v3/connector/installations`, the elements of `PUT
// /api/v3/connector/sessions/metrics` and the accounts (quotas not read): a
// diagnostic, writing nothing.
func DetectionWithAgora(c *Connector) (*AgoraDetectionView, error) {
	if _, err := c.ReadConfig(); err != nil {
		return nil, err
	}
	c.Detect()
	c.Reread(true)
	sessions, err := c.ReadSessions()
	if err != nil {
		return nil, err
	}
	ctx := &turnContext{keptList: map[string]map[string]bool{}, registries: openRegistries(c.Tools, c.ServedTools())}
	elements := []*ItemView{}
	for _, s := range sessions {
		if el := c.Item(refOf(s), ctx); el != nil {
			elements = append(elements, el.View())
		}
	}
	accountList := c.AccountItems(false)
	if accountList == nil {
		accountList = []AccountItem{}
	}
	return &AgoraDetectionView{
		Declaration: c.DeclarationBody(),
		Sessions:    elements,
		Accounts:    accountList,
	}, nil
}

// -- --detect --

func (c *Connector) localInstallationViews() *OrderedMap[LocalInstallationView] {
	installations := NewOrderedMap[LocalInstallationView]()
	for _, name := range c.ServedTools() {
		c.mu.Lock()
		i := c.installations[name]
		currentState := c.states[name]
		n := len(c.repos[name].detail)
		c.mu.Unlock()
		var bin, ver *string
		var compat *contract.Compatibility
		if i != nil {
			bin, ver = textOrNonePtr(i.Binary), textOrNonePtr(i.Version)
			compat = compatibilityView(c.tool(name), i)
		}
		p, a := ToOrderedDeclaration(c.InstallationCapabilities(name))
		installations.Set(name, LocalInstallationView{
			State:         currentState,
			Binary:        bin,
			Version:       ver,
			Compatibility: compat,
			Present:       p,
			Missing:       a,
			Repositories:  n,
			Stale:         staleViewOf(c.Stale(name)),
		})
	}
	return installations
}

func (c *Connector) localSessionViews() []LocalSessionView {
	sessions := []LocalSessionView{}
	served := c.ServedTools()
	reg := openRegistries(c.Tools, served)
	for _, o := range c.Tools {
		if !contract.Contains(served, o.Name()) {
			continue
		}
		ls, ok := o.(contract.ListsSessions)
		if !ok {
			continue
		}
		many, err := ls.ListSessions()
		if err != nil {
			continue
		}
		for i := range many {
			s := &many[i]
			sid, pid := int64(-1), s.PID
			ref := contract.SessionRef{SessionID: &sid, SessionKey: s.Key, PID: &pid, AgentType: o.Name()}
			el := c.Item(ref, &turnContext{registries: reg, keptList: map[string]map[string]bool{}})
			sessions = append(sessions, LocalSessionView{
				Tool:    o.Name(),
				PID:     s.PID,
				Version: textOrNonePtr(el.Version),
				Present: sortList(el.Present),
				Missing: el.Missing,
				Metrics: el.Metrics.View(),
			})
		}
	}
	return sessions
}

func (c *Connector) localAccountViews() []LocalAccountView {
	accountList := []LocalAccountView{}
	for _, it := range c.AccountItems(false) {
		var ident string
		if it.Identifier != nil {
			ident = *it.Identifier
		}
		masked := Hide(ident)
		accountList = append(accountList, LocalAccountView{
			Provider:   it.Provider,
			Label:      it.Label,
			State:      it.State,
			Identifier: masked,
			Present:    sortList(it.Present),
			Missing:    it.Missing,
		})
	}
	return accountList
}

// LocalDetection follows `detection_locale`: what the connector knows of
// this machine, without Odea (so without the owner's choices: everything
// "to be confirmed").
func LocalDetection(c *Connector) *LocalDetectionView {
	c.Detect()
	c.Reread(false)
	mp, ma, mk := c.machineDeclaration()
	return &LocalDetectionView{
		System:         machine.SystemView(c.Machine.System()),
		MachineAdapter: c.Machine.Name(),
		Machine:        machineDecl(mp, ma, mk),
		Inventory:      c.Inventory(),
		Installations:  c.localInstallationViews(),
		Sessions:       c.localSessionViews(),
		Accounts:       c.localAccountViews(),
	}
}
