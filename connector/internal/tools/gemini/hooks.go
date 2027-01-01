package gemini

// Antigravity CLI hooks, set `"odea"` in `~/.gemini/config/hooks.json`. Measured on agy 1.5.14: `PreToolUse` and `PostToolUse` use the grouped form
// `[{matcher, hooks}]`, the lifecycle events the flat form `[{type, command, timeout}]`. The file is shared: removal takes out our entries only, and deletes the file only if it held nothing else.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/hooks"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

type hooksCheckCache struct {
	valid   bool
	path    string
	binary  string
	exists  bool
	modTime time.Time
	size    int64
	inPlace bool
}

const geminiHookTimeout = 10

func GeminiHooks(bin string) []hooks.Hook {
	b := hooks.Quote(bin) + " shim " + Tool + " "
	return []hooks.Hook{
		{Event: "PreToolUse", Matcher: "run_command", Command: b + "pre-tool", Timeout: geminiHookTimeout},
		{Event: "PreInvocation", Command: b + "before-invocation", Timeout: geminiHookTimeout},
		{Event: "PostInvocation", Command: b + "after-invocation", Timeout: geminiHookTimeout},
	}
}

func geminiEntry(h hooks.Hook) *hooks.Object {
	o := hooks.NewObject()
	o.Set("type", hooks.StringNode("command"))
	o.Set("command", hooks.StringNode(h.Command))
	if h.Timeout > 0 {
		o.Set("timeout", hooks.IntNode(h.Timeout))
	}
	return o
}

func isGeminiGroup(evt string) bool {
	return evt == "PreToolUse" || evt == "PostToolUse"
}

func splitGeminiWanted(ev *hooks.Object, wanted []hooks.Hook) (groups, flats []hooks.Hook, err error) {
	for _, v := range wanted {
		if x, ok := ev.Get(v.Event); ok && !x.IsNull() {
			if _, ok := x.AsArray(); !ok {
				return nil, nil, fmt.Errorf("`%s` is not a list", v.Event)
			}
		}
		if isGeminiGroup(v.Event) {
			groups = append(groups, v)
		} else {
			flats = append(flats, v)
		}
	}
	return groups, flats, nil
}

func syncGeminiEvents(ev, evG, evP *hooks.Object) {
	for _, k := range ev.Keys() {
		src := evP
		if isGeminiGroup(k) {
			src = evG
		}
		if val, ok := src.Get(k); ok {
			ev.Set(k, val)
		} else {
			ev.Del(k)
		}
	}
	for _, src := range []*hooks.Object{evG, evP} {
		for _, k := range src.Keys() {
			if !ev.Has(k) {
				val, _ := src.Get(k)
				ev.Set(k, val)
			}
		}
	}
}

func geminiMerge(ev *hooks.Object, wanted []hooks.Hook, build func(hooks.Hook) *hooks.Object) error {
	groups, flats, err := splitGeminiWanted(ev, wanted)
	if err != nil {
		return err
	}
	evG, evP := hooks.NewObject(), hooks.NewObject()
	for _, k := range ev.Keys() {
		val, _ := ev.Get(k)
		if isGeminiGroup(k) {
			evG.Set(k, val)
		} else {
			evP.Set(k, val)
		}
	}
	if err := hooks.Merge(evG, groups, build); err != nil {
		return err
	}
	if err := hooks.MergeFlat(evP, flats, build, hooks.IsOurs, "timeout"); err != nil {
		return err
	}
	syncGeminiEvents(ev, evG, evP)
	return nil
}

func GeminiFile(configFolder string) hooks.ToolFile {
	return hooks.ToolFile{
		Name:    Tool,
		Path:    filepath.Join(configFolder, "hooks.json"),
		Factory: geminiEntry,
		Merge:   geminiMerge,
		Events: func(r *hooks.Object, create bool) (*hooks.Object, error) {
			return hooks.SubObject(r, "odea", create, nil)
		},
	}
}

func (a *Agent) configPath() string {
	if a.configFolder != "" {
		return a.configFolder
	}
	return filepath.Join(a.home, ".gemini", "config")
}

func (a *Agent) invalidateHooksCache() {
	a.hmu.Lock()
	a.hooksCheck = hooksCheckCache{}
	a.hmu.Unlock()
}

func (a *Agent) hooksInPlace() bool {
	var binary string
	if a.home != "" {
		goos := a.goos
		if goos == "" {
			goos = "linux"
		}
		binary = state.For(a.home, goos).Binary
	} else if ch, err := state.Here(); err == nil {
		binary = ch.Binary
	}
	if binary == "" {
		return false
	}
	cfgDir := a.configPath()
	path := filepath.Join(cfgDir, "hooks.json")
	st, err := os.Stat(path)
	exists := err == nil
	var modTime time.Time
	var size int64
	if exists {
		modTime = st.ModTime()
		size = st.Size()
	}
	a.hmu.Lock()
	c := a.hooksCheck
	if c.valid && c.path == path && c.binary == binary && c.exists == exists &&
		(!exists || (c.modTime.Equal(modTime) && c.size == size)) {
		a.hmu.Unlock()
		return c.inPlace
	}
	a.hmu.Unlock()

	inPlace := hooks.State(GeminiFile(cfgDir), GeminiHooks(binary)) == "in place"
	a.hmu.Lock()
	a.hooksCheck = hooksCheckCache{
		valid:   true,
		path:    path,
		binary:  binary,
		exists:  exists,
		modTime: modTime,
		size:    size,
		inPlace: inPlace,
	}
	a.hmu.Unlock()
	return inPlace
}

func (a *Agent) Install(binary string) (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	f := GeminiFile(a.configPath())
	line, err := f.InstallHooks(GeminiHooks(binary), ch.Backups)
	if err != nil {
		return "", err
	}
	_ = removeLegacyGeminiBatch(f.Path, ch.Backups)
	a.invalidateHooksCache()
	return line, nil
}

// legacyGeminiFile points to the pre-0.4.0 `"agora"` hook batch in
// `<configFolder>/hooks.json`.
func legacyGeminiFile(path string) hooks.ToolFile {
	return hooks.ToolFile{
		Name:    Tool,
		Path:    path,
		Factory: geminiEntry,
		Merge:   geminiMerge,
		Events: func(r *hooks.Object, create bool) (*hooks.Object, error) {
			return hooks.SubObject(r, "agora", false, nil)
		},
	}
}

func removeLegacyGeminiBatch(path, backups string) error {
	legacyFile := legacyGeminiFile(path)
	if _, err := legacyFile.InstallHooks(nil, backups); err != nil {
		return err
	}
	_, err := removeEmptyHookBatch(path, "agora", false)
	return err
}

func removeEmptyHookBatch(path, key string, deleteIfEmpty bool) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	root, err := hooks.ParseObject(b)
	if err != nil {
		return false, nil
	}
	rawBatch, ok := root.Get(key)
	if !ok {
		return false, nil
	}
	batch := rawBatch.AsObject()
	if batch == nil || batch.Len() > 0 {
		return false, nil
	}
	root.Del(key)
	if deleteIfEmpty && root.Len() == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		return true, nil
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := machine.WriteAtomic(path, []byte(root.Dumps(2)+"\n"), mode); err != nil {
		return false, err
	}
	return false, nil
}

func (a *Agent) Verify() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	f := GeminiFile(a.configPath())
	st := hooks.State(f, GeminiHooks(ch.Binary))
	if st == "none (tool not wired)" && legacyGeminiFile(f.Path).VerifyHooks(nil) != "" {
		return "incomplete (" + f.Path + ")", nil
	}
	return st, nil
}

func (a *Agent) Remove() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	f := GeminiFile(a.configPath())
	l, err := f.InstallHooks(nil, ch.Backups)
	if err != nil {
		return "", err
	}
	deleted, err := cleanAgoraBatch(f.Path)
	a.invalidateHooksCache()
	if err != nil {
		return "", err
	}
	if deleted {
		return fmt.Sprintf("hooks %s: removed, file deleted (%s)", f.Name, f.Path), nil
	}
	return l, nil
}

func cleanAgoraBatch(path string) (bool, error) {
	return removeEmptyHookBatch(path, "odea", true)
}

var _ contract.Hooks = (*Agent)(nil)
