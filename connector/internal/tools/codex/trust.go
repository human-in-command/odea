package codex

// Codex runs a hook only once approved (its hash in config.toml). Odea approves only its own hooks, through the daemon, at install and on each join;
// the hash is the daemon's, never recomputed here. Verify stays read-only.

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"odea/connector/internal/hooks"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

type ListedHook struct {
	Key         string `json:"key"`
	EventName   string `json:"eventName"`
	Command     string `json:"command"`
	SourcePath  string `json:"sourcePath"`
	Source      string `json:"source"`
	IsManaged   bool   `json:"isManaged"`
	CurrentHash string `json:"currentHash"`
	TrustStatus string `json:"trustStatus"`
}

// The home directory is enough for the user's hooks.
func (d *Daemon) ListHooks(cwd string) ([]ListedHook, error) {
	r, err := d.Do("hooks/list", struct {
		CWDs []string `json:"cwds"`
	}{CWDs: []string{cwd}}, requestTimeout)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data []struct {
			Hooks []ListedHook `json:"hooks"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r, &resp); err != nil {
		return nil, fmt.Errorf("hooks/list: unreadable response (%v)", err)
	}
	var out []ListedHook
	for _, x := range resp.Data {
		out = append(out, x.Hooks...)
	}
	return out, nil
}

func ourHooks(l []ListedHook, file string) []ListedHook {
	var out []ListedHook
	for _, h := range l {
		if h.IsManaged || filepath.Clean(h.SourcePath) != filepath.Clean(file) || !hooks.IsOurs(h.Command) {
			continue
		}
		if h.Key == "" || !strings.HasPrefix(h.CurrentHash, "sha256:") {
			continue
		}
		out = append(out, h)
	}
	return out
}

func (c *Codex) HooksToApprove() ([]ListedHook, int, error) {
	d := c.Daemon()
	if !d.AwaitReady(readyWait) {
		return nil, 0, ErrDaemonMissing
	}
	l, err := d.ListHooks(machine.PersonalFolder())
	if err != nil {
		return nil, 0, err
	}
	us := ourHooks(l, filepath.Join(c.home, "hooks.json"))
	var out []ListedHook
	for _, h := range us {
		if h.TrustStatus != "trusted" {
			out = append(out, h)
		}
	}
	return out, len(us), nil
}

// The approval refusals that are not refusals for the join: nothing of ours to
// approve here, or already written without effect (never twice).
var (
	errNoneOfOurs     = errors.New("hooks/list shows none of ours")
	errAlreadyWritten = errors.New("approval already written, no effect on Codex")
)

// The same hash is never written twice: if Codex still considers it unapproved after the write, Odea does not insist (no approval loop).
func (c *Codex) ApproveOurHooks(backups string) (string, error) {
	c.amu.Lock()
	defer c.amu.Unlock()
	all, seenSet, err := c.HooksToApprove()
	if err != nil {
		return "", err
	}
	if seenSet == 0 {
		return "", errNoneOfOurs
	}
	if len(all) == 0 {
		return "codex hooks: already approved", nil
	}
	var a []ListedHook
	for _, h := range all {
		if c.attempted[h.Key] != h.CurrentHash {
			a = append(a, h)
		}
	}
	if len(a) == 0 {
		return "", errAlreadyWritten
	}
	config := filepath.Join(c.home, "config.toml")
	saved := ""
	if machine.IsRegularFile(config) {
		if saved, err = machine.Backup(config, backups); err != nil {
			return "", fmt.Errorf("cannot back up %s (%v): nothing written", config, err)
		}
	}
	type hookTrustFingerprint struct {
		TrustedHash string `json:"trusted_hash"`
	}
	type configEdit struct {
		KeyPath       string                          `json:"keyPath"`
		MergeStrategy string                          `json:"mergeStrategy"`
		Value         map[string]hookTrustFingerprint `json:"value"`
	}
	fingerprints := make(map[string]hookTrustFingerprint, len(a))
	for _, h := range a {
		fingerprints[h.Key] = hookTrustFingerprint{TrustedHash: h.CurrentHash}
	}
	_, err = c.Daemon().Do("config/batchWrite", struct {
		Edits            []configEdit `json:"edits"`
		ReloadUserConfig bool         `json:"reloadUserConfig"`
	}{
		Edits:            []configEdit{{KeyPath: "hooks.state", MergeStrategy: "upsert", Value: fingerprints}},
		ReloadUserConfig: true,
	}, requestTimeout)
	if err != nil {
		if errors.Is(err, ErrDaemonMissing) {
			return "", err
		}
		return "", fmt.Errorf("config/batchWrite : %v", err)
	}
	if c.attempted == nil {
		c.attempted = map[string]string{}
	}
	for _, h := range a {
		c.attempted[h.Key] = h.CurrentHash
	}
	l := fmt.Sprintf("codex hooks: %d approved by Odea (%s)", len(a), config)
	if saved != "" {
		l += ", backup " + saved
	}
	return l, nil
}

// Runs at each join: the daemon is often not running yet at install (the TUI starts it). Never blocks; a failure is logged once.
func (c *Codex) approveOnJunction() {
	ch, err := state.Here()
	if err != nil {
		c.junctionNotice("codex hooks: approval failed (" + err.Error() + ")")
		return
	}
	l, err := c.ApproveOurHooks(ch.Backups)
	switch {
	case err == nil && strings.Contains(l, "approved by Odea"):
		c.say(l + " — on daemon connect")
	case err == nil, errors.Is(err, errNoneOfOurs), errors.Is(err, errAlreadyWritten):
	default:
		c.junctionNotice("codex hooks: approve in Codex (/hooks) (" + err.Error() + ")")
	}
}

func (c *Codex) junctionNotice(m string) {
	c.amu.Lock()
	said := c.lastNotice == m
	c.lastNotice = m
	c.amu.Unlock()
	if !said {
		c.say(m)
	}
}

func (c *Codex) say(m string) {
	if c.journal != nil {
		c.journal(m)
	}
}
