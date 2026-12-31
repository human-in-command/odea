package hooks

// Generic merge of hooks into a tool's settings, as agora-install did: other settings
// and hooks stay as they are, key order included.

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"odea/connector/internal/machine"
)

type Hook struct {
	Event   string
	Matcher string
	Command string
	Timeout int
}

var reOurs = regexp.MustCompile(`(?:\.odea[/\\]bin[/\\]odea|\.agora[/\\]bin[/\\]agora)(\.exe)?['"]? (cale|shim) `)

func IsOurs(cmd string) bool { return reOurs.MatchString(cmd) }

var reShellSafe = regexp.MustCompile(`^[A-Za-z0-9/._+:@%=-]+$`)

func Quote(p string) string {
	if reShellSafe.MatchString(p) {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// Always double quotes: cmd.exe understands only those (single quotes would become
// part of the program name). A Windows path has no double quote; if one did, it
// would be doubled.
func QuoteCmd(p string) string {
	return `"` + strings.ReplaceAll(p, `"`, `""`) + `"`
}

// ZCode passes the hook through cmd.exe on Windows; Claude Code and Cursor use a
// POSIX shell everywhere, so Quote applies to them.
func QuoteFor(p, goos string, viaCmd bool) string {
	if viaCmd && goos == "windows" {
		return QuoteCmd(p)
	}
	return Quote(p)
}

func matcherOf(g *Object) string {
	n, _ := g.Get("matcher")
	s, _ := n.AsString()
	return s
}

func Merge(ev *Object, wanted []Hook, build func(Hook) *Object) error {
	return MergeMatching(ev, wanted, build, IsOurs)
}

// MergeMatching: Merge with the caller's own notion of "our entry" — a tool whose
// settings may hold our hooks installed from another binary path (or in the legacy
// `cale` form) recognizes them all, so exactly one entry per event remains.
func MergeMatching(ev *Object, wanted []Hook, build func(Hook) *Object, ours func(string) bool) error {
	if err := validateEventLists(ev, wanted); err != nil {
		return err
	}
	byEvent := map[string]*Hook{}
	for i := range wanted {
		byEvent[wanted[i].Event] = &wanted[i]
	}
	place := map[string]bool{}
	for _, evt := range ev.Keys() {
		mergeEventGroups(ev, evt, byEvent[evt], place, build, ours)
	}
	appendMissingHooks(ev, wanted, place, build)
	return nil
}

func MergeFlat(ev *Object, wanted []Hook, build func(Hook) *Object, ours func(string) bool, skipExtra ...string) error {
	if err := validateEventLists(ev, wanted); err != nil {
		return err
	}
	if ours == nil {
		ours = IsOurs
	}
	byEvent := map[string]*Hook{}
	for i := range wanted {
		byEvent[wanted[i].Event] = &wanted[i]
	}
	placed := map[string]bool{}
	for _, evt := range ev.Keys() {
		mergeFlatEvent(ev, evt, byEvent[evt], placed, build, ours, skipExtra)
	}
	for _, v := range wanted {
		if !placed[v.Event] {
			var cur []*Node
			if prev, ok := ev.Get(v.Event); ok {
				cur, _ = prev.AsArray()
			}
			ev.Set(v.Event, ArrayNode(append(cur, ObjectNode(build(v)))))
		}
	}
	return nil
}

func mergeFlatEvent(ev *Object, evt string, v *Hook, placed map[string]bool, build func(Hook) *Object, ours func(string) bool, skipExtra []string) {
	evNode, _ := ev.Get(evt)
	items, ok := evNode.AsArray()
	if !ok {
		return // not a list: not ours, left as is
	}
	var guard []*Node
	touched := false
	for _, x := range items {
		o := x.AsObject()
		cmdNode, _ := o.Get("command")
		cmd, _ := cmdNode.AsString()
		if o == nil || !ours(cmd) {
			guard = append(guard, x)
			continue
		}
		touched = true
		if v != nil && !placed[evt] {
			n := build(*v)
			for _, k := range o.Keys() {
				if !n.Has(k) && !slices.Contains(skipExtra, k) {
					val, _ := o.Get(k)
					n.Set(k, val)
				}
			}
			guard = append(guard, ObjectNode(n))
			placed[evt] = true
		}
	}
	if !touched {
		return
	}
	if len(guard) == 0 {
		ev.Del(evt)
		return
	}
	ev.Set(evt, ArrayNode(guard))
}

func validateEventLists(ev *Object, wanted []Hook) error {
	for _, v := range wanted {
		if x, ok := ev.Get(v.Event); ok && !x.IsNull() {
			if _, ok := x.AsArray(); !ok {
				return fmt.Errorf("`%s` is not a list", v.Event)
			}
		}
	}
	return nil
}

func mergeEventGroups(ev *Object, evt string, v *Hook, place map[string]bool, build func(Hook) *Object, ours func(string) bool) {
	evNode, _ := ev.Get(evt)
	groups, ok := evNode.AsArray()
	if !ok {
		return // not a list: not ours, left as is
	}
	var guard []*Node
	empty := false
	for _, gv := range groups {
		keep, emptied := mergeHookGroup(gv, v, evt, place, build, ours)
		if emptied {
			empty = true
		}
		if keep {
			guard = append(guard, gv)
		}
	}
	if empty && len(guard) == 0 {
		ev.Del(evt)
		return
	}
	ev.Set(evt, ArrayNode(guard))
}

func mergeHookGroup(gv *Node, v *Hook, evt string, place map[string]bool, build func(Hook) *Object, ours func(string) bool) (keep, emptied bool) {
	g := gv.AsObject()
	hooksNode, _ := g.Get("hooks")
	hooksArr, hasHooks := hooksNode.AsArray()
	if g == nil || !hasHooks {
		return true, false
	}
	var hooksL []*Node
	touched := false
	alone := len(hooksArr) == 1
	for _, hv := range hooksArr {
		kept, hit := mergeHookEntry(hv, g, v, evt, alone, place, build, ours)
		if hit {
			touched = true
		}
		if kept != nil {
			hooksL = append(hooksL, kept)
		}
	}
	if !touched {
		return true, false
	}
	if len(hooksL) == 0 {
		return false, true
	}
	g.Set("hooks", ArrayNode(hooksL))
	return true, false
}

func mergeHookEntry(hv *Node, g *Object, v *Hook, evt string, alone bool, place map[string]bool, build func(Hook) *Object, ours func(string) bool) (*Node, bool) {
	h := hv.AsObject()
	cmdNode, _ := h.Get("command")
	cmd, _ := cmdNode.AsString()
	if h == nil || !ours(cmd) {
		return hv, false
	}
	if v == nil || place[evt] || (matcherOf(g) != v.Matcher && !alone) {
		return nil, true
	}
	// Updated in place: the shim keeps its position, before the other hooks of the same event.
	if alone {
		setGroupMatcher(g, v.Matcher)
	}
	n := build(*v)
	for _, k := range h.Keys() {
		if !n.Has(k) && k != "timeout" {
			val, _ := h.Get(k)
			n.Set(k, val)
		}
	}
	place[evt] = true
	return ObjectNode(n), true
}

func setGroupMatcher(g *Object, matcher string) {
	if matcher == "" {
		g.Del("matcher")
		return
	}
	g.Set("matcher", StringNode(matcher))
}

func appendMissingHooks(ev *Object, wanted []Hook, place map[string]bool, build func(Hook) *Object) {
	for _, v := range wanted {
		if place[v.Event] {
			continue
		}
		g := NewObject()
		if v.Matcher != "" {
			g.Set("matcher", StringNode(v.Matcher))
		}
		g.Set("hooks", ArrayNode([]*Node{ObjectNode(build(v))}))
		var cur []*Node
		if prev, ok := ev.Get(v.Event); ok {
			cur, _ = prev.AsArray()
		}
		ev.Set(v.Event, ArrayNode(append(cur, ObjectNode(g))))
	}
}

type ToolFile struct {
	Name    string
	Path    string
	Factory func(Hook) *Object
	Events  func(root *Object, create bool) (*Object, error)
	Merge   func(ev *Object, wanted []Hook, build func(Hook) *Object) error
}

func SubObject(r *Object, key string, create bool, init func(*Object)) (*Object, error) {
	v, ok := r.Get(key)
	if !ok || v.IsNull() {
		if !create {
			return nil, nil
		}
		o := NewObject()
		if init != nil {
			init(o)
		}
		r.Set(key, ObjectNode(o))
		return o, nil
	}
	o := v.AsObject()
	if o == nil {
		return nil, fmt.Errorf("`%s` is not an object", key)
	}
	return o, nil
}

var ErrUnreadable = errors.New("unreadable settings")

func readSettings(path string) (*Object, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewObject(), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if strings.TrimSpace(string(b)) == "" {
		return NewObject(), true, nil
	}
	o, err := ParseObject(b)
	if err != nil || o == nil {
		return nil, true, fmt.Errorf("%w: %s is not a valid JSON object, nothing written", ErrUnreadable, path)
	}
	return o, true, nil
}

func (f ToolFile) InstallHooks(wanted []Hook, backups string) (string, error) {
	r, exists, err := readSettings(f.Path)
	if err != nil {
		return "", err
	}
	if !exists && len(wanted) == 0 {
		return fmt.Sprintf("hooks %s: nothing to remove (%s missing)", f.Name, f.Path), nil
	}
	before := r.Dumps(2)
	ev, err := f.Events(r, len(wanted) > 0)
	if err != nil {
		return "", fmt.Errorf("%s: %v; nothing written", f.Path, err)
	}
	if ev != nil {
		if f.Merge != nil {
			err = f.Merge(ev, wanted, f.Factory)
		} else {
			err = Merge(ev, wanted, f.Factory)
		}
		if err != nil {
			return "", fmt.Errorf("%s: %v; nothing written", f.Path, err)
		}
	}
	after := r.Dumps(2)
	if after == before {
		if len(wanted) == 0 {
			return fmt.Sprintf("hooks %s: none, nothing to remove (%s)", f.Name, f.Path), nil
		}
		return fmt.Sprintf("hooks %s: already in place (%s)", f.Name, f.Path), nil
	}
	saved := ""
	if exists {
		if saved, err = machine.Backup(f.Path, backups); err != nil {
			return "", fmt.Errorf("cannot back up %s (%v): nothing written", f.Path, err)
		}
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(f.Path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := machine.WriteAtomic(f.Path, []byte(after+"\n"), mode); err != nil {
		return "", err
	}
	what := "installed"
	if len(wanted) == 0 {
		what = "removed"
	}
	l := fmt.Sprintf("hooks %s: %s (%s)", f.Name, what, f.Path)
	if saved != "" {
		l += ", backup " + saved
	}
	return l, nil
}

func (f ToolFile) VerifyHooks(wanted []Hook) string {
	r, exists, err := readSettings(f.Path)
	if err != nil {
		return err.Error()
	}
	if !exists {
		return f.Path + " absent"
	}
	ev, err := f.Events(r, false)
	if err != nil {
		return err.Error()
	}
	if ev == nil {
		if len(wanted) == 0 {
			return ""
		}
		return "no hooks in " + f.Path
	}
	copied := r.Dumps(2)
	if f.Merge != nil {
		err = f.Merge(ev, wanted, f.Factory)
	} else {
		err = Merge(ev, wanted, f.Factory)
	}
	if err != nil {
		return err.Error()
	}
	if r.Dumps(2) != copied {
		return "hooks need to be reinstalled in " + f.Path
	}
	return ""
}

func State(f ToolFile, wanted []Hook) string {
	switch {
	case !machine.IsRegularFile(f.Path):
		return f.Path + " missing"
	case f.VerifyHooks(wanted) == "":
		return "in place"
	case f.VerifyHooks(nil) == "":
		return "none (tool not wired)"
	default:
		return "incomplete (" + f.Path + ")"
	}
}
