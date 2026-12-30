package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// reLevel: a reasoning level ("max", "high", "xhigh"…).
var reLevel = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// requestedReasoning: the reasoning level requested at spawn (parameter
// `reasoning`, set by Odea for a successor: that of the old one); "" —
// absent, null or malformed —: the tool's default. The tool validates it
// against what the model serves.
func requestedReasoning(reasoning string) string {
	v := strings.TrimSpace(reasoning)
	if !reLevel.MatchString(v) || strings.HasPrefix(v, "-") {
		return ""
	}
	return v
}

// requestedIsolation: the isolation requested at spawn (parameter
// `isolation`, set by Odea) — "worktree" or "" (none: the default, absent,
// null or malformed).
func requestedIsolation(isolation string) string {
	if strings.TrimSpace(isolation) == "worktree" {
		return "worktree"
	}
	return ""
}

// requestedPromptCacheTTL: the prompt cache duration requested at spawn
// ("5m" or "1h"), or "" for tool default.
func requestedPromptCacheTTL(ttl string) string {
	switch strings.ToLower(strings.TrimSpace(ttl)) {
	case "5m":
		return "5m"
	case "1h":
		return "1h"
	default:
		return ""
	}
}

// positiveInt: a number (thread, message) of the parameters; 0: absent,
// null or unreadable.
func positiveInt(n *int64) int64 {
	if n != nil && *n > 0 {
		return *n
	}
	return 0
}

// ignoredMode: the `mode` parameter of a spawn coming from a server from
// before modes were removed, for the log ("": absent, null or empty). It
// never goes to the tool.
func ignoredMode(mode json.RawMessage) string {
	if rawIsNull(mode) {
		return ""
	}
	if m, ok := rawString(mode); ok {
		if m = strings.TrimSpace(m); m != "" {
			return fmt.Sprintf("%q", contract.Truncate(m, 40))
		}
		return ""
	}
	return "unreadable"
}

func catalogModelForAccount(tool contract.Tool, provider, accountKey, accountType, model string) bool {
	if provider != "" {
		if accountCat, ok := tool.(contract.AccountModelCatalog); ok && (accountKey != "" || accountType != "") {
			for _, entry := range accountCat.CatalogModelsForAccount(provider, accountKey, accountType) {
				if entry.ID == model {
					return true
				}
			}
			return false
		}
	}
	return catalogModelFor(tool, provider, model)
}

// catalogModelFor checks whether model is in the tool's catalog, preferring
// MultiAccountCatalog when provider is set and falling back to ModelCatalog.
func catalogModelFor(o contract.Tool, provider, model string) bool {
	if provider != "" {
		if multi, ok := o.(contract.MultiAccountCatalog); ok {
			for _, m := range multi.CatalogModelsFor(provider) {
				if m.ID == model {
					return true
				}
			}
		}
	}
	return catalogModel(o, model)
}

// coldStartMarginFor returns the cold-start margin for a local launch when the
// target local account reports warm == false. Returns 0 for non-local accounts.
func (c *Connector) coldStartMarginFor(accountKey, provider, accountType string) time.Duration {
	if !strings.EqualFold(accountType, "local") {
		return 0
	}
	for _, x := range c.accounts() {
		if !strings.EqualFold(x.c.Type, "local") {
			continue
		}
		key := c.AccountKey(x.f, x.c)
		if accountKey != "" && key != accountKey {
			continue
		}
		if accountKey == "" && provider != "" && !strings.EqualFold(x.c.Provider, provider) {
			continue
		}
		if x.c.ColdStartMargin > 0 {
			return x.c.ColdStartMargin
		}
		if x.c.LocalStatus != nil && x.c.LocalStatus.Warm != nil && !*x.c.LocalStatus.Warm {
			return 60 * time.Second
		}
	}
	return 0
}

// catalogModel: is the model in the catalogue the tool declares now? A
// tool without a catalogue accepts no choice — Odea already knows it (it
// refuses at the request), the connector holds the same edge. A model absent
// from the list is not refused: the list of one machine is not the whole
// subscription's.
func catalogModel(o contract.Tool, model string) bool {
	cat, ok := o.(contract.ModelCatalog)
	if !ok {
		return false
	}
	for _, m := range cat.CatalogModels() {
		if m.ID == model {
			return true
		}
	}
	return false
}

func decodeTypedConnectorActions(raw []byte) (cfgVersion configVersion, hasCfgVersion bool, servedVersion string, actions []decodedAction, ok bool) {
	if len(raw) == 0 {
		return configVersion{}, false, "", nil, false
	}
	var resp apiv3.ConnectorActionsResponse
	if json.Unmarshal(raw, &resp) != nil {
		return configVersion{}, false, "", nil, false
	}
	for _, a := range resp.Actions {
		if a.ID <= 0 {
			return configVersion{}, false, "", nil, false
		}
	}
	if resp.Configuration != nil && *resp.Configuration != "" {
		cfgVersion = configVersionFromString(*resp.Configuration)
		hasCfgVersion = true
	}
	if resp.ServedVersion != nil {
		servedVersion = *resp.ServedVersion
	}
	actions = make([]decodedAction, len(resp.Actions))
	for i := range resp.Actions {
		act := resp.Actions[i]
		actions[i] = decodedAction{
			idStr:  strconv.FormatInt(act.ID, 10),
			idNum:  act.ID,
			hasID:  act.ID > 0,
			typ:    act.Type,
			params: act.Parameters,
		}
	}
	return cfgVersion, hasCfgVersion, servedVersion, actions, true
}

type rawConnectorAction struct {
	ID         json.RawMessage `json:"id"`
	Type       json.RawMessage `json:"type"`
	Parameters json.RawMessage `json:"parameters"`
}

type rawConnectorActionsResponse struct {
	Actions       []rawConnectorAction `json:"actions"`
	Configuration json.RawMessage      `json:"configuration"`
	ServedVersion json.RawMessage      `json:"served_version"`
}

func decodeConnectorActionsResponse(raw []byte) (cfgVersion configVersion, hasCfgVersion bool, servedVersion string, actions []decodedAction) {
	payload := raw
	if cfg, hasCfg, served, acts, ok := decodeTypedConnectorActions(payload); ok {
		return cfg, hasCfg, served, acts
	}
	if len(payload) == 0 {
		return configVersion{}, false, "", nil
	}
	var resp rawConnectorActionsResponse
	if json.Unmarshal(payload, &resp) != nil {
		return configVersion{}, false, "", nil
	}
	if rawTruthy(resp.Configuration) {
		cfgVersion = newConfigVersion(resp.Configuration)
		hasCfgVersion = true
	}
	if !rawIsNull(resp.ServedVersion) {
		servedVersion = rawStr(resp.ServedVersion)
	}
	for _, a := range resp.Actions {
		idNum, hasID := rawInt64(a.ID)
		actions = append(actions, decodedAction{
			idStr:  rawStr(a.ID),
			idNum:  idNum,
			hasID:  hasID,
			typ:    rawStr(a.Type),
			params: a.Parameters,
		})
	}
	return cfgVersion, hasCfgVersion, servedVersion, actions
}

func decodeConnectorActionResultResponse(raw []byte) (apiv3.ConnectorActionResultResponse, bool) {
	if len(raw) == 0 {
		return apiv3.ConnectorActionResultResponse{}, false
	}
	var resp apiv3.ConnectorActionResultResponse
	if json.Unmarshal(raw, &resp) != nil || resp.Action.ID <= 0 {
		return apiv3.ConnectorActionResultResponse{}, false
	}
	return resp, true
}

func runOnDecoded(c *Connector, d decodedAction) (res *ActionResult) {
	defer func() {
		if r := recover(); r != nil {
			res = result("failed", fmt.Sprintf("%T", r))
		}
	}()
	r, err := c.runDecodedAction(d)
	if err != nil {
		return result("failed", fmt.Sprintf("%T", err))
	}
	return r
}

func (c *Connector) handleDecodedAction(action decodedAction) {
	switch action.typ {
	case CapToolUpdate:
		go c.performAction(action)
	case CapLaunch:
		c.handleLaunch(action)
	default:
		c.performAction(action)
	}
}

func (c *Connector) handleLaunch(action decodedAction) {
	_, values := apiv3.DecodeActionParameters[apiv3.ConsentParameters](action.params)
	name, _ := rawString(values["tool"])
	if name == "" {
		c.performAction(action)
		return
	}
	perform := func(release func()) {
		defer release()
		c.launchMu.Lock()
		defer c.launchMu.Unlock()
		c.performAction(action)
	}
	if release, ok := c.holds.tryUse(name); ok {
		perform(release)
		return
	}
	go func() { perform(c.holds.use(name)) }()
}

// handleAction: a taken action (Loop, GET /api/v3/connector/actions) → its
// report, ALWAYS (once the action is taken by this connector, only it can
// report it — abandoning it on the way would leave it `en_cours` until the
// server sweeper, for no reason if Odea becomes reachable again).
// runOnDecoded already recovers a panic during the execution of the tool;
// here, besides:
//   - an unexpected panic during the handling around it (log, access to the result) is recovered too, and reported as "échoué" rather than silencing the connector without a response;
//   - the POST of the result is replayed (reportAction) as long as a passing Odea breakdown prevents it (not on a permanent refusal: see reportAction).
//
// It does not cover one measured cause (connector never warned: the old
// connector stopped, the server's long poll took the action for an already
// dead connection; cause and fix on the server side).
func (c *Connector) performAction(d decodedAction) {
	id, _, _, typ, _ := d.fields()
	defer c.finishAction(id)
	defer func() {
		if r := recover(); r != nil {
			c.Journal(fmt.Sprintf("action %s: recovered panic (%T)", id, r))
			c.reportAction(id, result("failed", fmt.Sprintf("connector panic (%T)", r)))
		}
	}()
	c.Journal(fmt.Sprintf("action %s %s", id, typ))
	res := runOnDecoded(c, d)
	c.Journal(fmt.Sprintf("action %s : %s %s", id, res.Status, journalDetail(res)))
	c.settleAction(id, res)
	c.reportAction(id, res)
	c.WakeSessions(true)
}

// journalDetail: the detail of a result, for the log; a failure in a few
// words.
func journalDetail(res *ActionResult) string {
	if res == nil {
		return ""
	}
	detail := ""
	if res.Detail != nil {
		detail = anyStr(res.Detail)
	}
	if res.Status == "failed" && detail != "" {
		return contract.JournalCause(detail)
	}
	return detail
}

// reportAction: POST /api/v3/connector/actions/{id}/result, replayed with an
// increasing back-off (like Loop) until it succeeds — the action is ours
// alone as long as it is `en_cours`; abandoning it at the first network
// failure would leave it en_cours forever.
func (c *Connector) reportAction(id string, res *ActionResult) {
	pause := time.Second
	start := time.Now()
	for {
		raw, err := c.callRaw("POST", "/api/v3/connector/actions/"+id+"/result", res)
		if err == nil {
			_, _ = decodeConnectorActionResultResponse(raw)
			return
		}
		// A 4xx refusal from Odea is permanent (for example the action has
		// already been expired by the server sweeper — "already_closed_request").
		// Replaying it would change nothing: give up at once.
		var r *api.Refusal
		if errors.As(err, &r) && r.Code >= 400 && r.Code < 500 {
			c.Journal(fmt.Sprintf("action %s: report refused (%v); giving up, no retry", id, err))
			return
		}
		if time.Since(start) >= maxReportS {
			c.Journal(fmt.Sprintf("action %s: report still failing after %s (%v); giving up — server sweeper will recover it",
				id, maxReportS, err))
			return
		}
		c.Journal(fmt.Sprintf("action %s: report failed (%v); retrying in %.0f s", id, err, pause.Seconds()))
		time.Sleep(pause)
		pause = min(pause*2, 60*time.Second)
	}
}

// textOf: an optional parameter, "" when absent.
func textOf(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
