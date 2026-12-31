package cursor

// Read through the CLI only, never `cli-config.json` (`authInfo`, the token) nor `mcp.json` (guard rail).

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

var (
	ErrNotLoggedIn = errors.New("cursor-agent is not signed in")
	ErrMissing     = errors.New("cursor-agent not found")
)

// probeTimeout: the timeout of each command (the CLI starts Node).
const probeTimeout = 15 * time.Second

// `Email` is read but never displayed nor sent: Claude accounts do not display an address.
type Account struct {
	Team, Subscription, Email string
	// `status` carries a `teamId` even when the team name is missing.
	TeamID bool
	User   string
}

// "" when the identity is not read: a team account without its team name (`teamId` present,
// or a team subscription), or a personal account without `userId`. Observed: `status` once omitted
// `teamName`, and the team account became a fake personal one.
func (c Account) Key() string {
	if strings.TrimSpace(c.Team) != "" {
		return "cursor:" + keySegment(c.Team) + ":" + keySegment(c.Subscription)
	}
	if c.TeamID || teamSubscription(c.Subscription) || strings.TrimSpace(c.User) == "" {
		return ""
	}
	return "cursor:perso-" + keySegment(c.User) + ":" + keySegment(c.Subscription)
}

func teamSubscription(ab string) bool {
	ab = strings.ToLower(ab)
	return strings.Contains(ab, "enterprise") || strings.Contains(ab, "team") || strings.Contains(ab, "business")
}

func (c Account) Label() string {
	eq := strings.TrimSpace(c.Team)
	if eq == "" {
		eq = "Personnel"
	}
	return eq + " (" + strings.TrimSpace(c.Subscription) + ")"
}

func keySegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "perso"
	}
	var b strings.Builder
	dash := false
	for _, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_'
		switch {
		case ok:
			b.WriteRune(r)
			dash = false
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 80 {
		out = strings.Trim(out[:80], "-")
	}
	if out == "" {
		return "equipe"
	}
	return out
}

type cursorAboutResponse struct {
	SubscriptionTier string `json:"subscriptionTier"`
}

func isJSONObject(b []byte) bool {
	trimmed := bytes.TrimSpace(b)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

func ReadAccount(status, about []byte) (*Account, error) {
	if bytes.Contains(status, []byte("Authentication required")) {
		return nil, ErrNotLoggedIn
	}
	var s cursorStatusResponse
	if !isJSONObject(status) || json.Unmarshal(status, &s) != nil {
		return nil, errors.New("cursor-agent status: unreadable output")
	}
	if s.IsAuthenticated == nil || !*s.IsAuthenticated {
		return nil, ErrNotLoggedIn
	}
	c := &Account{}
	if s.UserInfo != nil {
		c.Team = s.UserInfo.TeamName
		c.Email = s.UserInfo.Email
		tid := bytes.TrimSpace(s.UserInfo.TeamID)
		c.TeamID = len(tid) > 0 && string(tid) != "null"
		if id, ok := rawInt64(s.UserInfo.UserID); ok {
			c.User = strconv.FormatInt(id, 10)
		} else {
			var uid string
			if json.Unmarshal(s.UserInfo.UserID, &uid) == nil {
				c.User = uid
			}
		}
	}
	var ab cursorAboutResponse
	if !isJSONObject(about) || json.Unmarshal(about, &ab) != nil {
		return nil, errors.New("cursor-agent about: unreadable output")
	}
	c.Subscription = ab.SubscriptionTier
	if strings.TrimSpace(c.Subscription) == "" {
		return nil, errors.New("cursor-agent about: subscription missing")
	}
	return c, nil
}

func Probe(bin string) (*Account, error) {
	status, err := output(bin, "status")
	if err != nil {
		if bytes.Contains(status, []byte("Authentication required")) {
			return nil, ErrNotLoggedIn
		}
		return nil, errors.New("cursor-agent status: failed")
	}
	if _, err := ReadAccount(status, []byte("{}")); errors.Is(err, ErrNotLoggedIn) {
		return nil, err
	}
	about, err := output(bin, "about")
	if err != nil {
		return nil, errors.New("cursor-agent about: failed")
	}
	return ReadAccount(status, about)
}

func output(bin, sub string) ([]byte, error) {
	cmd, end := machine.CommandWithTimeout(probeTimeout, bin, sub, "--format", "json")
	defer end()
	turnspine.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		var e *exec.ExitError
		if errors.As(err, &e) {
			out = append(out, e.Stderr...)
		}
	}
	return out, err
}

// outputPlain: like output, without `--format json` (`models` does not take it).
func outputPlain(bin, sub string) ([]byte, error) {
	cmd, end := machine.CommandWithTimeout(probeTimeout, bin, sub)
	defer end()
	turnspine.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		var e *exec.ExitError
		if errors.As(err, &e) {
			out = append(out, e.Stderr...)
		}
	}
	return out, err
}

func AccountBinary(conf *config.ToolConfig) string {
	a := &Agent{Conf: conf, Goos: machine.LocalePath().Name(), Home: machine.PersonalFolder()}
	if a.Conf == nil {
		a.Conf = &config.ToolConfig{}
	}
	a.Candidates = func() []string {
		c := agentCandidates(a.Goos, os.Getenv("LOCALAPPDATA"), a.Home)
		if p := machine.FindExecutable("cursor-agent"); p != "" {
			c = append(c, p)
		}
		return c
	}
	return a.binary("")
}
