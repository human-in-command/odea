package connector

// Hooks are only set at odea installer: a tool whose settings file is missing (ZCode on Windows: ~/.zcode/cli/config.json) or whose hooks are badly quoted declared no session.
// The connector repairs them at startup, after each update, and when the owner confirms a tool.

import (
	"fmt"

	"odea/connector/internal/contract"
	"odea/connector/internal/incidents"
	"odea/connector/internal/state"
)

// Writes only for tools the owner confirmed, and only where hooks are missing or quoted differently: a backup comes before any write, foreign hooks stay (hooks.Merge).
// A tool still to confirm, or excluded, is left alone: nothing is written to its settings without the owner's choice; removal stays with installation.
func (c *Connector) RepairHooks() []string {
	c.hooksMu.Lock()
	defer c.hooksMu.Unlock()
	lines := c.renameFormerHooks()
	confirmed := c.confirmedTools()
	c.hookedTools = confirmed
	return append(lines, c.repairHooks("repaired at startup", func(name string) bool { return confirmed[name] })...)
}

// Rewrites the former hook event names for every tool, confirmed or not: nothing is added and no foreign hook is touched.
// A file that cannot be written is only reported: the shims still accept the former names. Called with hooksMu held.
func (c *Connector) renameFormerHooks() []string {
	var lines []string
	for _, o := range c.Tools {
		f, ok := o.(contract.FormerHooks)
		if !ok {
			continue
		}
		n, err := f.RenameFormerHooks()
		if err != nil {
			msg := fmt.Sprintf("hooks %s: former event names not rewritten (%v)", o.Name(), err)
			lines = append(lines, msg)
			incidents.Report(incidents.Incident{
				Kind:     incidents.KindHookFailure,
				Severity: incidents.SeverityWarning,
				Tool:     o.Name(),
				Message:  msg,
			})
			continue
		}
		if n > 0 {
			lines = append(lines, fmt.Sprintf("hooks %s: %d former event name(s) rewritten", o.Name(), n))
		}
	}
	return lines
}

func (c *Connector) HookConfirmedTools() []string {
	if !c.HooksOnConfirm {
		return nil
	}
	c.hooksMu.Lock()
	defer c.hooksMu.Unlock()
	confirmed, before := c.confirmedTools(), c.hookedTools
	c.hookedTools = confirmed
	fresh := func(name string) bool { return confirmed[name] && !before[name] }
	for name := range confirmed {
		if fresh(name) {
			return c.repairHooks("set on confirmation", fresh)
		}
	}
	return nil
}

func (c *Connector) confirmedTools() map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]bool{}
	for name, st := range c.states {
		if st == "confirmed" && c.installations[name] != nil {
			out[name] = true
		}
	}
	return out
}

// Called with hooksMu held.
func (c *Connector) repairHooks(done string, selected func(name string) bool) []string {
	var lines []string
	var join []contract.Joins
	defer func() {
		// The repaired hooks first: joining sees their fingerprint of today.
		for _, r := range join {
			r.Join()
		}
	}()
	for _, o := range c.Tools {
		h, ok := o.(contract.Hooks)
		if !ok || !selected(o.Name()) {
			continue
		}
		if r, ok := o.(contract.Joins); ok {
			join = append(join, r)
		}
		before, err := h.Verify()
		if err != nil {
			msg := fmt.Sprintf("hooks %s: verification failed (%v)", o.Name(), err)
			lines = append(lines, msg)
			incidents.Report(incidents.Incident{
				Kind:     incidents.KindHookFailure,
				Severity: incidents.SeverityError,
				Tool:     o.Name(),
				Message:  msg,
			})
			continue
		}
		if before == "in place" {
			continue
		}
		ch, err := state.Here()
		if err != nil {
			msg := fmt.Sprintf("hooks %s: machine binary not found (%v)", o.Name(), err)
			lines = append(lines, msg)
			incidents.Report(incidents.Incident{
				Kind:     incidents.KindHookFailure,
				Severity: incidents.SeverityError,
				Tool:     o.Name(),
				Message:  msg,
			})
			continue
		}
		l, err := h.Install(ch.Binary)
		if err != nil {
			msg := fmt.Sprintf("hooks %s: %s, repair failed (%v)", o.Name(), before, err)
			lines = append(lines, msg)
			incidents.Report(incidents.Incident{
				Kind:     incidents.KindHookFailure,
				Severity: incidents.SeverityError,
				Tool:     o.Name(),
				Message:  msg,
			})
			continue
		}
		lines = append(lines, fmt.Sprintf("hooks %s: %s; %s — %s", o.Name(), before, done, l))
	}
	return lines
}
