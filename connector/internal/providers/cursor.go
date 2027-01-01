package providers

import (
	"errors"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// MachineAccounts runs at each inventory reading: the Node CLI is not run again each time,
// hence the cache.
const cursorCacheTTL = 5 * time.Minute

type Cursor struct {
	Journal func(string)

	reader     contract.CLIAccountReader
	probe      func() (contract.CLIAccount, error)
	cacheTTL   time.Duration
	fetchUsage func(contract.LocalAccount) (*contract.Quotas, error)

	mu      sync.Mutex
	cached  time.Time
	account contract.CLIAccount
	err     error
	last    string

	quotaMu     sync.Mutex
	cachedQuota time.Time
	quota       *contract.Quotas
	quotaErr    error
	refused     refusedCredentials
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

// `cursor:<team or perso-<userId>>:<subscription>`, never the address; "" when the identity is not read.
func (*Cursor) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}
