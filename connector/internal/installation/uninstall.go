package installation

// `odea desinstaller [--tout]` detaches the served sessions, stops and removes the service,
// removes our hooks and link, then deletes ~/.odea except backups/ (--tout: all of it).
// The token is not revoked here: the user revokes the machine in the interface.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/sessionsecrets"
	"odea/connector/internal/state"
	"odea/connector/internal/tools"
	"odea/shared/apiv3"
)

type UninstallOptions struct {
	All     bool
	Output  io.Writer
	Machine contract.Machine
}

func Uninstall(o UninstallOptions) int {
	if o.Output == nil {
		o.Output = os.Stdout
	}
	say := func(format string, args ...any) { fmt.Fprintf(o.Output, format+"\n", args...) }
	c, err := state.Here()
	if err != nil {
		say("odea desinstaller : %v", err)
		return Refusal
	}
	say("Uninstalling Odea from this machine")
	for _, l := range detachSessions(c) {
		say("  %s", l)
	}
	saved := c.Backups
	if l, err := LocalService(o.Machine).Remove(saved); err != nil {
		say("  service : %v", err)
		return Refusal
	} else {
		say("  %s", l)
	}
	for _, out := range tools.All(o.Machine, nil, nil) {
		h, ok := out.(contract.Hooks)
		if !ok {
			continue
		}
		l, err := h.Remove()
		if err != nil {
			say("  hooks %s : %v", out.ShortName(), err)
			return Refusal
		}
		if l != "" {
			say("  %s", l)
		}
	}
	// An unreadable or malformed file only warns: the uninstall goes on. Only a failed write
	// after the backup is fatal.
	line, fatal := permissionFollowUp(RemoveMachinePermission(saved))
	if fatal != nil {
		say("  %s", fatal.Error())
		return Refusal
	}
	if line != "" {
		say("  %s", line)
	}
	for _, s := range toolSkills(tools.All(o.Machine, nil, nil)) {
		if l, err := RemoveMinimalSkill(s.Folder); err != nil {
			say("  skill odea %s : %v", s.Label, err)
		} else if l != "" {
			say("  %s", l)
		}
	}
	if l, err := RemoveLink(o.Machine, c.Binary); err != nil {
		say("  link: %v", err)
	} else {
		say("  %s", l)
	}
	notes, err := emptyDir(c, o.All)
	for _, n := range notes {
		say("  %s", n)
	}
	if err != nil {
		say("  ~/.odea : %v", err)
		return Refusal
	}
	if o.All {
		say("  %s removed", c.Folder)
	} else {
		say("  %s removed, except %s", c.Folder, c.Backups)
	}
	say("Done. The token was not revoked: revoke this machine in Odea's Machines view if it will not return.")
	return OK
}

func detachSessions(c state.Paths) []string {
	token := ReadToken(c.ExistingToken())
	raw, err := os.ReadFile(c.Deliveries)
	if token == "" || err != nil {
		return []string{"sessions: no served session to detach"}
	}
	var e struct {
		Sessions []struct {
			SessionID int64 `json:"session_id"`
		} `json:"sessions"`
	}
	if json.Unmarshal(raw, &e) != nil || len(e.Sessions) == 0 {
		return []string{"sessions: no served session to detach"}
	}
	conf, _ := readConf(c.Config)
	url := DefaultURL
	if conf != nil && conf.URL != "" {
		url = conf.URL
	}
	if url == "" {
		return []string{"sessions: Odea URL missing, detach skipped"}
	}
	cl := api.New(url, token)
	var secrets *sessionsecrets.Store
	if c.Secrets != "" {
		secrets = sessionsecrets.Open(sessionsecrets.Config{Path: c.Secrets})
	}
	var out []string
	for _, s := range e.Sessions {
		if s.SessionID == 0 {
			continue
		}
		cl.SessionSecret = ""
		if secrets != nil {
			if entry, ok, err := secrets.BySession(s.SessionID); err == nil && ok && !entry.Current.Empty() {
				cl.SessionSecret = apiv3.SessionSecret(entry.Current.Reveal())
			}
		}
		_, err := cl.Raw("DELETE", fmt.Sprintf("/api/v3/sessions/%d", s.SessionID),
			struct {
				Reason string `json:"reason"`
			}{Reason: "machine uninstalled (odea uninstall)"}, fmt.Sprint(s.SessionID))
		if err != nil {
			out = append(out, fmt.Sprintf("session %d: detach failed (%v)", s.SessionID, err))
		} else {
			out = append(out, fmt.Sprintf("session %d: detached", s.SessionID))
		}
	}
	return out
}

// Keeps backups/ unless --tout. On Windows the running binary is erased later (eraseLater).
func emptyDir(c state.Paths, all bool) ([]string, error) {
	var notes []string
	erase := func(p string) error {
		err := os.RemoveAll(p)
		if err == nil {
			return err
		}
		// Outside Windows nothing is erased later: the original error stays the right one.
		l, err2 := eraseLater(p)
		if err2 != nil {
			return err
		}
		notes = append(notes, l)
		return nil
	}
	if all {
		return notes, erase(c.Folder)
	}
	entries, err := os.ReadDir(c.Folder)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		p := filepath.Join(c.Folder, e.Name())
		if p == c.Backups || p == filepath.Join(c.Folder, "backups") || p == filepath.Join(c.Folder, "sauvegardes") {
			continue
		}
		if err := erase(p); err != nil {
			return notes, err
		}
	}
	return notes, nil
}
