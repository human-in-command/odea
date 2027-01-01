package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/cmdusage"
	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/state"
	"odea/shared/apiv3"
)

const Version = "1"

// Settings (agora_local.py).
const (
	FreshSessionsS  = 5 * time.Second
	SessionsRereadS = 1 * time.Second
	CallS           = 30 * time.Second // timeout of a call to Odea
)

// APICall: Odea's API with the machine's token, the answer as received;
// `alias`: the retired command name used, `session`: 0 for none.
type APICall func(alias, method, path string, body any, session int64) (json.RawMessage, error)

// Signal: a hook shim signal (`start`, `off`…), (raw JSON signal, peer pid) →
// the raw JSON response.
type Signal func(signal json.RawMessage, pid int, aPID bool) ([]byte, error)

// Service: what the handling of a command needs (formerly the fields of
// `ServeurLocal`).
type Service struct {
	API     APICall
	Machine contract.Machine
	Tools   []contract.Tool
	Grammar *grammar.Grammar
	Journal func(string)
	// ToolState: the state the user chose for the tool (`excluded`: refused).
	ToolState func(tool string) string
	Signals   map[string]Signal
	// Download: abinary GET on behalf of a session (`odea attachment`); nil:
	// the command answers that it is unavailable.
	Download          func(path string, session int64) (*api.File, error)
	DownloadWithAlias func(alias, path string, session int64) (*api.File, error)
	// Deposit: abinary POST on behalf of a session (`odea attach`); nil:
	// the command answers that it is unavailable.
	Deposit          func(path string, bytesList []byte, session int64) (json.RawMessage, error)
	DepositWithAlias func(alias, path string, bytesList []byte, session int64) (json.RawMessage, error)
	// BinaryVersion: the version of the binary, said by the ping in
	// "version" ("": nothing, the response of the Python witness).
	// "connector" remains the version of the local socket (0.1.39 had read
	// it as that of the binary).
	BinaryVersion string
	// Wakeup: the wake-up (and permissions) lines the connector would say
	// about this session now — `odea welcome` adds them, like the hook; nil:
	// nothing.
	Wakeup func(session int64) []string
	// FrenchUse: the file counting the French command words still typed
	// ("": not counted).
	FrenchUse string
	// BlockVersionsFile: path to persist per-session block version cache
	// ("": in-memory only).
	BlockVersionsFile string
	// Usage: the totals of the commands served (nil: not counted).
	Usage *cmdusage.Collector
	// Catalog: shared model catalog reader for context window resolution.
	Catalog contract.CatalogReader
	// Protection checks whether a session is protected and returns its proof (#1641).
	Protection local.Protection
	Location   func() *time.Location

	mu         sync.Mutex
	sessions   []local.SessionEntry
	sessionsAt time.Time
	blockCache *BlockVersionCache
}

func (sv *Service) versionsCache() *BlockVersionCache {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.blockCache == nil {
		sv.blockCache = NewBlockVersionCache(sv.BlockVersionsFile)
	}
	return sv.blockCache
}

// legacyAliasInfo returns the X-Odea-Alias header value and stderr hint line
// for retired document/file commands.
func legacyAliasInfo(name string, args A) (aliasName, hint string) {
	op := args.String("operation")
	switch name {
	case "deposit":
		if args.Has("replaces") {
			return "deposit", "→ new name: odea doc edit <thread> <n>"
		}
		return "deposit", "→ new name: odea doc new <thread> \"<title>\" --ready"
	case "documents":
		return "documents", "→ new name: odea doc <thread>"
	case "document":
		return "document", "→ new name: odea doc <thread> <n>"
	case "deck", "travail":
		switch op {
		case "open":
			return name, "→ new name: odea doc new <thread> \"<title>\" --ready"
		case "list":
			return name, "→ new name: odea doc <thread>"
		default:
			return name, "→ new name: odea doc <thread> <n>"
		}
	case "block":
		switch op {
		case "add":
			return "block", "→ new name: odea doc add <thread> <n>"
		case "edit":
			return "block", "→ new name: odea doc edit <thread> <n>.<block>"
		case "read":
			return "block", "→ new name: odea doc <thread> <n>.<block>"
		case "archive":
			return "block", "→ new name: odea doc archive <thread> <n>.<block>"
		case "restore":
			return "block", "→ new name: odea doc restore <thread> <n>.<block>"
		case "remark", "resolve", "reopen":
			return "block", "→ new name: odea doc reply <thread> <n>.<block>"
		case "propose":
			return "", ""
		default:
			return "block", "→ new name: odea doc"
		}
	case "attach":
		return "attach", "→ new name: odea write <thread> --file <path> + text"
	case "attachment":
		return "attachment", "→ new name: odea file <thread> <n>"
	case "archive-file", "delete-file":
		return name, "→ new name: odea doc archive / odea file archive"
	case "restore-file":
		return "restore-file", "→ new name: odea doc restore / odea file restore"
	case "archive-document":
		return "archive-document", "→ new name: odea doc archive <thread> <n>"
	case "restore-document":
		return "restore-document", "→ new name: odea doc restore <thread> <n>"
	case "pin-document":
		return "pin-document", "→ new name: odea doc pin <thread> <n>"
	case "unpin-document":
		return "unpin-document", "→ new name: odea doc unpin <thread> <n>"
	case "display":
		return "display", "→ new name: odea doc"
	default:
		return "", ""
	}
}

func (sv *Service) journal(m string) {
	if sv.Journal != nil {
		sv.Journal(m)
	}
}

// Sessions follows `ServeurLocal.sessions`: the machine's open sessions,
// kept if younger than `freshList`.
func (sv *Service) Sessions(freshList time.Duration) ([]local.SessionEntry, error) {
	sv.mu.Lock()
	if !sv.sessionsAt.IsZero() && time.Since(sv.sessionsAt) <= freshList {
		s := sv.sessions
		sv.mu.Unlock()
		return s, nil
	}
	sv.mu.Unlock()
	r, err := sv.API("", "GET", "/api/v3/connector/sessions", nil, 0)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Sessions []json.RawMessage `json:"sessions"`
	}
	_ = decodeRawJSON(bytes.TrimSpace(r), &envelope)
	readOnes := make([]local.SessionEntry, 0, len(envelope.Sessions))
	for _, rawItem := range envelope.Sessions {
		var entry local.SessionEntry
		if json.Unmarshal(rawItem, &entry) == nil {
			readOnes = append(readOnes, entry)
		}
	}
	sv.mu.Lock()
	sv.sessions, sv.sessionsAt = readOnes, time.Now()
	sv.mu.Unlock()
	return readOnes, nil
}

// Identifier resolves the caller and enforces shell proof for protected sessions (#1641).
func (sv *Service) Identifier(pid int, aPID bool, hints map[string]string, explicit string) (*local.Identification, error) {
	var asc []int
	if aPID {
		asc = local.Ancestry(sv.Machine, pid, local.MaxAncestry)
	}
	id, err := sv.pick(asc, hints, explicit)
	if err != nil {
		return nil, err
	}
	if err := local.CheckCaller(id, asc, hints, sv.Machine, sv.Tools, sv.Protection); err != nil {
		return nil, err
	}
	return id, nil
}

func (sv *Service) pick(asc []int, hints map[string]string, explicit string) (*local.Identification, error) {
	proc := local.ToolProcesses(sv.Tools)
	sessions, err := sv.sessionsListing(hints["ODEA_SESSION_ID"])
	if err != nil {
		return nil, err
	}
	id, err := local.Pick(asc, proc, sessions, sv.Tools, hints, explicit)
	var rl *local.LocalRefusal
	if errors.As(err, &rl) {
		sessions, err = sv.Sessions(SessionsRereadS)
		if err != nil {
			return nil, err
		}
		return local.Pick(asc, proc, sessions, sv.Tools, hints, explicit)
	}
	return id, err
}

func (sv *Service) sessionsListing(declared string) ([]local.SessionEntry, error) {
	sessions, err := sv.Sessions(FreshSessionsS)
	number, notNumber := strconv.ParseInt(strings.TrimSpace(declared), 10, 64)
	if err != nil || notNumber != nil || lineOfSession(sessions, number) != nil {
		return sessions, err
	}
	return sv.Sessions(0)
}

// Hint follows `_indice`: what Odea says in routes, said again as a
// command. The thread without a goal is no longer a refusal on Odea's side
// (a reminder, printed by Reminders): only the unread messages remain.
func Hint(e *api.Refusal, args A) string {
	thread := args.String("thread")
	if thread == "" {
		return ""
	}
	if e.ErrorName == "not_received" {
		return " (odea read " + thread + " --new, then write again)"
	}
	return ""
}

func typeLabel(err error) string {
	var eg *OperationError
	if errors.As(err, &eg) {
		return eg.Type
	}
	return fmt.Sprintf("%T", err)
}

// Handle serves a raw JSON command request on the local socket and returns
// the encoded JSON response `{v, code, output, notes}`. Does not panic.
func (sv *Service) Handle(raw []byte, pid int, aPID bool) []byte {
	u, start := &use{}, time.Now()
	out, code := sv.handle(raw, pid, aPID, u)
	sv.count(u, code, time.Since(start))
	return out
}

type handleRequest struct {
	V       strictInt                 `json:"v"`
	RawV    json.RawMessage           `json:"-"`
	Command json.RawMessage           `json:"command"`
	Signal  json.RawMessage           `json:"signal"`
	Args    json.RawMessage           `json:"args"`
	French  laxSlice[json.RawMessage] `json:"french"`
	Body    json.RawMessage           `json:"body"`
	Hints   json.RawMessage           `json:"hints"`
	Session laxString                 `json:"session"`
	Tmp     laxString                 `json:"tmp"`
	Cwd     laxString                 `json:"cwd"`
	JSON    laxBool                   `json:"json"`
}

func extractHandleHints(rawHints map[string]json.RawMessage, allowed []string) map[string]string {
	hints := map[string]string{}
	for _, k := range allowed {
		raw, ok := rawHints[k]
		if !ok {
			continue
		}
		b := bytes.TrimSpace(raw)
		if len(b) == 0 || bytes.Equal(b, []byte("null")) {
			continue
		}
		var sv string
		if b[0] == '"' {
			if json.Unmarshal(b, &sv) != nil {
				continue
			}
		} else {
			var n strictInt
			if json.Unmarshal(b, &n) != nil {
				continue
			}
			v, ok := n.Int64()
			if !ok {
				continue
			}
			sv = strconv.FormatInt(v, 10)
		}
		if local.StripPy(sv) != "" {
			hints[k] = sv
		}
	}
	return hints
}

func (sv *Service) buildOperations(ident *local.Identification, aliasName string) *Operations {
	g := sv.Grammar
	gs := NewOnes(func(meth, path string, body any) (json.RawMessage, error) {
		return sv.API(aliasName, meth, path, body, ident.SessionID)
	}, ident, g)
	gs.blockCache = sv.versionsCache()
	gs.location = sv.Location
	if sv.Download != nil || sv.DownloadWithAlias != nil {
		gs.download = func(path string) (*api.File, error) {
			if aliasName != "" && sv.DownloadWithAlias != nil {
				return sv.DownloadWithAlias(aliasName, path, ident.SessionID)
			}
			if sv.Download != nil {
				return sv.Download(path, ident.SessionID)
			}
			return sv.DownloadWithAlias("", path, ident.SessionID)
		}
	}
	if sv.Deposit != nil || sv.DepositWithAlias != nil {
		deposit := func(path string, bytesList []byte) (json.RawMessage, error) {
			if aliasName != "" && sv.DepositWithAlias != nil {
				return sv.DepositWithAlias(aliasName, path, bytesList, ident.SessionID)
			}
			if sv.Deposit != nil {
				return sv.Deposit(path, bytesList, ident.SessionID)
			}
			return sv.DepositWithAlias("", path, bytesList, ident.SessionID)
		}
		gs.depositFile = func(path string, bytesList []byte) (json.RawMessage, error) {
			answer, err := deposit(path, bytesList)
			if err != nil || answer == nil {
				return nil, err
			}
			return asShown(answer), nil
		}
	}
	if sv.Wakeup != nil {
		gs.wakeupLines = func() []string { return sv.Wakeup(ident.SessionID) }
	}
	if len(sv.Tools) > 0 {
		gs.localMetric = func() (bool, apiv3.SessionMetricsView) { return sv.localMetricOf(ident) }
	}
	return gs
}

func (sv *Service) handleHelp(rawArgs json.RawMessage) (int, string) {
	var helpArgs struct {
		Command laxString `json:"command"`
	}
	_ = json.Unmarshal(rawArgs, &helpArgs)
	t, err := sv.Grammar.Help(helpArgs.Command.String())
	if err != nil {
		return grammar.USAGE, usageLine(err)
	}
	return grammar.OK, strings.TrimRight(t, "\n")
}

func recordFrenchWords(path string, raw []json.RawMessage) {
	if path == "" {
		return
	}
	var words []string
	if len(raw) <= 20 {
		for _, x := range raw {
			var w string
			if json.Unmarshal(x, &w) == nil && len(w) <= 40 {
				words = append(words, w)
			}
		}
	}
	state.CountFrench(path, words)
}

func readHandleBody(raw json.RawMessage, maxText int) (*string, bool) {
	if !hasRawValue(raw) {
		return nil, true
	}
	var ts string
	if json.Unmarshal(raw, &ts) != nil || len(ts) > maxText {
		return nil, false
	}
	return &ts, true
}

// unreadable answers a command the service cannot read, and keeps why for the
// usage totals.
func (sv *Service) unreadable(u *use, line string, why error) ([]byte, int) {
	u.err = why
	return sv.repBytes(grammar.USAGE, line, nil), grammar.USAGE
}

func (sv *Service) handle(raw []byte, pid int, aPID bool, u *use) ([]byte, int) {
	g := sv.Grammar
	var r handleRequest
	if !isJSONObjectRaw(raw) || json.Unmarshal(raw, &r) != nil {
		return sv.repBytes(grammar.USAGE, "usage: unreadable request (a JSON object is expected)", nil), grammar.USAGE
	}
	if v, ok := r.V.Int64(); !ok || v != int64(g.Protocol) {
		var rawV struct {
			V json.RawMessage `json:"v"`
		}
		_ = json.Unmarshal(raw, &rawV)
		return sv.repBytes(grammar.REFUSAL, fmt.Sprintf("refusal version: the command speaks protocol %s, "+
			"the connector %d → wait for both to update (next session start), or run odea install again",
			formatHandleVersion(rawV.V), g.Protocol), nil), grammar.REFUSAL
	}
	var name string
	_ = json.Unmarshal(r.Command, &name)
	if name == "ping" {
		return sv.handlePing(), grammar.OK
	}
	if f, ok := sv.Signals[name]; ok && name != "" {
		return sv.signal(name, f, r.Signal, pid, aPID)
	}
	if g.Resolve(name) == "help" {
		c, out := sv.handleHelp(r.Args)
		return sv.repBytes(c, out, nil), c
	}
	shownName := name
	if shownName == "" {
		var cmdStr laxString
		_ = json.Unmarshal(r.Command, &cmdStr)
		shownName = cmdStr.String()
	}
	u.command = commandName(g, name)
	args, err := g.Validate(shownName, r.Args)
	if err != nil {
		return sv.unreadable(u, usageLine(err), err)
	}
	if u.command == "projects" {
		u.command = projectsUsage(args.String("operation"))
	}
	cmd := g.Command(name)
	recordFrenchWords(sv.FrenchUse, r.French)
	text, bodyOK := readHandleBody(r.Body, g.Limits.MaxText)
	if !bodyOK {
		return sv.repBytes(grammar.USAGE, fmt.Sprintf("usage: unreadable or too long a text (%d bytes at most)", g.Limits.MaxText), nil), grammar.USAGE
	}
	if cmd.Text == grammar.TextRequired && (text == nil || local.StripPy(*text) == "") {
		return sv.unreadable(u, "usage: "+cmd.NameText+" expected on standard input → odea "+cmd.Name+" … <<'EOF' … EOF",
			&grammar.UsageError{Code: apiv3.UsageTextMissing})
	}
	var hints map[string]json.RawMessage
	if len(bytes.TrimSpace(r.Hints)) > 0 {
		_ = json.Unmarshal(r.Hints, &hints)
	}
	ident, err := sv.Identifier(pid, aPID, extractHandleHints(hints, g.Hints), r.Session.String())
	if err != nil {
		u.err = err
		c, msg := sv.handleIdentifyError(name, pid, aPID, err)
		return sv.repBytes(c, msg, nil), c
	}
	c, msg, notes := sv.executeIdentified(name, ident, args, text, r.Tmp.String(), r.Cwd.String(), bool(r.JSON), u)
	return sv.repBytes(c, msg, notes), c
}

func (sv *Service) executeIdentified(name string, ident *local.Identification, args A, text *string, tmp, cwd string, asJSON bool, u *use) (int, string, []string) {
	u.session = ident.SessionID
	if sv.ToolState != nil && ident.AgentType != "" && sv.ToolState(ident.AgentType) == "excluded" {
		u.slug = "excluded_tool"
		sv.journal(fmt.Sprintf("command %s refused: tool %s excluded", name, ident.AgentType))
		return grammar.REFUSAL, "refusal excluded_tool: " + ident.AgentType + " is excluded by the owner on this " +
			"machine (Machines view of Odea): its sessions are not served → " +
			"nothing to do here; the owner can confirm it in the Machines view", nil
	}
	notes := append([]string(nil), ident.Notes...)
	if ident.Source != "ascendance" {
		notes = append(notes, "session "+ident.SessionName()+" recognized by "+ident.Detail)
	}
	for _, n := range ident.Notes {
		sv.journal(fmt.Sprintf("identification: session %d, discrepancy: %s", ident.SessionID, n))
	}
	aliasName, aliasHint := legacyAliasInfo(name, args)
	if aliasHint != "" {
		notes = append(notes, aliasHint)
	}
	gs := sv.buildOperations(ident, aliasName)
	if tmp != "" && (name == "attachment" || name == "file") {
		args.SetString(TempKey, tmp)
	}
	if cwd != "" && name == "secret-use" {
		args.SetString(cwdKey, cwd)
	}
	f := Table[name]
	if f == nil {
		u.slug = "connector_error"
		return grammar.REFUSAL, "refusal connector_error: AttributeError in \"" + name + "\" → " +
			"retry; if it comes back, tell the machine's owner", notes
	}
	s, err := call(f, gs, args, text)
	if err != nil {
		u.err = err
		c, msg := sv.handleCommandError(name, ident.SessionID, args, err)
		return c, msg, notes
	}
	what := "refusal"
	if s.Code == grammar.OK {
		what = "ok"
	}
	sv.journal(fmt.Sprintf("command %s session %d (%s): %s", name, ident.SessionID, ident.Source, what))
	return s.Code, s.Output(asJSON), notes
}

func (sv *Service) handleIdentifyError(name string, pid int, aPID bool, err error) (int, string) {
	var rl *local.LocalRefusal
	var ra *api.Refusal
	var inj *api.Unreachable
	switch {
	case errors.As(err, &rl):
		parentDiag := ""
		if rl.Code == "unknown_session" {
			ppid, comm, ok := parentProcessInfo(sv.Machine, pid, aPID)
			parentDiag = formatParentDiagnostic(ppid, comm, ok)
		}
		sv.journal(fmt.Sprintf("command %s refused: %s (pid %s%s)", name, rl.Code, pidText(pid, aPID), parentDiag))
		return grammar.REFUSAL, rl.Line()
	case errors.As(err, &ra):
		return grammar.REFUSAL, AgoraRefusal(ra)
	case errors.As(err, &inj):
		return grammar.REFUSAL, "refusal agora_unreachable: " + inj.Error() + " → retry in a minute"
	}
	return grammar.REFUSAL, "refusal connector_error: " + typeLabel(err) + " in \"" + name + "\" → retry; if it comes back, tell the machine's owner"
}

func (sv *Service) handleCommandError(name string, sid int64, args A, err error) (int, string) {
	var rl *local.LocalRefusal
	var ra *api.Refusal
	var inj *api.Unreachable
	switch {
	case errors.As(err, &rl):
		if rl.Code == "usage" {
			return grammar.USAGE, "usage: " + rl.Why + " → " + rl.WhatToDo
		}
		return grammar.REFUSAL, rl.Line()
	case errors.As(err, &ra):
		sv.journal(fmt.Sprintf("command %s session %d: refusal %s", name, sid, ra.ErrorName))
		return grammar.REFUSAL, AgoraRefusal(ra) + Hint(ra, args)
	case errors.As(err, &inj):
		return grammar.REFUSAL, "refusal agora_unreachable: " + inj.Error() + " → retry in a minute; " +
			"if it does not come back, tell the machine's owner outside Odea"
	}
	sv.journal(fmt.Sprintf("command %s: error %s", name, typeLabel(err)))
	return grammar.REFUSAL, "refusal connector_error: " + typeLabel(err) + " in \"" + name + "\" → " +
		"retry; if it comes back, tell the machine's owner"
}

// call: an operation, a panic becoming an error (a broken operation does
// not cut the connector).
func call(f action, g *Operations, a A, text *string) (s Output, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &OperationError{fmt.Sprintf("%T", r)}
		}
	}()
	return f(g, a, text)
}
