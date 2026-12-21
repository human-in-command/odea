package hooks

// Pointer 2: the tools' hooks. What this file carries is generic to any tool
// whose settings have the form `[{matcher?, hooks: [{type, command, …}]}]`
// per event (Claude Code: `hooks.<Event>`; ZCode: `hooks.events.<Event>`):
// the merge follows that of `agora-install` — other settings and other hooks
// kept as they are (key order included), no duplicate, an already installed
// hook updated in place. What is specific to a tool (its events, the exact
// form of its entry, its file) lives in `tools/<tool>`.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
)

// Hook: a wanted entry.
type Hook struct {
	Event   string
	Matcher string // "": none
	Command string
	Timeout int // s; 0: the tool's own
}

var reOurs = regexp.MustCompile(`(?:\.odea[/\\]bin[/\\]odea|\.agora[/\\]bin[/\\]agora)(\.exe)?['"]? (cale|shim) `)

// IsOurs: does the command call the Go binary's hook shim?
func IsOurs(cmd string) bool { return reOurs.MatchString(cmd) }

var reShellSafe = regexp.MustCompile(`^[A-Za-z0-9/._+:@%=-]+$`)

// Quote: a path for a shell line (between single quotes if needed).
func Quote(p string) string {
	if reShellSafe.MatchString(p) {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// QuoteCmd: a path for a cmd.exe command line — always between double
// quotes, the only ones cmd understands (Quote's single quotes would be part
// of the program name there). A Windows path carries no `"`; if it did, it
// would be doubled.
func QuoteCmd(p string) string {
	return `"` + strings.ReplaceAll(p, `"`, `""`) + `"`
}

// QuoteFor: the quoting of the binary for the tool that runs the hook.
// `viaCmd`: the tool passes the command to cmd.exe on Windows (ZCode);
// otherwise its shell is POSIX everywhere (Claude Code, Cursor) and Quote
// stays in charge. Outside Windows, cmd is not involved.
func QuoteFor(p, goos string, viaCmd bool) string {
	if viaCmd && goos == "windows" {
		return QuoteCmd(p)
	}
	return Quote(p)
}

func orderedFromPy(o *pyjson.Object) (*orderedObj, error) {
	if o == nil {
		return nil, nil
	}
	b, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}
	return parseOrderedObj(b)
}

func pyFromOrdered(o *orderedObj) (*pyjson.Object, error) {
	if o == nil {
		return nil, nil
	}
	v, err := pyjson.Load([]byte(o.dumps(-1)))
	if err != nil {
		return nil, err
	}
	return pyjson.Obj(v), nil
}

func syncPyFromOrdered(dst *pyjson.Object, src *orderedObj) error {
	if dst == nil || src == nil {
		return nil
	}
	parsed, err := pyFromOrdered(src)
	if err != nil || parsed == nil {
		return err
	}
	for _, k := range dst.Keys() {
		dst.Del(k)
	}
	for _, k := range parsed.Keys() {
		dst.Set(k, parsed.Get(k))
	}
	return nil
}

func matcherOf(g *orderedObj) string {
	n, _ := g.get("matcher")
	s, _ := n.asString()
	return s
}

// Merge: puts the wanted hooks `voulus` into `ev` (the events object,
// modified in place), removes our extra entries. Error if the shape does not
// allow merging without breaking anything (nothing is then to be written).
func Merge(ev *pyjson.Object, wanted []Hook, build func(Hook) *pyjson.Object) error {
	return MergeMatching(ev, wanted, build, IsOurs)
}

// MergeMatching: Merge with the caller's own notion of "our entry" — a tool whose
// settings may hold our hooks installed from another binary path (or in the legacy
// `cale` form) recognizes them all, so exactly one entry per event remains.
func MergeMatching(ev *pyjson.Object, wanted []Hook, build func(Hook) *pyjson.Object, ours func(string) bool) error {
	typedEv, err := orderedFromPy(ev)
	if err != nil {
		return err
	}
	typedBuild := func(h Hook) *orderedObj {
		o, _ := orderedFromPy(build(h))
		return o
	}
	if err := mergeMatchingTyped(typedEv, wanted, typedBuild, ours); err != nil {
		return err
	}
	return syncPyFromOrdered(ev, typedEv)
}

func mergeMatchingTyped(ev *orderedObj, wanted []Hook, build func(Hook) *orderedObj, ours func(string) bool) error {
	if err := validateEventLists(ev, wanted); err != nil {
		return err
	}
	byEvent := map[string]*Hook{}
	for i := range wanted {
		byEvent[wanted[i].Event] = &wanted[i]
	}
	place := map[string]bool{}
	for _, evt := range ev.keys() {
		mergeEventGroups(ev, evt, byEvent[evt], place, build, ours)
	}
	appendMissingHooks(ev, wanted, place, build)
	return nil
}

func validateEventLists(ev *orderedObj, wanted []Hook) error {
	for _, v := range wanted {
		if x, ok := ev.get(v.Event); ok && !x.isNull() {
			if _, ok := x.asArray(); !ok {
				return fmt.Errorf("`%s` is not a list", v.Event)
			}
		}
	}
	return nil
}

func mergeEventGroups(ev *orderedObj, evt string, v *Hook, place map[string]bool, build func(Hook) *orderedObj, ours func(string) bool) {
	evNode, _ := ev.get(evt)
	groups, ok := evNode.asArray()
	if !ok {
		return // not a list: not ours, left as is
	}
	var guard []*jsonNode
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
		ev.del(evt)
		return
	}
	ev.set(evt, arrayNode(guard))
}

func mergeHookGroup(gv *jsonNode, v *Hook, evt string, place map[string]bool, build func(Hook) *orderedObj, ours func(string) bool) (keep, emptied bool) {
	g := gv.asObj()
	hooksNode, _ := g.get("hooks")
	hooksArr, hasHooks := hooksNode.asArray()
	if g == nil || !hasHooks {
		return true, false
	}
	var hooksL []*jsonNode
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
	g.set("hooks", arrayNode(hooksL))
	return true, false
}

func mergeHookEntry(hv *jsonNode, g *orderedObj, v *Hook, evt string, alone bool, place map[string]bool, build func(Hook) *orderedObj, ours func(string) bool) (*jsonNode, bool) {
	h := hv.asObj()
	cmdNode, _ := h.get("command")
	cmd, _ := cmdNode.asString()
	if h == nil || !ours(cmd) {
		return hv, false
	}
	if v == nil || place[evt] || (matcherOf(g) != v.Matcher && !alone) {
		return nil, true
	}
	// Updated here: the position is kept (the hook shim
	// before the other hooks of the same event, as today).
	if alone {
		setGroupMatcher(g, v.Matcher)
	}
	n := build(*v)
	for _, k := range h.keys() { // our extra settings (async…) kept
		if !n.has(k) && k != "timeout" {
			val, _ := h.get(k)
			n.set(k, val)
		}
	}
	place[evt] = true
	return objectNode(n), true
}

func setGroupMatcher(g *orderedObj, matcher string) {
	if matcher == "" {
		g.del("matcher")
		return
	}
	g.set("matcher", stringNode(matcher))
}

func appendMissingHooks(ev *orderedObj, wanted []Hook, place map[string]bool, build func(Hook) *orderedObj) {
	for _, v := range wanted {
		if place[v.Event] {
			continue
		}
		g := newOrderedObj()
		if v.Matcher != "" {
			g.set("matcher", stringNode(v.Matcher))
		}
		g.set("hooks", arrayNode([]*jsonNode{objectNode(build(v))}))
		var cur []*jsonNode
		if prev, ok := ev.get(v.Event); ok {
			cur, _ = prev.asArray()
		}
		ev.set(v.Event, arrayNode(append(cur, objectNode(g))))
	}
}

// -- the tools' files
// ---------------------------------------------------------------

// ToolFile: a tool settings file and the access to its events.
type ToolFile struct {
	Name    string // claude, zcode
	Path    string
	Factory func(Hook) *pyjson.Object
	// Events: the events object in the root (created if missing); nil
	// and an error if the shape is unexpected.
	Events func(root *pyjson.Object, create bool) (*pyjson.Object, error)
	// Merge: the merge specific to the shape of the tool's events (Cursor:
	// a flat list `[{command}]` per event); nil: Merge, the form
	// `[{matcher?, hooks: […]}]`.
	Merge func(ev *pyjson.Object, wanted []Hook, build func(Hook) *pyjson.Object) error
}

type toolFileTyped struct {
	Name    string
	Path    string
	Factory func(Hook) *orderedObj
	Events  func(root *orderedObj, create bool) (*orderedObj, error)
	Merge   func(ev *orderedObj, wanted []Hook, build func(Hook) *orderedObj) error
}

// SubObject: `r[cle]`, created (empty, or with `init`) if `creer` and
// missing.
func SubObject(r *pyjson.Object, key string, create bool, init func(*pyjson.Object)) (*pyjson.Object, error) {
	typedR, err := orderedFromPy(r)
	if err != nil {
		return nil, err
	}
	var typedInit func(*orderedObj)
	if init != nil {
		typedInit = func(o *orderedObj) {
			po, _ := pyFromOrdered(o)
			init(po)
			if converted, err := orderedFromPy(po); err == nil && converted != nil {
				o.fields = converted.fields
			}
		}
	}
	sub, err := subObjectTyped(typedR, key, create, typedInit)
	if err != nil {
		return nil, err
	}
	if err := syncPyFromOrdered(r, typedR); err != nil {
		return nil, err
	}
	if sub == nil {
		return nil, nil
	}
	// Return the live child object inside r so in-place mutations affect r.
	if existing := pyjson.Obj(r.Get(key)); existing != nil {
		return existing, nil
	}
	return pyFromOrdered(sub)
}

func subObjectTyped(r *orderedObj, key string, create bool, init func(*orderedObj)) (*orderedObj, error) {
	v, ok := r.get(key)
	if !ok || v.isNull() {
		if !create {
			return nil, nil
		}
		o := newOrderedObj()
		if init != nil {
			init(o)
		}
		r.set(key, objectNode(o))
		return o, nil
	}
	o := v.asObj()
	if o == nil {
		return nil, fmt.Errorf("`%s` is not an object", key)
	}
	return o, nil
}

// ErrUnreadable: a settings file that is not a JSON object.
var ErrUnreadable = errors.New("unreadable settings")

func readSettingsTyped(path string) (*orderedObj, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return newOrderedObj(), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if strings.TrimSpace(string(b)) == "" {
		return newOrderedObj(), true, nil
	}
	o, err := parseOrderedObj(b)
	if err != nil || o == nil {
		return nil, true, fmt.Errorf("%w: %s is not a valid JSON object, nothing written", ErrUnreadable, path)
	}
	return o, true, nil
}

func (f ToolFile) asTyped() toolFileTyped {
	return toolFileTyped{
		Name: f.Name,
		Path: f.Path,
		Factory: func(h Hook) *orderedObj {
			if f.Factory == nil {
				return nil
			}
			o, _ := orderedFromPy(f.Factory(h))
			return o
		},
		Events: func(root *orderedObj, create bool) (*orderedObj, error) {
			pyRoot, err := pyFromOrdered(root)
			if err != nil {
				return nil, err
			}
			pyEv, err := f.Events(pyRoot, create)
			if err != nil {
				return nil, err
			}
			updated, err := orderedFromPy(pyRoot)
			if err != nil {
				return nil, err
			}
			root.fields = updated.fields
			if pyEv == nil {
				return nil, nil
			}
			// If f.Events returned a child inside pyRoot, find the matching
			// orderedObj node inside root, or convert directly.
			if node, ok := findChildObj(root, pyRoot, pyEv); ok {
				return node, nil
			}
			return orderedFromPy(pyEv)
		},
		Merge: func(ev *orderedObj, wanted []Hook, build func(Hook) *orderedObj) error {
			if f.Merge == nil {
				return mergeMatchingTyped(ev, wanted, build, IsOurs)
			}
			pyEv, err := pyFromOrdered(ev)
			if err != nil {
				return err
			}
			if err := f.Merge(pyEv, wanted, f.Factory); err != nil {
				return err
			}
			updated, err := orderedFromPy(pyEv)
			if err != nil {
				return err
			}
			ev.fields = updated.fields
			return nil
		},
	}
}

func findChildObj(root *orderedObj, pyRoot, target *pyjson.Object) (*orderedObj, bool) {
	if pyRoot == target {
		return root, true
	}
	for _, k := range pyRoot.Keys() {
		child := pyjson.Obj(pyRoot.Get(k))
		if child == nil {
			continue
		}
		node, ok := root.get(k)
		if !ok || node.asObj() == nil {
			continue
		}
		if found, ok := findChildObj(node.asObj(), child, target); ok {
			return found, true
		}
	}
	return nil, false
}

// InstallHooks: merges `voulus` (empty: remove our hooks) into the file, a
// backup before any write, nothing written if nothing changes. Returns what
// was done (one line).
func (f ToolFile) InstallHooks(wanted []Hook, backups string) (string, error) {
	return f.asTyped().installHooks(wanted, backups)
}

func (f toolFileTyped) installHooks(wanted []Hook, backups string) (string, error) {
	r, exists, err := readSettingsTyped(f.Path)
	if err != nil {
		return "", err
	}
	if !exists && len(wanted) == 0 {
		return fmt.Sprintf("hooks %s: nothing to remove (%s missing)", f.Name, f.Path), nil
	}
	before := r.dumps(2)
	ev, err := f.Events(r, len(wanted) > 0)
	if err != nil {
		return "", fmt.Errorf("%s: %v; nothing written", f.Path, err)
	}
	if ev != nil {
		if f.Merge != nil {
			err = f.Merge(ev, wanted, f.Factory)
		} else {
			err = mergeMatchingTyped(ev, wanted, f.Factory, IsOurs)
		}
		if err != nil {
			return "", fmt.Errorf("%s: %v; nothing written", f.Path, err)
		}
	}
	after := r.dumps(2)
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

// VerifyHooks: "" if the wanted hooks are all in place, otherwise what is
// missing.
func (f ToolFile) VerifyHooks(wanted []Hook) string {
	return f.asTyped().verifyHooks(wanted)
}

func (f toolFileTyped) verifyHooks(wanted []Hook) string {
	r, exists, err := readSettingsTyped(f.Path)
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
	copied := r.dumps(2)
	if f.Merge != nil {
		err = f.Merge(ev, wanted, f.Factory)
	} else {
		err = mergeMatchingTyped(ev, wanted, f.Factory, IsOurs)
	}
	if err != nil {
		return err.Error()
	}
	if r.dumps(2) != copied {
		return "hooks need to be reinstalled in " + f.Path
	}
	return ""
}

// State: the summary line of a hooks file (`odea install`, the pointers):
// "in place", "<path> missing", "none (tool not wired)", or "incomplete
// (<path>)".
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
