// The machine operations: postes, lancer, terminer.
package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

func rawJSONObjects(arr json.RawMessage) []json.RawMessage {
	elems := rawArrayElements(arr)
	out := make([]json.RawMessage, 0, len(elems))
	for _, el := range elems {
		tr := bytes.TrimSpace(el)
		if len(tr) > 0 && tr[0] == '{' {
			out = append(out, tr)
		}
	}
	return out
}

func rawNonNullCount(arr json.RawMessage) int {
	n := 0
	for _, el := range rawArrayElements(arr) {
		tr := bytes.TrimSpace(el)
		if len(tr) > 0 && !bytes.Equal(tr, []byte("null")) {
			n++
		}
	}
	return n
}

func decodeMachineSystem(raw json.RawMessage) *apiv3.MachineSystem {
	tr := bytes.TrimSpace(raw)
	if len(tr) == 0 || tr[0] != '{' {
		return nil
	}
	var sy apiv3.MachineSystem
	if decodeRuntimeJSON(tr, &sy) != nil {
		return nil
	}
	return &sy
}

func (g *Operations) machines(a A, _ *string) (Output, error) {
	resp, raw, err := answeredRuntime[apiv3.MachinesOverviewResponse](g, "GET", "/api/v3/machines", nil)
	if err != nil {
		return Output{}, err
	}
	withModels := a.Bool("models")
	// The served version, to say "en retard" of a machine when it has no
	// binary for its platform. Asked at the first machine: without a
	// machine, no alert is possible (and the Python witness of the empty
	// operation keeps its single call). Nothing published (the call fails):
	// no alert.
	var served *apiv3.OnboardingVersions
	servedOnRequest := false
	items := resp.Machines
	rawListField, _ := rawObjectField(raw, "machines")
	if len(items) == 0 {
		if legacyItems, ok := rawObjectField(raw, "items"); ok {
			_ = decodeRuntimeJSON(legacyItems, &items)
			rawListField = legacyItems
		}
	}
	rawMachines := rawJSONObjects(rawListField)
	var lines []string
	for mIdx, p := range items {
		var rawMachine json.RawMessage
		if mIdx < len(rawMachines) {
			rawMachine = rawMachines[mIdx]
		}
		sy := decodeMachineSystem(p.System)
		var currentState string
		if co := p.Connector; co != nil {
			currentState = "connector v" + co.Version + " "
			if co.Alive {
				currentState += "alive"
			} else {
				currentState += "silent"
			}
		} else {
			currentState = "no connector"
		}
		if !servedOnRequest {
			if answer, svErr := g.raw("GET", "/api/v3/onboarding/agora/versions", nil); svErr == nil && isJSONObjectRaw(answer) {
				var sv apiv3.OnboardingVersions
				decodeOnboardingVersionsRaw(answer, &sv)
				served = &sv
			}
			servedOnRequest = true
		}
		if note := Late(served, TargetOf(sy), p.Machine); note != "" {
			currentState += " · behind: " + note
		}
		rawInstField, _ := rawObjectField(rawMachine, "installations")
		rawInsts := rawJSONObjects(rawInstField)
		var tools, models []string
		for idx := range p.Installations {
			inst := &p.Installations[idx]
			o := trimPySpace(inst.Tool + " " + derefStr(inst.Version))
			if st := string(inst.State); st != "" && st != "confirmed" {
				o += " (" + st + ")"
			}
			tools = append(tools, o)
			if m := ModelLine(inst); m != "" {
				models = append(models, "  "+inst.Tool+" · "+m)
				if withModels {
					var rawDescs json.RawMessage
					if idx < len(rawInsts) {
						rawDescs, _ = rawObjectField(rawInsts[idx], "model_descriptions")
					}
					models = append(models, ModelCatalogLines(inst, rawDescs)...)
				}
			}
		}
		l := p.Machine
		if sy != nil && sy.OS != "" {
			l += strings.TrimRight(" ("+sy.OS+" "+sy.Version, " )") + ")"
		}
		ol := strings.Join(tools, ", ")
		if ol == "" {
			ol = "none"
		}
		sessCount := len(p.Sessions)
		if sessCount == 0 {
			if rawSess, ok := rawObjectField(rawMachine, "sessions"); ok {
				sessCount = rawNonNullCount(rawSess)
			}
		}
		l += " · " + currentState + " · tools: " + ol
		l += fmt.Sprintf(" · %d session(s)", sessCount)
		lines = append(lines, l)
		if p.Load != nil {
			lines = append(lines, loadLine(*p.Load, time.Now()))
		}
		lines = append(lines, accountLines(resp.ToolAccounts, p.Machine)...)
		lines = append(lines, models...)
	}
	t := attached(lines)
	if t == "" {
		t = "no machines"
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) launch(a A, text *string) (Output, error) {
	// <thread> or --new-thread, not both, not neither. --goal only goes with
	// the new thread.
	fresh, hasThread := a.Bool("new_thread"), a.Bool("thread")
	if fresh == hasThread {
		return Output{}, usage("a <thread> or --new-thread (one of the two)",
			"odea spawn <thread> …; or odea spawn --new-thread \"<subject>\" …")
	}
	if a.Bool("goal") && !fresh {
		return Output{}, usage("--goal goes with --new-thread",
			"odea spawn --new-thread \"<subject>\" --goal \"<sentence>\" …")
	}
	if a.Bool("repo") == a.Bool("folder") {
		return Output{}, usage("--project or --folder (one of the two)", "odea machines: allowed projects on each machine")
	}
	body, path, hasOutputSchema, err := buildLaunchRequest(a, text, fresh)
	if err != nil {
		return Output{}, err
	}
	if !a.Bool("machine") {
		return g.launchOffers(a, &body, body.Brief != "")
	}
	resp, raw, err := answeredRuntime[apiv3.LaunchResult](g, "POST", path, body)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: formatSpawnOutput(a, &resp, raw, fresh, hasOutputSchema), Raw: raw}, nil
}

func applyLaunchDocsAndSchema(body *launchRequestBody, a A, fresh bool) (string, bool, error) {
	docIDs, err := parseDocIDList(a.List("doc"))
	if err != nil {
		return "", false, err
	}
	if a.Bool("readonly") && len(docIDs) == 0 {
		return "", false, usage("--readonly requires at least one --doc",
			"odea spawn <thread> --machine <m> --project <p> --role <r> --doc <id> --readonly")
	}
	if len(docIDs) > 0 {
		body.DocIDs = docIDs
		if a.Bool("readonly") {
			body.DocReadonly = true
		}
	}
	hasOutputSchema := a.Bool("output_schema")
	if hasOutputSchema {
		schemaObj, _, err := ResolveOutputSchema(a.String("output_schema"), "")
		if err != nil {
			return "", false, err
		}
		if rawSchema, mErr := json.Marshal(schemaObj); mErr == nil {
			body.OutputSchema = rawSchema
		}
	}
	path := "/api/v3/threads/" + a.String("thread") + "/sessions"
	if fresh {
		nf := &newThreadBody{Subject: a.String("new_thread")}
		if a.Bool("goal") {
			nf.Goal = a.String("goal")
		}
		body.NewThread = nf
		if hasOutputSchema {
			path = "/api/v3/sessions/spawn"
		} else {
			path = "/api/v3/sessions/launch"
		}
	} else if hasOutputSchema {
		body.ThreadID, _ = a.Int64("thread")
		path = "/api/v3/sessions/spawn"
	}
	return path, hasOutputSchema, nil
}

func buildLaunchRequest(a A, text *string, fresh bool) (launchRequestBody, string, bool, error) {
	confirm, confirmExhausted, confirmRunning := confirmFlags(a)
	body := launchRequestBody{
		Machine:                a.String("machine"),
		Confirm:                confirm,
		ConfirmExhausted:       confirmExhausted,
		ConfirmUntestedVersion: a.Bool("confirm_untested_version"),
		ConfirmRunning:         confirmRunning,
	}
	if a.Has("role") {
		role := a.String("role")
		body.Role = &role
	}
	if a.Bool("tool") {
		body.Tool = a.String("tool")
	}
	if a.Bool("level") {
		body.Level = a.String("level")
	}
	if a.Bool("account") {
		body.ToolAccountID, _ = a.Int64("account")
	}
	if a.Bool("repo") {
		body.Repository = a.String("repo")
	}
	if a.Bool("folder") {
		body.Folder = a.String("folder")
	}
	// The model, checked by Odea against what the machine declares (no more
	// mode). The model leaves as soon as it is given, `--model ""` included
	// — the tool's default, when absence means Odea's.
	if a.Has("model") {
		m := a.String("model")
		body.Model = &m
	}
	if a.Bool("effort") {
		body.Reasoning = a.String("effort")
	}
	if a.Bool("isolation") {
		body.Isolation = a.String("isolation")
	}
	if a.Bool("cache_ttl") {
		body.PromptCacheTTL = a.String("cache_ttl")
	}
	if a.Bool("approved_by") {
		body.ApprovedBy, _ = a.Int64("approved_by")
	}
	if a.Bool("because") {
		body.Because = a.String("because")
	}
	if text != nil && trimPySpace(*text) != "" {
		body.Brief = *text
	}
	path, hasOutputSchema, err := applyLaunchDocsAndSchema(&body, a, fresh)
	return body, path, hasOutputSchema, err
}

func resolveSpawnTool(requested string, r *apiv3.LaunchResult, actTool string, params json.RawMessage, raw json.RawMessage) string {
	if requested != "" && !strings.EqualFold(requested, "auto") {
		return requested
	}
	switch {
	case r.Tool != "":
		return r.Tool
	case actTool != "":
		return actTool
	case rawStringField(params, "tool") != "":
		return rawStringField(params, "tool")
	case rawStringField(bytes.TrimSpace(raw), "action", "parametres", "outil") != "":
		return rawStringField(bytes.TrimSpace(raw), "action", "parametres", "outil")
	default:
		return "auto"
	}
}

func formatSpawnQuadExtra(r *apiv3.LaunchResult, params json.RawMessage) []string {
	var quadExtra []string
	accVal := derefStr(r.AccountLabel)
	if accVal == "" {
		accVal = derefStr(r.Provider)
	}
	if accVal == "" {
		accVal = rawStringField(params, "account_label")
		if accVal == "" {
			accVal = rawStringField(params, "provider")
		}
	}
	if acc := strings.TrimSpace(accVal); acc != "" {
		quadExtra = append(quadExtra, acc)
	}
	modVal := r.Model
	if modVal == "" {
		modVal = rawStringField(params, "model")
	}
	if mod := strings.TrimSpace(modVal); mod != "" {
		quadExtra = append(quadExtra, mod)
	}
	return quadExtra
}

func spawnActionMeta(r *apiv3.LaunchResult, raw json.RawMessage) (threadID, briefMsgID, actTool string) {
	if r.ThreadID != nil {
		threadID = strconv.FormatInt(*r.ThreadID, 10)
	}
	if r.BriefMessageID != nil {
		briefMsgID = strconv.FormatInt(*r.BriefMessageID, 10)
	}
	actTool = r.Tool
	if rawAct, ok := rawObjectField(bytes.TrimSpace(raw), "action"); ok && len(rawAct) > 0 && rawAct[0] == '{' {
		if r.Action.ThreadID != nil {
			threadID = strconv.FormatInt(*r.Action.ThreadID, 10)
		}
		if r.Action.BriefMessageID != nil {
			briefMsgID = strconv.FormatInt(*r.Action.BriefMessageID, 10)
		}
		if t := derefStr(r.Action.Tool); t != "" {
			actTool = t
		}
	}
	return threadID, briefMsgID, actTool
}

func spawnAttachedDocCount(r *apiv3.LaunchResult, raw json.RawMessage) int {
	if len(r.AttachedDocs) > 0 {
		return len(r.AttachedDocs)
	}
	if rawDocs, ok := rawObjectField(bytes.TrimSpace(raw), "attached_docs"); ok {
		return rawNonNullCount(rawDocs)
	}
	return 0
}

func formatSpawnOutput(a A, r *apiv3.LaunchResult, raw json.RawMessage, fresh, hasOutputSchema bool) string {
	idStr, state := launchIDAndState(r, raw)
	threadID, briefMsgID, actTool := spawnActionMeta(r, raw)
	thread := a.String("thread")
	if fresh && threadID != "" {
		thread = threadID
	}
	tail := "the session will join thread " + thread
	if fresh {
		tail = "thread " + thread + " opened, the session will join it"
	}
	if briefMsgID != "" && briefMsgID != "0" {
		tail += "; brief posted at msg " + briefMsgID
	}
	if docCount := spawnAttachedDocCount(r, raw); docCount > 0 {
		word := "doc"
		if docCount > 1 {
			word = "docs"
		}
		tail += fmt.Sprintf("; %d %s attached", docCount, word)
	}
	n := idStr
	if n == "?" {
		n = "<n>"
	}
	end := "next: once its lot is delivered, keep it idle while feedback or follow-up is possible; " +
		"once the subject is closed, terminate it (odea terminate --action " + n + ") and close the thread"
	if hasOutputSchema {
		end = "next: ephemeral task worker — once done, it will deliver structured JSON via odea deliver and terminate automatically"
	}
	displayedTool := resolveSpawnTool(a.String("tool"), r, actTool, r.Action.Parameters, raw)
	if r.LevelFallback != nil && r.LevelFallback.Line != "" {
		tail += "\n" + r.LevelFallback.Line
	}
	if w := derefStr(r.Warning); w != "" {
		tail += "\n" + w
	}
	targetDesc := displayedTool + " on " + a.String("machine")
	if quadExtra := formatSpawnQuadExtra(r, r.Action.Parameters); len(quadExtra) > 0 {
		targetDesc += " (" + strings.Join(quadExtra, " · ") + ")"
	}
	return "ok spawn requested (action " + idStr + ", " + state + "): " +
		targetDesc + ", role \"" + a.String("role") + "\"; " + tail + "\n" + end
}

func launchIDAndState(r *apiv3.LaunchResult, raw json.RawMessage) (string, string) {
	var idStr, state string
	if rawAct, ok := rawObjectField(bytes.TrimSpace(raw), "action"); ok && len(rawAct) > 0 && rawAct[0] == '{' {
		if r.Action.ID != 0 {
			idStr = strconv.FormatInt(r.Action.ID, 10)
		} else if id, ok := rawIntField(rawAct, "id"); ok {
			idStr = strconv.FormatInt(id, 10)
		}
		state = string(r.Action.State)
	} else {
		if r.ID != 0 {
			idStr = strconv.FormatInt(r.ID, 10)
		} else if id, ok := rawIntField(bytes.TrimSpace(raw), "id"); ok {
			idStr = strconv.FormatInt(id, 10)
		}
		state = string(r.State)
	}
	if idStr == "" {
		idStr = "?"
	}
	if state == "" {
		state = "requested"
	}
	return idStr, state
}

func terminateIDAndState(act apiv3.Action, raw json.RawMessage) (string, string) {
	var idStr, state string
	if rawAct, ok := rawObjectField(bytes.TrimSpace(raw), "action"); ok && len(rawAct) > 0 && rawAct[0] == '{' {
		if act.ID != 0 {
			idStr = strconv.FormatInt(act.ID, 10)
		} else if id, ok := rawIntField(rawAct, "id"); ok {
			idStr = strconv.FormatInt(id, 10)
		}
		state = string(act.State)
	} else {
		if id, ok := rawIntField(bytes.TrimSpace(raw), "id"); ok {
			idStr = strconv.FormatInt(id, 10)
		}
		state = rawStringField(bytes.TrimSpace(raw), "state")
	}
	if idStr == "" {
		idStr = "?"
	}
	if state == "" {
		state = "requested"
	}
	return idStr, state
}

func (g *Operations) finish(a A, _ *string) (Output, error) {
	if a.Has("ask_human") {
		return g.askHumanToEnd(a)
	}
	// a session OR the action of a never declared spawn.
	if a.Bool("session") == a.Bool("action") {
		return Output{}, usage("a session or --action (one of the two)", "a declared session: odea terminate <session>; a never-declared spawn: odea terminate --action <spawn action #>")
	}
	if a.Bool("action") {
		resp, raw, err := answeredRuntime[apiv3.TerminateLaunchActionResponse](g, "POST", "/api/v3/actions/"+a.String("action")+"/terminate", nil)
		if err != nil {
			return Output{}, err
		}
		id, state := terminateIDAndState(resp.Action, raw)
		return Output{Text: "ok stop of spawn action " + a.String("action") + " requested (action " + id + ", " +
			state + ")", Raw: raw}, nil
	}
	// `session` can be a role (spaces, accents) — a path segment, not a
	// query string: `url.PathEscape`, not `QueryEscape` (`Q`, format.go),
	// which would encode the space as `+`.
	resp, raw, err := answeredRuntime[apiv3.TerminateSessionResponse](g, "POST", "/api/v3/sessions/"+url.PathEscape(a.String("session"))+"/terminate", nil)
	if err != nil {
		return Output{}, err
	}
	id, state := terminateIDAndState(resp.Action, raw)
	return Output{Text: "ok termination of session " + a.String("session") + " requested (action " + id + ", " +
		state + ")", Raw: raw}, nil
}

func (g *Operations) askHumanToEnd(args A) (Output, error) {
	if args.Bool("action") || !args.Bool("session") {
		return Output{}, usage("a session, not --action, with --ask-human", `odea terminate <session> --ask-human "<reason>"`)
	}
	reason := strings.TrimSpace(args.String("ask_human"))
	if reason == "" {
		return Output{}, usage("a reason for --ask-human", `odea terminate <session> --ask-human "<reason>", in a few sentences the owner reads`)
	}
	session := args.String("session")
	resp, raw, err := answeredRuntime[apiv3.SessionTerminationRequestRecorded](g, "POST",
		"/api/v3/sessions/"+url.PathEscape(session)+"/termination-requests", endRequestBody{Reason: reason})
	if err != nil {
		return Output{}, err
	}
	id := strconv.FormatInt(resp.Request.ID, 10)
	if !resp.Created {
		return Output{Text: "request to end session " + session + " already pending since " +
			resp.Request.CreatedAt.In(Paris).Format("2006-01-02 15:04") + " (request " + id + "): " +
			resp.Request.Reason + " — the owner has not answered yet", Raw: raw}, nil
	}
	return Output{Text: "ok request to end session " + session + " sent to its owner (request " + id +
		", pending): the owner answers in Odea", Raw: raw}, nil
}

// HandoffLine: the output of `odea handoff` — the number of the handoff and
// the server's sentence (who must write the handoff note, before what time).
func HandoffLine(r *apiv3.HandoffRequestResponse) string {
	var id string
	if r != nil && r.Handoff.ID != 0 {
		id = strconv.FormatInt(r.Handoff.ID, 10)
	}
	line := "requested"
	if r != nil && r.Line != "" {
		line = r.Line
	}
	return "ok handoff #" + id + " · " + line
}

// HandoffBody builds the request body of `odea handoff`: reason, tool, model,
// reasoning effort, target intelligence level, confirm flag and the human
// approval of a max successor (approved_by), only when
// provided (`--model ""` selects the tool default); returns nil when none are set.
func HandoffBody(a A) *handoffRequestBody {
	if !a.Bool("reason") && !a.Bool("tool") && !a.Has("model") && !a.Bool("effort") && !a.Bool("level") && !a.Bool("cache_ttl") && !a.Bool("confirm") && !a.Bool("confirm_exhausted") && !a.Bool("approved_by") {
		return nil
	}
	confirm, confirmExhausted, _ := confirmFlags(a)
	body := &handoffRequestBody{
		Confirm:          confirm,
		ConfirmExhausted: confirmExhausted,
	}
	if a.Bool("reason") {
		body.Reason = a.String("reason")
	}
	if a.Bool("tool") {
		body.Tool = a.String("tool")
	}
	if a.Has("model") {
		m := a.String("model")
		body.Model = &m
	}
	if a.Bool("effort") {
		body.Reasoning = a.String("effort")
	}
	if a.Bool("level") {
		body.Level = a.String("level")
	}
	if a.Bool("cache_ttl") {
		body.PromptCacheTTL = a.String("cache_ttl")
	}
	if a.Bool("approved_by") {
		body.ApprovedBy, _ = a.Int64("approved_by")
	}
	return body
}

func (g *Operations) handoff(a A, _ *string) (Output, error) {
	// `session` can be a role (spaces, accents): a path segment.
	path := "/api/v3/sessions/" + url.PathEscape(a.String("session")) + "/handoffs"
	var (
		resp apiv3.HandoffRequestResponse
		raw  json.RawMessage
		err  error
	)
	if body := HandoffBody(a); body != nil {
		resp, raw, err = answeredRuntime[apiv3.HandoffRequestResponse](g, "POST", path, body)
	} else {
		resp, raw, err = answeredRuntime[apiv3.HandoffRequestResponse](g, "POST", path, nil)
	}
	if err != nil {
		return Output{}, err
	}
	return Output{Text: HandoffLine(&resp), Raw: raw}, nil
}
