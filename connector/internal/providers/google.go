package providers

// The Google account of the Antigravity CLI (`agy`), and its quota, read by
// `agy -p /usage` (measured on agy 1.5.14): a local command, with no call to
// the model, which returns lines `<group>\t<window> Limit
// Remaining\t<n>%\t<ISO reset>`:
//
//	Gemini Models	Weekly Limit Remaining	100%	2026-11-28T12:28:18Z
//	Gemini Models	Five Hour Limit Remaining	100%	2026-11-21T17:28:18Z
//	Claude and GPT models	Weekly Limit Remaining	100%	…
//
// Both "Gemini Models" and "Claude and GPT models" groups are returned.
// The rest ("Remaining") becomes a utilization (100 − remainder).
// Local credential/state files (`antigravity-oauth-token` on older agy builds,
// `jetski_state.pbtxt` on newer builds where tokens moved to keyring/state) are
// never read: only their presence alongside `installation_id` indicates that
// the CLI is initialized.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const googleCacheTTL = 5 * time.Minute

// ErrNoGoogle: agy not found or not signed in.
var ErrNoGoogle = errors.New("agy missing or not signed in")

var reInstallation = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)

// Google: the machine's Antigravity account.
type Google struct {
	conf *config.AccountConfig
	home string
	// fetchUsage: the output of `agy -p /usage` (replaceable by trials).
	fetchUsage  func(bin string) (string, error)
	fetchStatus func(bin string) (string, error)

	mu     sync.Mutex
	cached time.Time
	quota  *contract.Quotas
	err    error

	statusMu        sync.Mutex
	statusCached    time.Time
	statusKey       string
	statusSignedOut bool

	apiMu        sync.Mutex
	knownAPIKeys map[string]string
}

func newGoogle(conf *config.AccountConfig) *Google {
	return &Google{conf: conf, home: machine.PersonalFolder(), fetchUsage: agyUsage, fetchStatus: agyLoginStatus}
}

func (*Google) Name() string              { return "google" }
func (*Google) Label() string             { return "Google" }
func (*Google) WhyNot() map[string]string { return nil }

func (*Google) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{"odea/account.quota.read": {
		Via: "agy -p /usage (Antigravity CLI, no model call): Gemini and Claude/GPT groups", Reliability: contract.Observed,
	}}
}

func (g *Google) folder() string { return filepath.Join(g.home, ".gemini", "antigravity-cli") }

// binary: the section's `binary` / `binaire`, otherwise `~/.local/bin/agy`,
// otherwise the PATH or the known locations.
func (g *Google) binary() string {
	if g.conf != nil && !g.conf.Disabled && g.conf.Binary != "" {
		if p := machine.Expand(g.conf.Binary); machine.IsRegularFile(p) {
			return p
		}
		return ""
	}
	if p := filepath.Join(g.home, ".local", "bin", "agy"); machine.IsRegularFile(p) {
		return p
	}
	return machine.FindExecutable("agy")
}

// installation: the installation identifier of agy ("": unreadable).
func (g *Google) installation() string {
	b, err := os.ReadFile(filepath.Join(g.folder(), "installation_id"))
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(b))
	if !reInstallation.MatchString(s) {
		return ""
	}
	return s
}

// hasLocalState: true when agy has local state or token files indicating it
// has been initialized/signed in (newer agy builds no longer keep
// antigravity-oauth-token as a plain file).
func (g *Google) hasLocalState() bool {
	for _, name := range []string{"antigravity-oauth-token", "jetski_state.pbtxt"} {
		if machine.IsRegularFile(filepath.Join(g.folder(), name)) {
			return true
		}
	}
	return false
}

func AgyLoginEmail(output string) string {
	const prefix = "signed in as "
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) <= len(prefix) || !strings.EqualFold(trimmed[:len(prefix)], prefix) {
			continue
		}
		rest := strings.TrimSpace(trimmed[len(prefix):])
		if fields := strings.Fields(rest); len(fields) > 0 {
			email := strings.ToLower(strings.TrimRight(fields[0], ".,;:"))
			if strings.Contains(email, "@") && !strings.ContainsAny(email, " \t\r\n()") {
				return email
			}
		}
	}
	return ""
}

func AgyUserKey(email string) string {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(norm))
	return "google:antigravity:user:" + hex.EncodeToString(sum[:8])
}

func agyLoginStatus(bin string) (string, error) {
	cmd, end := machine.CommandWithTimeout(15*time.Second, bin, "login", "--status")
	defer end()
	cmd.Dir = os.TempDir()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (g *Google) accountIdentity(bin string) (key string, signedOut bool) {
	g.statusMu.Lock()
	defer g.statusMu.Unlock()
	if !g.statusCached.IsZero() && time.Since(g.statusCached) < googleCacheTTL {
		return g.statusKey, g.statusSignedOut
	}
	fetch := g.fetchStatus
	if fetch == nil {
		fetch = agyLoginStatus
	}
	out, err := fetch(bin)
	if email := AgyLoginEmail(out); email != "" {
		g.statusKey = AgyUserKey(email)
		g.statusSignedOut = false
		g.statusCached = time.Now()
		return g.statusKey, false
	}
	if err != nil && strings.Contains(strings.ToLower(out), "not signed in") {
		g.statusKey = ""
		g.statusSignedOut = true
		g.statusCached = time.Now()
		return "", true
	}
	if inst := g.installation(); inst != "" {
		g.statusKey = "google:antigravity:" + inst
		g.statusSignedOut = false
		g.statusCached = time.Now()
		return g.statusKey, false
	}
	return "", false
}

// MachineAccounts: one account if agy is installed and initialized.
func (g *Google) MachineAccounts() ([]contract.LocalAccount, error) {
	var out []contract.LocalAccount
	bin := g.binary()
	if bin != "" && g.hasLocalState() {
		key, signedOut := g.accountIdentity(bin)
		if !signedOut && key != "" {
			out = append(out, contract.LocalAccount{
				Provider: "google", Label: "Google (Antigravity)", Type: "subscription",
				Tools: []string{"gemini"},
				Conf:  contract.AccountConf{IdentityKey: key},
			})
		}
	}
	out = append(out, g.apiMachineAccounts()...)
	return out, nil
}

// Identifier: `google:antigravity:user:<digest>` or per-installation fallback
// — neither token nor email address.
func (*Google) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}

func (g *Google) ReadQuotasCondition(account contract.LocalAccount) string {
	if strings.EqualFold(strings.TrimSpace(account.Type), string(apiv3.ToolAccountTypeAPI)) {
		reason, _ := g.apiQuotaCondition(account)
		return reason
	}
	if g.binary() == "" {
		return "agy (Antigravity CLI) not found"
	}
	return ""
}

func (g *Google) ReadQuotasConditionCode(account contract.LocalAccount) apiv3.QuotaReadCode {
	if strings.EqualFold(strings.TrimSpace(account.Type), string(apiv3.ToolAccountTypeAPI)) {
		_, code := g.apiQuotaCondition(account)
		return code
	}
	if g.ReadQuotasCondition(account) != "" {
		return apiv3.QuotaReadReadFailed
	}
	return ""
}

// ReadQuotas: the last reading, run again after five minutes.
func (g *Google) ReadQuotas(account contract.LocalAccount) (*contract.Quotas, error) {
	if strings.EqualFold(strings.TrimSpace(account.Type), string(apiv3.ToolAccountTypeAPI)) {
		reason, code := g.apiQuotaCondition(account)
		return nil, &contract.Failure{Reason: reason, Code: code}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.cached.IsZero() && time.Since(g.cached) < googleCacheTTL {
		return g.quota, g.err
	}
	g.cached = time.Now()
	bin := g.binary()
	if bin == "" {
		g.quota, g.err = nil, ErrNoGoogle
		return g.quota, g.err
	}
	output, err := g.fetchUsage(bin)
	if err != nil {
		g.quota, g.err = nil, &contract.Failure{Reason: "agy -p /usage failed", Code: apiv3.QuotaReadReadFailed}
		return g.quota, g.err
	}
	g.quota, g.err = AgyQuotas(output)
	return g.quota, g.err
}

// agyUsage: `agy -p /usage`, its standard output.
func agyUsage(bin string) (string, error) {
	cmd, end := machine.CommandWithTimeout(45*time.Second, bin, "-p", "/usage")
	defer end()
	cmd.Dir = os.TempDir()
	out, err := cmd.Output()
	return string(out), err
}

// agyWindows: the name of an agy window, in Odea's.
var agyWindows = map[string]string{"Five Hour Limit Remaining": "5h", "Weekly Limit Remaining": "week"}

// agyGroups: normalized agy group names -> canonical quota scope.
var agyGroups = map[string]string{
	"gemini models":         "gemini",
	"claude and gpt models": "claude-gpt",
}

// AgyQuotas (pure): parses both "Gemini Models" and "Claude and GPT models"
// groups from `agy -p /usage`; clears Unix-epoch sentinel reset dates
// (`1970-01-01T00:00:00Z`) returned for untouched 100% windows.
func AgyQuotas(output string) (*contract.Quotas, error) {
	q := &contract.Quotas{Reliability: contract.Observed}
	for _, l := range strings.Split(output, "\n") {
		c := strings.Split(strings.TrimSpace(l), "\t")
		if len(c) != 4 {
			continue
		}
		scope, okGroup := agyGroups[strings.ToLower(strings.TrimSpace(c[0]))]
		if !okGroup {
			continue
		}
		name, ok := agyWindows[strings.TrimSpace(c[1])]
		if !ok {
			continue
		}
		rest, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(c[2]), "%"), 64)
		if err != nil || rest < 0 || rest > 100 {
			continue
		}
		reset := strings.TrimSpace(c[3])
		if t, err := time.Parse(time.RFC3339, reset); err != nil || t.Year() <= 1970 {
			reset = ""
		}
		q.Windows = append(q.Windows, contract.Window{
			Scope: scope, Window: name, Utilization: 100 - rest, ResetAt: reset,
		})
	}
	if len(q.Windows) == 0 {
		return nil, errors.New("agy -p /usage: no readable window")
	}
	return q, nil
}
