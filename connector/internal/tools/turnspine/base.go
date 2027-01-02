package turnspine

// Spine hooks run with the core's lock held when the spine holds it; the maps are read with the lock held.
// The Record methods are nil-safe: an `any(c) == nil` guard would not catch a typed nil.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

type BaseConv interface {
	Conv
	SpineJob() string
	SpineFolder() string
	SpineRepository() string
	SpineRole() string
	SpineSID() int64
	SpineToolAccountID() int64
	SpineAccess() contract.AccountAccess
	SpineCredentialFingerprint() string
	SetSpineCredentialFingerprint(string)
	SetSpineSID(int64)
	SpineCode() string
	SetSpineCode(string)
	SpineLastTool() string
	SetSpineLastTool(string)
	SpineToolVersionMajor() string
	SpineBinary() string
	SetSpineTerminated(bool)
	SpineTurnSince() string
	SignalFirstDone()
}

type TurnPrep[C BaseConv] struct {
	Conv       C
	Folder     string
	Argv       []string
	Env        []string
	PromptFile PromptFile
}

func Load[C BaseConv](c *Core[C]) {
	raw, err := os.ReadFile(c.FileState)
	if err != nil {
		return
	}
	var l []C
	if state.Unmarshal(raw, &l) != nil {
		return
	}
	c.Mu.Lock()
	defer c.Mu.Unlock()
	for _, cv := range l {
		if key := cv.SpineKey(); key != "" && c.KeyRe.MatchString(key) {
			c.Convs[key] = cv
			if j := cv.SpineJob(); j != "" {
				c.ByJob[j] = cv
			}
		}
	}
}

func Persist[C BaseConv](c *Core[C]) {
	if c.FileState == "" {
		return
	}
	c.Mu.Lock()
	l := make([]C, 0, len(c.Convs))
	for _, cv := range c.Convs {
		l = append(l, cv)
	}
	raw, err := json.MarshalIndent(l, "", "  ")
	c.Mu.Unlock()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.FileState), 0o700); err == nil {
		if err := machine.WriteAtomic(c.FileState, raw, 0o600); err != nil {
			c.SpineJournal("state not written (%v)", err)
		}
	}
}

func Retain[C BaseConv](c *Core[C], cv C) {
	c.Mu.Lock()
	c.Convs[cv.SpineKey()] = cv
	if j := cv.SpineJob(); j != "" {
		c.ByJob[j] = cv
	}
	c.Mu.Unlock()
	Persist(c)
}

func Convs[C Conv](m map[string]C) []C {
	list := make([]C, 0, len(m))
	for _, cv := range m {
		list = append(list, cv)
	}
	return list
}

func Binary[C BaseConv](c *Core[C], configured string) string {
	if configured == "" && c.Conf != nil && !c.Conf.Disabled {
		configured = c.Conf.Binary
	}
	if configured != "" {
		return FirstFile([]string{machine.Expand(configured)})
	}
	return FirstFile(c.Candidates())
}

func ConfEnv[C BaseConv](c *Core[C]) map[string]string {
	out := map[string]string{}
	if c.Conf != nil && !c.Conf.Disabled {
		for k, v := range c.Conf.Env {
			out[k] = v
		}
	}
	return out
}

func ConfArgs[C BaseConv](c *Core[C]) []string {
	if c.Conf == nil || c.Conf.Disabled || len(c.Conf.Args) == 0 {
		return nil
	}
	return append([]string(nil), c.Conf.Args...)
}

func TurnEnv[C BaseConv](c *Core[C], extra map[string]string, role string, sup ...[2]string) []string {
	return machine.LaunchEnv(os.Environ(), c.Discarded, extra, role, sup...)
}

func SamePath(goos, x, y string) bool {
	x, y = filepath.Clean(x), filepath.Clean(y)
	if goos == "windows" {
		return strings.EqualFold(x, y)
	}
	return x == y
}

func ProjectRules[C BaseConv](c *Core[C]) machine.ProjectRules {
	return machine.ProjectRules{Home: c.Home, Goos: c.Goos, GitRoot: c.GitRoot, WorkRoot: c.WorkRoot,
		Real: machine.RealPath, Approved: c.Checked}
}

// One rule for every tool; never the home directory or a disk root.
func ChosenRepo[C BaseConv](c *Core[C], folder string) (mainTree, work string, err error) {
	p, err := machine.ResolveProject(folder, ProjectRules(c))
	if err != nil {
		return "", "", err
	}
	return p.Root, p.Work, nil
}

func Approved[C BaseConv](c *Core[C], repo string) error {
	if c.Trust == nil || !c.Trust(repo) {
		return contract.NewRefusal("project not approved for %s: %s is not under any confirmed root on this "+
			"machine; check its root (odea install --review, or the Machines view)", c.Tool, repo)
	}
	return machine.CheckProject(machine.Project{Root: repo}, c.Checked)
}

func LocalSession[C BaseConv](c *Core[C], ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	key := strings.TrimSpace(ref.SessionKey)
	if !c.KeyRe.MatchString(key) {
		return nil, &contract.No{Reason: c.Tool + " session without readable key"}
	}
	c.Mu.Lock()
	cv, ok := c.Convs[key]
	c.Mu.Unlock()
	if !ok {
		return nil, &contract.No{Reason: c.Tool + " conversation unknown to this connector (only spawned ones are tracked)"}
	}
	if cv.SpineTerminated() {
		return nil, &contract.No{Reason: c.Tool + " conversation ended by Odea"}
	}
	s := &contract.LocalSession{Tool: c.Tool, Key: key, Folder: cv.SpineFolder()}
	if ref.SessionID != nil {
		s.SessionID, s.WithSessionID = *ref.SessionID, true
	}
	return s, nil
}

func Checked[C BaseConv](c *Core[C], key string, cv C) (folder, bin, name string, ok bool, outcome int) {
	c.Mu.Lock()
	folder = cv.SpineFolder()
	sid := cv.SpineSID()
	code := cv.SpineCode()
	major := strings.TrimSpace(cv.SpineToolVersionMajor())
	pinnedBin := strings.TrimSpace(cv.SpineBinary())
	c.Mu.Unlock()
	if sid == 0 {
		sid = DeliveriesSID(c, key)
	}
	bin = resolveConversationBinary(c, major, pinnedBin)
	if bin == "" {
		msg := c.Tool + " not found, delivery deferred"
		if major != "" {
			msg = fmt.Sprintf("%s major %s is no longer installed on this machine, cannot resume conversation", c.Tool, major)
		}
		c.SpineJournal("conversation %s: %s", key, msg)
		c.TurnFailed(key, false, msg)
		return "", "", "", false, TurnFailed
	}
	mainTree, _, err := ChosenRepo(c, folder)
	if err != nil {
		return "", "", "", false, TurnRefused(c, key, err)
	}
	if err := Approved(c, mainTree); err != nil {
		c.SpineJournal("conversation %s: turn deferred, %v", key, err)
		c.TurnFailed(key, false, err.Error())
		return "", "", "", false, TurnFailed
	}
	name = code
	if name == "" {
		name = fmt.Sprint(sid)
	}
	return folder, bin, name, true, 0
}

func PreTurnChecked[C BaseConv](c *Core[C], key string) (cv C, folder, bin, name string, ok bool, outcome int) {
	cv, ok, outcome = PreTurn(c, key)
	if !ok {
		return cv, "", "", "", false, outcome
	}
	folder, bin, name, ok, outcome = Checked(c, key, cv)
	return cv, folder, bin, name, ok, outcome
}

func resolveConversationBinary[C BaseConv](core *Core[C], major, pinnedBin string) string {
	if major != "" && core.ResolveMajorBinary != nil {
		return core.ResolveMajorBinary(major)
	}
	if pinnedBin != "" {
		return FirstFile([]string{machine.Expand(pinnedBin)})
	}
	return Binary(core, "")
}

func Reply[C BaseConv](c *Core[C], cv C, f Facts) string {
	c.Mu.Lock()
	since := cv.SpineTurnSince()
	c.Mu.Unlock()
	return contract.JournalReply(f.Text, since, time.Now())
}
