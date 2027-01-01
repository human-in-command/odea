// The signed bytes must stay identical to those of tools/odea-publish: a contract with the publisher.
// Replacement is atomic (odea to odea.precedent, odea.nouveau to odea); rollback runs if the new version does not start.
package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/connector/internal/version"
	"odea/shared/apiv3"
)

// Empty in the generic repository: each instance pins its key at enrollment (TOFU in `~/.odea/config.json`, field `cle_publication`).
// A dedicated build injects keys with `-ldflags -X …/update.ExtraKeys=<b64>` instead.
var embeddedKeys = []string{}

var ExtraKeys = ""

// The server's `id_cle`: the first 16 hex characters of the sha256 of the raw key.
func KeyID(pub []byte) string {
	h := sha256.Sum256(pub)
	return hex.EncodeToString(h[:])[:16]
}

func ParsePublicKey(b64 string) (ed25519.PublicKey, error) {
	k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(k) != ed25519.PublicKeySize {
		return nil, errors.New("invalid ed25519 public key (expected 32 base64 bytes)")
	}
	return ed25519.PublicKey(k), nil
}

func KeysWith(extraOnes ...string) map[string]ed25519.PublicKey {
	out := map[string]ed25519.PublicKey{}
	allOf := append([]string{}, embeddedKeys...)
	if ExtraKeys != "" {
		allOf = append(allOf, strings.Split(ExtraKeys, ",")...)
	}
	allOf = append(allOf, extraOnes...)
	for _, b := range allOf {
		if k, err := ParsePublicKey(b); err == nil {
			out[KeyID(k)] = k
		}
	}
	return out
}

func KeysFromConfig(configPath string) map[string]ed25519.PublicKey {
	var extra []string
	if configPath != "" {
		if b, err := os.ReadFile(configPath); err == nil {
			if cfg, err := config.DecodeConfig(b); err == nil {
				if strings.TrimSpace(cfg.PublicationKey) != "" {
					extra = append(extra, cfg.PublicationKey)
				}
				for _, s := range cfg.PublicationKeys {
					if strings.TrimSpace(s) != "" {
						extra = append(extra, s)
					}
				}
			}
		}
	}
	return KeysWith(extra...)
}

// TOFU: pins the key only if none is pinned yet; a different key is refused with an error, never silently replaced.
func PinPublicationKey(configPath, key string) (bool, error) {
	key = strings.TrimSpace(key)
	if key == "" || configPath == "" {
		return false, nil
	}
	fresh, err := ParsePublicKey(key)
	if err != nil {
		return false, err
	}
	var cfg *config.MachineConfig
	b, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		cfg = &config.MachineConfig{}
	} else if err != nil {
		return false, err
	} else {
		cfg, err = config.DecodeConfig(b)
		if err != nil {
			return false, errors.New("unreadable config.json")
		}
	}
	if existing := strings.TrimSpace(cfg.PublicationKey); existing != "" {
		if cur, err := ParsePublicKey(existing); err == nil && KeyID(cur) == KeyID(fresh) {
			return false, nil
		}
		return false, fmt.Errorf("signing key already pinned (%s), refusing new key (%s)",
			existing[:min(12, len(existing))], KeyID(fresh))
	}
	cfg.PublicationKey = key
	encoded, err := config.EncodeConfig(cfg)
	if err != nil {
		return false, err
	}
	if err := machine.WriteAtomic(configPath, encoded, 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func SignedMessage(v, target, sha string) []byte {
	return []byte("agora-poste\n" + v + "\n" + target + "\n" + sha + "\n")
}

var (
	reVersion = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-[0-9A-Za-z][0-9A-Za-z.]{0,30})?$`)
	reSha     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func VerifySignature(keys map[string]ed25519.PublicKey, keyID, v, target, sha, signature string) error {
	if len(keys) == 0 {
		return errors.New("no signing key embedded in this binary: update refused")
	}
	k, ok := keys[keyID]
	if !ok {
		return fmt.Errorf("key %q unknown to this binary: update refused", keyID)
	}
	if !reVersion.MatchString(v) || !reSha.MatchString(sha) {
		return errors.New("unreadable version or digest in manifest")
	}
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("unreadable signature")
	}
	if !ed25519.Verify(k, SignedMessage(v, target, sha), sig) {
		return errors.New("invalid signature: binary refused")
	}
	return nil
}

// Shared with the server in shared/apiv3, which serves GET /api/v3/onboarding/agora/versions.
type (
	Target   = apiv3.OnboardingTarget
	Manifest = apiv3.OnboardingVersions
)

var ErrNoVersion = errors.New("no machine client version published")

func ReadManifest(agoraURL, token string) (*Manifest, error) {
	var headers map[string]string
	if token != "" {
		headers = map[string]string{"X-Odea-Token": token}
	}
	status, raw, err := api.Request("GET", strings.TrimRight(agoraURL, "/")+"/api/v3/onboarding/agora/versions",
		nil, headers, 30*time.Second, nil)
	if err != nil {
		return nil, fmt.Errorf("odea unreachable (%w)", err)
	}
	if status == http.StatusNotFound {
		return nil, ErrNoVersion
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("manifest: HTTP %d", status)
	}
	var m Manifest
	if json.Unmarshal(raw, &m) != nil {
		return nil, fmt.Errorf("unreadable manifest")
	}
	return &m, nil
}

type State struct {
	Trial       string      `json:"trial,omitempty"`
	Previous    string      `json:"previous,omitempty"`
	Since       time.Time   `json:"since,omitzero"`
	Ready       bool        `json:"ready,omitempty"`
	Crashes     []time.Time `json:"crashes,omitempty"`
	RefusedList []string    `json:"refused,omitempty"`
	// Windows has no ExecStopPost to count crashes: the starts of the version on trial are counted at startup instead.
	Startups []time.Time `json:"startups,omitempty"`
}

type stateDisk struct {
	Trial       *string     `json:"trial"`
	Previous    *string     `json:"previous"`
	Since       *time.Time  `json:"since"`
	Ready       *bool       `json:"ready"`
	Crashes     []time.Time `json:"crashes"`
	RefusedList []string    `json:"refused"`
	Startups    []time.Time `json:"startups"`

	LegacyTrial    *string     `json:"essai"`
	LegacyPrevious *string     `json:"precedente"`
	LegacySince    *time.Time  `json:"depuis"`
	LegacyReady    *bool       `json:"prete"`
	LegacyCrashes  []time.Time `json:"chutes"`
	LegacyRefused  []string    `json:"refusees"`
	LegacyStartups []time.Time `json:"demarrages"`
}

func firstString(a, b *string) string {
	if a != nil {
		return *a
	}
	if b != nil {
		return *b
	}
	return ""
}

func firstTime(a, b *time.Time) time.Time {
	if a != nil {
		return *a
	}
	if b != nil {
		return *b
	}
	return time.Time{}
}

func firstBool(a, b *bool) bool {
	if a != nil {
		return *a
	}
	if b != nil {
		return *b
	}
	return false
}

func firstTimes(a, b []time.Time) []time.Time {
	if a != nil {
		return a
	}
	return b
}

func firstStrings(a, b []string) []string {
	if a != nil {
		return a
	}
	return b
}

func Read(path string) State {
	var e State
	b, err := os.ReadFile(path)
	if err != nil {
		return e
	}
	var d stateDisk
	if json.Unmarshal(b, &d) != nil {
		return e
	}
	return State{
		Trial:       firstString(d.Trial, d.LegacyTrial),
		Previous:    firstString(d.Previous, d.LegacyPrevious),
		Since:       firstTime(d.Since, d.LegacySince),
		Ready:       firstBool(d.Ready, d.LegacyReady),
		Crashes:     firstTimes(d.Crashes, d.LegacyCrashes),
		RefusedList: firstStrings(d.RefusedList, d.LegacyRefused),
		Startups:    firstTimes(d.Startups, d.LegacyStartups),
	}
}

func encodeState(e State) ([]byte, error) {
	return json.MarshalIndent(e, "", "  ")
}

func Write(path string, e State) error {
	b, err := encodeState(e)
	if err != nil {
		return err
	}
	return machine.WriteAtomic(path, append(b, '\n'), 0o600)
}

const (
	ReadyTimeout = 60 * time.Second
	CrashWindow  = 5 * time.Minute
	MaxCrashes   = 3
)

func (e State) Refused(v string) bool {
	for _, r := range e.RefusedList {
		if r == v {
			return true
		}
	}
	return false
}

func (e State) OnTrial(v string) bool {
	return e.Trial != "" && e.Trial == v && !e.Ready
}

// systemd's ExecStopPost reports a requested stop with SERVICE_RESULT=success: that is not a crash.
// Rollback when the trial is not ready and either 3 crashes happen in 5 min, or 60 s have elapsed.
func AfterShutdown(e State, now time.Time, clean bool) (State, bool) {
	if e.Trial == "" || e.Ready || clean {
		return e, false
	}
	var keptList []time.Time
	for _, t := range e.Crashes {
		if now.Sub(t) <= CrashWindow {
			keptList = append(keptList, t)
		}
	}
	e.Crashes = append(keptList, now)
	return e, len(e.Crashes) >= MaxCrashes || now.Sub(e.Since) >= ReadyTimeout
}

// Counted before the service serves: on Windows the scheduled task has no ExecStopPost, so the restarts betray the crashes.
// Rollback when the trial is not ready and MaxCrashes+1 starts fall within CrashWindow, or ReadyTimeout has elapsed since the installation.
func AtStartup(e State, v string, now time.Time) (State, bool) {
	if e.Trial == "" || e.Ready || e.Trial != v {
		return e, false
	}
	var guards []time.Time
	for _, t := range e.Startups {
		if now.Sub(t) <= CrashWindow {
			guards = append(guards, t)
		}
	}
	e.Startups = append(guards, now)
	return e, len(e.Startups) > MaxCrashes || now.Sub(e.Since) >= ReadyTimeout
}

func Pick(m *Manifest, machineName string, e State) (*Target, string) {
	if m.Version == version.Version {
		return nil, "up to date (" + m.Version + ")"
	}
	if e.Refused(m.Version) {
		return nil, "version " + m.Version + " refused after rollback; waiting for next release"
	}
	if m.Machines != nil && len(*m.Machines) > 0 {
		ok := false
		for _, n := range *m.Machines {
			ok = ok || n == machineName
		}
		if !ok {
			return nil, "version " + m.Version + " staged first for " + strings.Join(*m.Machines, ", ")
		}
	}
	c, ok := m.Targets[version.Target()]
	if !ok {
		return nil, "no " + version.Target() + " binary published for " + m.Version
	}
	return &c, ""
}

// The wait (`attendre`) runs between the successful trial and the replacement: after it, only the two renames remain before the restart.
func Install(m *Manifest, c *Target, ch state.Paths, try func(binary string) (string, error), wait func()) error {
	if err := VerifySignature(KeysFromConfig(ch.Config), m.KeyID, m.Version, version.Target(), c.SHA256, c.Signature); err != nil {
		return err
	}
	if c.Size <= 0 || c.Size > 512<<20 {
		return errors.New("unreadable declared size")
	}
	if err := download(c.URL, ch.New, c.Size, c.SHA256); err != nil {
		os.Remove(ch.New)
		return err
	}
	seen, err := try(ch.New)
	if err != nil || strings.TrimSpace(seen) != m.Version {
		os.Remove(ch.New)
		if err == nil {
			err = fmt.Errorf("reported %q", strings.TrimSpace(seen))
		}
		return fmt.Errorf("new binary failed trial (version --verifier: %v)", err)
	}
	if wait != nil {
		wait()
	}
	e := Read(ch.Update)
	if _, err := os.Stat(ch.Binary); err == nil {
		if err := Release(ch.Previous); err != nil {
			os.Remove(ch.New)
			return err
		}
		if err := os.Rename(ch.Binary, ch.Previous); err != nil {
			os.Remove(ch.New)
			return err
		}
	}
	if err := os.Rename(ch.New, ch.Binary); err != nil {
		_ = os.Rename(ch.Previous, ch.Binary)
		return err
	}
	e.Trial, e.Previous, e.Since, e.Ready, e.Crashes, e.Startups = m.Version, version.Version, time.Now().UTC(), false, nil, nil
	return Write(ch.Update, e)
}

func download(url, dest string, size int64, sha string) error {
	cl := &http.Client{Transport: api.Transport, Timeout: 10 * time.Minute}
	rep, err := cl.Get(url)
	if err != nil {
		return fmt.Errorf("download failed (%v)", err)
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return fmt.Errorf("download: HTTP %d", rep.StatusCode)
	}
	if err := os.MkdirAll(dirOf(dest), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(rep.Body, size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("unexpected size (%d bytes, %d declared)", n, size)
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		return errors.New("unexpected digest: binary refused")
	}
	return os.Chmod(dest, 0o755)
}

func RollBack(ch state.Paths) (string, error) {
	e := Read(ch.Update)
	if _, err := os.Stat(ch.Previous); err != nil {
		return "", errors.New("no previous version to restore")
	}
	if err := Release(ch.Binary); err != nil { // Windows: the refused version may be running
		return "", err
	}
	if err := os.Rename(ch.Previous, ch.Binary); err != nil {
		return "", err
	}
	trial := e.Trial
	if trial != "" && !e.Refused(trial) {
		e.RefusedList = append(e.RefusedList, trial)
	}
	e.Trial, e.Ready, e.Crashes, e.Since, e.Startups = "", false, nil, time.Time{}, nil
	return trial, Write(ch.Update, e)
}

func MarkReady(ch state.Paths) error {
	e := Read(ch.Update)
	if !e.OnTrial(version.Version) {
		return nil
	}
	e.Ready, e.Crashes, e.Startups = true, nil, nil
	return Write(ch.Update, e)
}

func ClearTrial(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	state := Read(path)
	if state.Trial == "" && state.Previous == "" && !state.Ready && len(state.Crashes) == 0 && state.Since.IsZero() && len(state.Startups) == 0 {
		return nil
	}
	state.Trial, state.Previous, state.Since, state.Ready, state.Crashes, state.Startups = "", "", time.Time{}, false, nil, nil
	return Write(path, state)
}

func dirOf(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i > 0 {
		return p[:i]
	}
	return "."
}
