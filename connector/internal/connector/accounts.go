// Accounts (PUT /api/v3/connector/tool-accounts): the accounts the providers detect on the
// machine, their stable key, their quotas and their push to Odea.
package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// AccountQuotaWindow is a measured quota window in an AccountItem payload.
type AccountQuotaWindow struct {
	Scope  string `json:"scope"`
	Window string `json:"window"`
	// Utilization: null when the share used is unknown.
	Utilization *float64 `json:"utilization"`
	ResetsAt    *string  `json:"resets_at"`
	StartsAt    *string  `json:"starts_at,omitempty"`
	Used        *float64 `json:"used,omitempty"`
	Limit       *float64 `json:"limit,omitempty"`
}

// AccountMissingCodes says by code why an account capability is missing.
type AccountMissingCodes = apiv3.DeclaredMissingCodes

// AccountItem is the typed payload for an account in PUT /api/v3/connector/tool-accounts.
type AccountItem struct {
	Provider      string   `json:"provider"`
	ProviderLabel string   `json:"provider_label"`
	Label         string   `json:"label"`
	Type          string   `json:"type"`
	Tools         []string `json:"tools"`
	Identifier    *string  `json:"identifier"`
	State         string   `json:"state"`
	Contract      int      `json:"contract"`
	OrderedCapabilities
	BillingTier  string               `json:"billing_tier,omitempty"`
	Deferred     bool                 `json:"deferred,omitempty"`
	Request      bool                 `json:"request,omitempty"`
	Quotas       []AccountQuotaWindow `json:"quotas"`
	Plan         *string              `json:"plan"`
	Error        *string              `json:"error"`
	ErrorCode    *string              `json:"error_code"`
	MissingCodes *AccountMissingCodes `json:"missing_codes,omitempty"`
	Reliability  string               `json:"reliability,omitempty"`
	EntrustsKey  bool                 `json:"entrusts_key,omitempty"`
}

type putToolAccountsBody struct {
	ToolAccounts []AccountItem `json:"tool_accounts"`
}

// AccountKey: the stable identifier of the account at its provider; "" if it
// does not give it. No more local key `<f>:machine:<machine>` — an account
// whose identity is not read is not declared (`comptes`).
func (c *Connector) AccountKey(f contract.Provider, cpt contract.LocalAccount) string {
	return f.Identifier(cpt)
}

func (c *Connector) accountState(f contract.Provider, cpt contract.LocalAccount) string {
	key := c.AccountKey(f, cpt)
	c.mu.Lock()
	defer c.mu.Unlock()
	if key == "" {
		return "detected"
	}
	return ChosenState(c.choices, "tool_accounts", key)
}

// AccountItems follows `items_comptes`: the machine's accounts, except
// excluded ones.
func (c *Connector) AccountItems(read bool) []AccountItem {
	items, _, _ := c.itemsAndKeys(read, false)
	return items
}

// postpone: did Odea say to wait before reading this account again?
func (c *Connector) postpone(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.nextOnes[key]
	return ok && now.Before(t)
}

// noteNext: the time returned by Odea for this account; absent or
// unreadable: nothing holds back the next reading.
func (c *Connector) noteNext(key string, next *string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.nextOnes == nil {
		c.nextOnes = map[string]time.Time{}
	}
	if next != nil && *next != "" {
		if t, err := time.Parse(time.RFC3339Nano, *next); err == nil {
			c.nextOnes[key] = t
			return
		}
	}
	delete(c.nextOnes, key)
}

// accountsWait: until the nearest next allowed reading, if it falls before
// the normal pace (QuotasS); otherwise QuotasS.
func (c *Connector) accountsWait(now time.Time) time.Duration {
	d := time.Duration(c.QuotasS * float64(time.Second))
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range c.nextOnes {
		if r := t.Sub(now); r > 0 && r < d {
			d = r
		}
	}
	return d
}

// itemsAndKeys: the pushed items and, in the same order, the key of each
// account (Odea's response follows this order). `sonde`: no account is
// read, all are pushed `differe`; the response says when to read again. In
// the probe, an account this machine would read (its time has passed) is
// pushed `demande`: Odea only gives the slot to one machine at a time;
// `demandes` counts them.
func (c *Connector) itemsAndKeys(read, probe bool) (out []AccountItem, keys []string, requests int) {
	for _, x := range c.accounts() {
		currentState := c.accountState(x.f, x.c)
		if currentState == "excluded" {
			continue
		}
		key := c.AccountKey(x.f, x.c)
		if strings.EqualFold(strings.TrimSpace(x.c.Type), string(apiv3.ToolAccountTypeAPI)) && key == "" {
			if !probe && c.Journal != nil {
				reason := "missing account identifier"
				if reader, ok := x.f.(contract.ReadsQuotas); ok {
					if cond := strings.TrimSpace(reader.ReadQuotasCondition(x.c)); cond != "" {
						reason = contract.Truncate(cond, 200)
					}
				}
				c.Journal(fmt.Sprintf("%s api account skipped (%s)", x.f.Name(), reason))
			}
			continue
		}
		states := contract.CapabilitiesOf(x.f, contract.LevelProvider, contract.ScopeAccount, x.c)
		p, a := ToOrderedDeclaration(states)
		item := AccountItem{
			Provider:      x.f.Name(),
			ProviderLabel: x.f.Label(),
			Label:         x.c.Label,
			Type:          x.c.Type,
			Tools:         x.c.ServingTools(c.Tools),
			Identifier:    textOrNonePtr(x.f.Identifier(x.c)),
			State:         currentState,
			Contract:      contract.CONTRACT,

			OrderedCapabilities: OrderedCapabilities{Present: p, Missing: a},
			BillingTier:         resolveBillingTier(x.c, false),
			Quotas:              []AccountQuotaWindow{},
		}
		item.EntrustsKey = entrustsKey(x.f, x.c, key)
		populateAccountItemQuotas(c, x, key, states, read, probe, &item, &requests)
		out = append(out, item)
		keys = append(keys, key)
	}
	return c.appendManagedItems(out, keys, requests, read, probe)
}

func populateAccountItemQuotas(c *Connector, x machineAccount, key string, states map[string]contract.State, read, probe bool, item *AccountItem, requests *int) {
	q := states[CapQuota]
	if n, ok := q.(contract.No); ok {
		errTxt := contract.Truncate(n.Reason, 300)
		code := apiv3.NormalizeQuotaReadCode(string(n.Code))
		if code == "" {
			code = apiv3.QuotaReadUnmeasured
		}
		codeStr := string(code)
		item.Error = &errTxt
		item.ErrorCode = &codeStr
		item.MissingCodes = &AccountMissingCodes{Quota: codeStr}
		return
	}
	if _, ok := q.(contract.Yes); !ok {
		errTxt := "quotas unreadable"
		codeStr := string(apiv3.QuotaReadUnmeasured)
		item.Error = &errTxt
		item.ErrorCode = &codeStr
		return
	}
	if read && (probe || key != "" && c.postpone(key, time.Now())) {
		// another machine (or this one) read it less than 15 min ago (30
		// for Anthropic), or a 429 makes all machines wait.
		item.Deferred = true
		if probe && key != "" && !c.postpone(key, time.Now()) {
			item.Request = true
			*requests++
		}
		return
	}
	if !read {
		return
	}
	readRes, err := readQuotas(x.f, x.c)
	var e *contract.Failure
	switch {
	case errors.As(err, &e):
		errTxt := contract.Truncate(e.Reason, 300)
		code := apiv3.NormalizeQuotaReadCode(string(e.Code))
		if code == "" {
			code = apiv3.QuotaReadReadFailed
		}
		codeStr := string(code)
		item.Error = &errTxt
		item.ErrorCode = &codeStr
	case err != nil:
		errTxt := "unreadable (" + err.Error() + ")"
		codeStr := string(apiv3.QuotaReadReadFailed)
		item.Error = &errTxt
		item.ErrorCode = &codeStr
	default:
		fen := make([]AccountQuotaWindow, 0, len(readRes.Windows))
		for _, f := range readRes.Windows {
			fen = append(fen, accountQuotaWindow(f))
		}
		item.Quotas = fen
		item.Plan = textOrNonePtr(readRes.Plan)
		if tier := resolveBillingTier(x.c, readRes.FreeTier); tier != "" {
			item.BillingTier = tier
		}
		if readRes.Reliability != "" {
			item.Reliability = readRes.Reliability
		}
	}
}

// accountQuotaWindow (pure): the wire form of a window; an unknown share is
// sent as null, never as 0.
func accountQuotaWindow(f contract.Window) AccountQuotaWindow {
	out := AccountQuotaWindow{
		Scope:    f.Scope,
		Window:   f.Window,
		ResetsAt: textOrNonePtr(f.ResetAt),
		StartsAt: textOrNonePtr(f.StartsAt),
		Used:     f.Used,
		Limit:    f.Limit,
	}
	if !f.ShareUnknown {
		out.Utilization = &f.Utilization
	}
	return out
}

// resolveBillingTier determines the wire billing_tier ("local", "free", "paid")
// from an account's explicit tier, its type, or the free tier its provider
// reports. Returns "" when unclassified so the server keeps its default or any
// owner-assigned tier.
func resolveBillingTier(acc contract.LocalAccount, freeTier bool) string {
	switch strings.ToLower(strings.TrimSpace(acc.BillingTier)) {
	case "local":
		return "local"
	case "free":
		return "free"
	case "paid":
		return "paid"
	}
	if strings.ToLower(strings.TrimSpace(acc.Type)) == "local" {
		return "local"
	}
	if freeTier {
		return "free"
	}
	return ""
}

func readQuotas(f contract.Provider, cpt contract.LocalAccount) (q *contract.Quotas, err error) {
	defer func() {
		if r := recover(); r != nil {
			q, err = nil, fmt.Errorf("%T", r)
		}
	}()
	q, err = f.(contract.ReadsQuotas).ReadQuotas(cpt)
	if err != nil {
		var e *contract.Failure
		if !errors.As(err, &e) {
			return nil, fmt.Errorf("%T", err)
		}
	}
	return q, err
}

// PushAccounts follows `pousser_comptes`: ALL the accounts read on the
// machine. Before reading an account whose time has passed, the machine asks
// first (a probe: the same push without reading anything); it only reads the
// accounts whose slot Odea gives it. Before, Odea returned the same time
// to all machines and each one read at that time (observed: two machines,
// two 429 within 11 s). At startup, the machine knows nothing: everything is
// asked (it used to read right away, despite the shared back-off).
func (c *Connector) PushAccounts() error {
	items, keys, requests := c.itemsAndKeys(true, true)
	if requests > 0 {
		if err := c.sendAccounts(items, keys, true); err != nil {
			return err
		}
	}
	items, keys, _ = c.itemsAndKeys(true, false)
	return c.sendAccounts(items, keys, false)
}

type rawToolAccountSaved struct {
	Provider   json.RawMessage   `json:"provider"`
	Quotas     []json.RawMessage `json:"quotas"`
	NextReadAt json.RawMessage   `json:"next_read_at"`
	Ignored    json.RawMessage   `json:"ignored"`
	Error      json.RawMessage   `json:"error"`
}

type rawPutToolAccountsResponse struct {
	ToolAccounts []rawToolAccountSaved `json:"tool_accounts"`
}

func hasLegacyAccountIgnored(raw []byte) bool {
	var resp rawPutToolAccountsResponse
	if json.Unmarshal(raw, &resp) != nil {
		return false
	}
	for _, acc := range resp.ToolAccounts {
		if len(rawTrimmed(acc.Ignored)) > 0 {
			return true
		}
	}
	return false
}

func decodePutToolAccounts(raw []byte) ([]apiv3.ToolAccountSaved, bool) {
	payload := raw
	if len(payload) == 0 || hasLegacyAccountIgnored(payload) {
		return nil, false
	}
	var resp apiv3.PutToolAccountsResponse
	if json.Unmarshal(payload, &resp) != nil {
		return nil, false
	}
	for _, acc := range resp.ToolAccounts {
		if acc.Provider == "" {
			return nil, false
		}
	}
	return resp.ToolAccounts, true
}

func (c *Connector) logAccountsSummary(b []string) {
	if len(b) == 0 {
		c.Journal("accounts: none")
	} else {
		c.Journal("accounts: " + strings.Join(b, ", "))
	}
}

// sendAccounts: the push and the reading of the response; a probe writes
// nothing to the log (the push that reads follows at once).
func (c *Connector) sendAccounts(items []AccountItem, keys []string, probe bool) error {
	raw, err := c.callRaw("PUT", "/api/v3/connector/tool-accounts", putToolAccountsBody{ToolAccounts: items})
	if err != nil {
		return err
	}
	if typed, ok := decodePutToolAccounts(raw); ok {
		if len(typed) == len(keys) {
			// when to read each account again (an older Odea: nothing).
			for i, acc := range typed {
				if keys[i] != "" {
					c.noteNext(keys[i], acc.NextReadAt)
				}
			}
		}
		if probe {
			return nil
		}
		if len(typed) > 0 {
			var b []string
			for i, acc := range typed {
				switch {
				case i < len(items) && items[i].Deferred:
					b = append(b, acc.Provider+" deferred (read recently, or shared backoff)")
				case acc.Error != nil && *acc.Error != "":
					b = append(b, accountErrorText(acc.Provider, *acc.Error, c.alreadyProbed(acc.Provider)))
				default:
					c.alreadyProbed(acc.Provider)
					b = append(b, fmt.Sprintf("%s %d window(s)", acc.Provider, len(acc.Quotas)))
				}
			}
			c.logAccountsSummary(b)
			return nil
		}
	}
	return c.handleFallbackAccountsResponse(items, keys, probe, raw)
}

func (c *Connector) handleFallbackAccountsResponse(items []AccountItem, keys []string, probe bool, payload []byte) error {
	var rawResp rawPutToolAccountsResponse
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &rawResp)
	}
	if len(rawResp.ToolAccounts) == len(keys) {
		for i, acc := range rawResp.ToolAccounts {
			if keys[i] == "" {
				continue
			}
			if s, ok := rawString(acc.NextReadAt); ok {
				c.noteNext(keys[i], &s)
			} else {
				c.noteNext(keys[i], nil)
			}
		}
	}
	if probe {
		return nil
	}
	var b []string
	if len(rawResp.ToolAccounts) == 0 {
		for _, it := range items {
			switch {
			case it.Deferred:
				b = append(b, it.Provider+" deferred (read recently, or shared backoff)")
			case it.Error != nil && *it.Error != "":
				b = append(b, accountErrorText(it.Provider, *it.Error, c.alreadyProbed(it.Provider)))
			default:
				c.alreadyProbed(it.Provider)
				b = append(b, fmt.Sprintf("%s %d window(s)", it.Provider, len(it.Quotas)))
			}
		}
		c.logAccountsSummary(b)
		return nil
	}
	for i, acc := range rawResp.ToolAccounts {
		prov := rawStr(acc.Provider)
		switch {
		case i < len(items) && items[i].Deferred:
			b = append(b, prov+" deferred (read recently, or shared backoff)")
		case rawTruthy(acc.Ignored):
			b = append(b, prov+" skipped ("+rawStr(acc.Ignored)+")")
		case rawTruthy(acc.Error):
			b = append(b, accountErrorText(prov, rawStr(acc.Error), c.alreadyProbed(prov)))
		default:
			c.alreadyProbed(prov)
			b = append(b, fmt.Sprintf("%s %d window(s)", prov, len(acc.Quotas)))
		}
	}
	c.logAccountsSummary(b)
	return nil
}

// accountErrorText: the log line of an unreadable account. At the first
// probe of a provider, a 401 is often the tool's token being renewed:
// "première sonde refusée, nouvel essai…", instead of the most alarming
// message of the log. From the second on, a lasting failure keeps its full
// message.
func accountErrorText(provider, errorValue string, alreadyProbed bool) string {
	if !alreadyProbed && strings.Contains(errorValue, "(401)") {
		return provider + ": first probe refused (401), retrying…"
	}
	return provider + " unavailable (" + errorValue + ")"
}

// alreadyProbed: has this provider already been probed by this service? Set at
// the call.
func (c *Connector) alreadyProbed(provider string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.probes == nil {
		c.probes = map[string]bool{}
	}
	already := c.probes[provider]
	c.probes[provider] = true
	return already
}

// DetectedAccount: an account of the machine, for the installation: its key as
// the connector pushes it (never shown), and its masked identifier
// (showable).
type DetectedAccount struct {
	Provider, ProviderLabel, Label string
	Key, Mask                      string
}

// DetectedAccounts: the machine's accounts and their key. `machineName` is no
// longer used (no account without a stable identifier is declared).
func (c *Connector) DetectedAccounts(machineName string) []DetectedAccount {
	var out []DetectedAccount
	for _, x := range c.accounts() {
		id := x.f.Identifier(x.c)
		key := id
		mask := derefString(Hide(id))
		if mask == "" {
			mask = "local to this machine"
		}
		out = append(out, DetectedAccount{Provider: x.f.Name(), ProviderLabel: x.f.Label(),
			Label: x.c.Label, Key: key, Mask: mask})
	}
	return out
}

func decodeOutOfCreditResponse(raw []byte) (apiv3.OutOfCreditResponse, bool) {
	if len(raw) == 0 {
		return apiv3.OutOfCreditResponse{}, false
	}
	var resp apiv3.OutOfCreditResponse
	if json.Unmarshal(raw, &resp) != nil {
		return apiv3.OutOfCreditResponse{}, false
	}
	return resp, true
}

type outOfCreditBody struct {
	Provider      string `json:"provider"`
	ToolAccountID int64  `json:"tool_account_id,omitempty"`
	Tool          string `json:"tool,omitempty"`
	Scope         string `json:"scope,omitempty"`
	Window        string `json:"window"`
	SessionID     *int64 `json:"session_id,omitempty"`
	ResumesAt     string `json:"resumes_at,omitempty"`
	Detail        string `json:"detail,omitempty"`
}

// ReportOutOfCredit: called by an adapter (zcode, claude, gemini) as soon
// as a 429 / exhausted plan is observed directly. Deduplicates by account+scope
// (at most one call every 2 min) and warns the server (`POST
// /api/v3/connector/out-of-credit`) in a non-blocking goroutine.
func (c *Connector) ReportOutOfCredit(provider, window string, resumed time.Time, detail string) {
	c.ReportOutOfCreditEvent(contract.OutOfCreditEvent{
		Provider:  provider,
		Window:    window,
		ResumesAt: resumed,
		Detail:    detail,
	})
}

func (c *Connector) ReportOutOfCreditEvent(event contract.OutOfCreditEvent) {
	provider := strings.ToLower(strings.TrimSpace(event.Provider))
	c.tokenMu.RLock()
	tok := c.token
	c.tokenMu.RUnlock()
	if provider == "" || tok == "" {
		return
	}
	window := event.Window
	if window == "" {
		window = "5h"
	}
	scope := strings.ToLower(strings.TrimSpace(event.Scope))
	holder := provider
	if event.ToolAccountID > 0 {
		holder = fmt.Sprintf("account:%d", event.ToolAccountID)
	}
	dedupeKey := holder + "|" + scope
	if event.SessionID > 0 {
		dedupeKey = fmt.Sprintf("%s|s:%d", dedupeKey, event.SessionID)
	}
	now := time.Now()
	c.mu.Lock()
	if c.reportedPlans == nil {
		c.reportedPlans = map[string]time.Time{}
	}
	if before, ok := c.reportedPlans[dedupeKey]; ok && now.Sub(before) < 2*time.Minute {
		c.mu.Unlock()
		return
	}
	c.reportedPlans[dedupeKey] = now
	c.mu.Unlock()

	body := outOfCreditBody{
		Provider:      provider,
		ToolAccountID: event.ToolAccountID,
		Tool:          strings.TrimSpace(event.Tool),
		Scope:         scope,
		Window:        window,
	}
	if event.SessionID > 0 {
		sid := event.SessionID
		body.SessionID = &sid
	}
	if !event.ResumesAt.IsZero() {
		body.ResumesAt = event.ResumesAt.UTC().Format(time.RFC3339)
	}
	if event.Detail != "" {
		body.Detail = contract.Prefix(event.Detail, 200)
	}
	go func() {
		raw, err := c.callRaw("POST", "/api/v3/connector/out-of-credit", body)
		if err != nil {
			c.Journal(fmt.Sprintf("%s credit exhausted: report to Odea refused (%v)", provider, err))
			return
		}
		_, _ = decodeOutOfCreditResponse(raw)
		c.Journal(fmt.Sprintf("%s credit exhausted (%s) reported to Odea", provider, window))
	}()
}
