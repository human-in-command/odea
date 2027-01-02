// No probe proves an outage: `POST /api/auth/z/login` touches the human's Z.ai account, its side effects not established.
// Proofs: Z.ai refused the vault's OAuth token during a real exchange (401/403), or the vault carries no login after `zcode logout`.
// A plan key comes first (connected); a network failure or an unreadable vault concludes nothing. The login (`zcode login --no-browser --json`) is polled up to 5 min; of its output only the link leaves the machine.
package zcode

import (
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/loginpilot"
	"odea/connector/internal/machine"
	"odea/connector/internal/zcodevault"
)

// Shared by the whole account, hence by the package, like accountCache.
var zaiRefusal struct {
	mu          sync.Mutex
	fingerprint string
	since       time.Time
	pattern     string
}

var errTokenRefused = errors.New("OAuth token refused by Z.ai")

type refusalError struct{ msg string }

func (e refusalError) Error() string        { return e.msg }
func (e refusalError) Is(target error) bool { return target == errTokenRefused }

func tokenRefusal(msg string) error { return refusalError{msg} }

func noteZaiRefusal(access string) {
	e := tokenFingerprint(access)
	zaiRefusal.mu.Lock()
	defer zaiRefusal.mu.Unlock()
	if zaiRefusal.fingerprint != e {
		zaiRefusal.fingerprint, zaiRefusal.since = e, time.Now()
	}
	zaiRefusal.pattern = "Z.ai refuses the ZCode login token (seen during session token exchange)"
}

func clearZaiRefusal() {
	zaiRefusal.mu.Lock()
	zaiRefusal.fingerprint, zaiRefusal.since, zaiRefusal.pattern = "", time.Time{}, ""
	zaiRefusal.mu.Unlock()
}

const vaultSource = "ZCode vault (~/.zcode/v2/credentials.json) and Z.ai token exchange"

func vaultState(path string) contract.ConnectionState {
	e := contract.ConnectionState{State: contract.Unknown, Source: vaultSource, Pending: -1}
	names, err := zcodevault.Names(path)
	if err != nil {
		return e // no vault (ZCode never logged in here) or unreadable: we do not know
	}
	key, oauth := false, ""
	for _, n := range names {
		switch {
		case strings.HasPrefix(n, "account-provider:coding-plan:account:zai-") && strings.HasSuffix(n, ":api-key"):
			key = true
		case n == zcodevault.ZaiAccessTokenEntry || n == bigmodelFamily.accessTokenEntry():
			if oauth == "" || n == zcodevault.ZaiAccessTokenEntry {
				oauth = n
			}
		}
	}
	switch {
	case key:
		e.State = contract.Connected
		return e
	case oauth == "":
		e.State, e.Reason = contract.Disconnected, "ZCode vault no longer holds any Z.ai login"
		return e
	}
	zaiRefusal.mu.Lock()
	fp, since, pattern := zaiRefusal.fingerprint, zaiRefusal.since, zaiRefusal.pattern
	zaiRefusal.mu.Unlock()
	e.State = contract.Connected
	if fp == "" {
		return e
	}
	access, err := zcodevault.Entry(path, oauth)
	if err != nil {
		e.State = contract.Unknown
		return e
	}
	if tokenFingerprint(strings.TrimSpace(access)) == fp {
		e.State, e.Since, e.Reason = contract.Disconnected, since, pattern
	}
	return e
}

// One read of the vault (local file): the heartbeat may call it often.
func (z *ZCode) Connection() contract.ConnectionState {
	return vaultState(z.vaultPath())
}

func (z *ZCode) vaultPath() string {
	if z.vault != "" {
		return z.vault
	}
	return defaultVault()
}

var (
	loginLinkTimeout = 60 * time.Second // the Electron app starts in a few seconds
	loginTimeout     = 6 * time.Minute  // the CLI gives up by itself at 5 min
)

var loginHosts = []string{"z.ai"}

var loginCommand = func(z *ZCode) []string {
	b := z.Binary()
	if b == "" {
		b = "zcode"
	}
	return append(cliLine(b, scriptCLI(b), z.machine.Name()), "login", "--no-browser", "--json")
}

func (z *ZCode) Reconnect() (contract.Login, error) {
	env := machine.StripServerSecrets(os.Environ())
	if scriptCLI(z.Binary()) != "" {
		env = append(env, "ELECTRON_RUN_AS_NODE=1")
	}
	// The same provider configuration files as the engine: without them the CLI
	// looks for its built-in config next to its script, does not find it in some
	// installs (Windows desktop app) and exits before printing the link.
	env = append(env, loginConfigEnv(computerBuiltin(), computerPersonal())...)
	return loginpilot.Start(&z.guard, loginpilot.Spec{
		Name: "zcode login", Argv: loginCommand(z), Env: env, Hosts: loginHosts,
		LinkTimeout: loginLinkTimeout, Timeout: loginTimeout,
		Conclude: func(output string, succeeded bool) contract.LoginOutcome {
			return z.concludeLogin(output, succeeded)
		},
	})
}

// Empty variables are left out: the CLI then keeps its own lookup.
func loginConfigEnv(builtin, personal string) []string {
	var out []string
	if builtin != "" {
		out = append(out, "ZCODE_BUILTIN_PROVIDER_CONFIG_FILE="+builtin)
	}
	if personal != "" {
		out = append(out, "ZCODE_PERSONAL_PROVIDER_CONFIG_FILE="+personal)
	}
	return out
}

// The CLI prints `"status":"ready"` on exit 0; the vault must then carry an OAuth token or a plan key.
// A refusal noted for the old token no longer counts. Error lines are classified so that no token,
// e-mail, URL or path leaks into the card or the log.
func (z *ZCode) concludeLogin(output string, succeeded bool) contract.LoginOutcome {
	ready := succeeded && strings.Contains(strings.ReplaceAll(output, " ", ""), `"status":"ready"`)
	if !ready {
		return contract.LoginOutcome{Message: loginFailureMessage(output, succeeded)}
	}
	if vaultState(z.vaultPath()).State == contract.Disconnected {
		return contract.LoginOutcome{Message: "ZCode login finished, but the vault has no new connection"}
	}
	return contract.LoginOutcome{Connected: true, Message: "ZCode is reconnected"}
}

// Other `Error:` lines are shown only once unsafe content is stripped.
func loginFailureMessage(output string, succeeded bool) string {
	lower := strings.ToLower(output)
	switch {
	case strings.Contains(lower, "authorization timed out"):
		return "ZCode approval timed out (5 min): restart reconnection"
	case strings.Contains(lower, "authorization failed"):
		return "ZCode login was refused on the page: restart reconnection"
	case strings.Contains(lower, "writing credentials failed"),
		strings.Contains(lower, "oauth session changed before login commit"):
		return "Z.ai login accepted, but writing the ZCode vault failed (file locked or modified concurrently): restart reconnection"
	case strings.Contains(lower, "updating zcode config failed"):
		return "Z.ai login accepted, but updating ZCode configuration failed: restart reconnection"
	}
	if detail := cleanLoginError(output); detail != "" {
		return "ZCode login failed (" + detail + "): restart reconnection"
	}
	if succeeded {
		return "ZCode login exited without confirming connection: restart reconnection"
	}
	return "ZCode login did not complete (page not approved in time, or refused): restart reconnection"
}

func cleanLoginError(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if len(line) < len("error:") || !strings.EqualFold(line[:len("error:")], "error:") {
			continue
		}
		detail := strings.TrimSpace(line[len("error:"):])
		if detail == "" || unsafeLoginDetail(detail) {
			continue
		}
		if r := []rune(detail); len(r) > 160 {
			detail = string(r[:160]) + "…"
		}
		return detail
	}
	return ""
}

func unsafeLoginDetail(detail string) bool {
	if strings.Contains(detail, "://") || strings.Contains(detail, "@") || strings.ContainsAny(detail, "{}") {
		return true
	}
	if strings.Contains(detail, `:\`) || strings.Contains(detail, `:/`) || strings.Contains(detail, `\\`) {
		return true
	}
	return strings.HasPrefix(detail, "/") || strings.Contains(detail, " /") || strings.Contains(detail, "(/")
}
