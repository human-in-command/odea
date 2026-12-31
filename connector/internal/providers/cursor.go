package providers

import (
	"errors"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// cursorCacheTTL: `MachineAccounts` is called at each reading of the
// inventory; the CLI (Node) is not run again each time.
const cursorCacheTTL = 5 * time.Minute

// Cursor: the account of the `cursor-agent` CLI, read through its `status`
// and `about` commands, and its personal quota.
type Cursor struct {
	// Journal: the service log, set by the connector (nil: silent).
	Journal func(string)

	reader     contract.CLIAccountReader
	probe      func() (contract.CLIAccount, error)
	cacheTTL   time.Duration
	fetchUsage func(contract.LocalAccount) (*contract.Quotas, error)

	mu      sync.Mutex
	cached  time.Time
	account contract.CLIAccount
	err     error
	last    string // the last log line, so as not to repeat it

	quotaMu     sync.Mutex
	cachedQuota time.Time
	quota       *contract.Quotas
	quotaErr    error
}

func newCursor(conf *config.AccountConfig) *Cursor {
	binary := ""
	if conf != nil && !conf.Disabled {
		binary = conf.Binary
	}
	f := &Cursor{cacheTTL: cursorCacheTTL}
	f.probe = func() (contract.CLIAccount, error) {
		if f.reader == nil {
			return contract.CLIAccount{}, contract.ErrCLIMissing
		}
		return f.reader.ReadCLIAccount(binary)
	}
	f.fetchUsage = f.fetchRealUsage
	return f
}

func (f *Cursor) WireCLIAccountReader(reader contract.CLIAccountReader) { f.reader = reader }

func (f *Cursor) WireJournal(journal func(string)) { f.Journal = journal }

func (*Cursor) Name() string  { return "cursor" }
func (*Cursor) Label() string { return "Cursor" }

func (*Cursor) WhyNot() map[string]string {
	return nil
}

func (*Cursor) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{"odea/account.quota.read": {
		Via:         "GET cursor.com/api/usage-summary (internal dashboard endpoint)",
		Reliability: contract.Observed,
	}}
}

func (f *Cursor) logLine(row string) {
	if row == f.last {
		return
	}
	f.last = row
	if f.Journal != nil && row != "" {
		f.Journal(row)
	}
}

// read: the last probe, run again after `cacheTTL`.
func (f *Cursor) read() (contract.CLIAccount, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.cached.IsZero() && time.Since(f.cached) < f.cacheTTL {
		return f.account, f.err
	}
	f.account, f.err = f.probe()
	f.cached = time.Now()
	switch {
	case f.err == nil:
		f.logLine("")
	case errors.Is(f.err, contract.ErrCLIMissing):
		f.logLine("")
	case errors.Is(f.err, contract.ErrCLINotSignedIn):
		f.logLine("cursor accounts: cursor-agent is not signed in (Authentication required), no account")
	default:
		f.logLine("cursor accounts: " + f.err.Error())
	}
	return f.account, f.err
}

// MachineAccounts: the signed-in account; none if the CLI is missing, not
// signed in or unreadable (a log line, without error).
func (f *Cursor) MachineAccounts() ([]contract.LocalAccount, error) {
	c, err := f.read()
	if err != nil {
		return nil, nil
	}
	return []contract.LocalAccount{{
		Provider: "cursor", Label: contract.Truncate(c.Label, 100), Type: "subscription",
		AccessMode: apiv3.AccessModeLogin,
		Conf:       contract.AccountConf{IdentityKey: c.Key, CredentialsPath: c.CredentialsPath, Subscription: c.Subscription},
	}}, nil
}

// Identifier: `cursor:<team or perso-<userId>>:<subscription>`, never the
// address; "" if the identity is not read (no account).
func (*Cursor) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}
