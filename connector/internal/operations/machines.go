// The machine operations: postes, lancer, terminer.
package operations

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"odea/shared/apiv3"
)

// -- machines --

func (g *Operations) machines(a A, _ *string) (Output, error) {
	var resp machinesResponse
	raw, err := g.getRuntime("/api/v3/machines", &resp)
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
	if len(items) == 0 {
		items = resp.Items
	}
	var lines []string
	for _, p := range items {
		sy := p.System
		if sy != nil && sy.absent {
			sy = nil
		}
		var currentState string
		if co := p.Connector; co != nil && !co.absent {
			currentState = "connector v" + co.Version.String() + " "
			if co.Alive {
				currentState += "alive"
			} else {
				currentState += "silent"
			}
		} else {
			currentState = "no connector"
		}
		if !servedOnRequest {
			if r, svErr := g.call("GET", "/api/v3/onboarding/agora/versions", nil); svErr == nil && isJSONObjectRaw(r) {
				var sv apiv3.OnboardingVersions
				decodeOnboardingVersionsRaw(r, &sv)
				served = &sv
			}
			servedOnRequest = true
		}
		if note := Late(served, TargetOf(sy), p.Machine.String()); note != "" {
			currentState += " · behind: " + note
		}
		var tools, models []string
		for idx := range p.Installations {
			inst := &p.Installations[idx]
			o := trimPySpace(inst.Tool.String() + " " + inst.Version.String())
			if st := inst.State.String(); st != "" && st != "confirmed" {
				o += " (" + st + ")"
			}
			tools = append(tools, o)
			if m := ModelLine(inst); m != "" {
				models = append(models, "  "+inst.Tool.String()+" · "+m)
				if withModels {
					models = append(models, ModelCatalogLines(inst)...)
				}
			}
		}
		l := p.Machine.String()
		if sy != nil && sy.OS.String() != "" {
			l += strings.TrimRight(" ("+sy.OS.String()+" "+sy.Version.String(), " )") + ")"
		}
		ol := strings.Join(tools, ", ")
		if ol == "" {
			ol = "none"
		}
		l += " · " + currentState + " · tools: " + ol
		l += fmt.Sprintf(" · %d session(s)", len(p.Sessions))
		lines = append(lines, l)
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
	var resp spawnResponse
	raw, err := g.sendRuntime("POST", path, body, &resp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: formatSpawnOutput(a, &resp, fresh, hasOutputSchema), Raw: raw}, nil
}

func applyLaunchDocsAndSchema(body *launchRequestBody, a A, fresh bool) (string, bool, error) {
	docIDs, err := parseDocIDList(a.Any("doc"))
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
		nf := &newThreadBody{Subject: a.Any("new_thread")}
		if a.Bool("goal") {
			nf.Goal = a.Any("goal")
		}
		body.NewThread = nf
		if hasOutputSchema {
			path = "/api/v3/sessions/spawn"
		} else {
			path = "/api/v3/sessions/launch"
		}
	} else if hasOutputSchema {
		body.ThreadID = a.Any("thread")
		path = "/api/v3/sessions/spawn"
	}
	return path, hasOutputSchema, nil
}

func buildLaunchRequest(a A, text *string, fresh bool) (launchRequestBody, string, bool, error) {
	confirm, confirmExhausted, confirmRunning := confirmFlags(a)
	body := launchRequestBody{
		Machine:          a.Any("machine"),
		Role:             a.Any("role"),
		Confirm:          confirm,
		ConfirmExhausted: confirmExhausted,
		ConfirmRunning:   confirmRunning,
	}
	if a.Bool("tool") {
		body.Tool = a.Any("tool")
	}
	if a.Bool("level") {
		body.Level = a.Any("level")
	}
	if a.Bool("repo") {
		body.Repository = a.Any("repo")
	}
	if a.Bool("folder") {
		body.Folder = a.Any("folder")
	}
	// The model, checked by Odea against what the machine declares (no more
	// mode). The model leaves as soon as it is given, `--model ""` included
	// — the tool's default, when absence means Odea's.
	if a.Any("model") != nil {
		m := a.String("model")
		body.Model = &m
	}
	if a.Bool("effort") {
		body.Reasoning = a.Any("effort")
	}
	if a.Bool("isolation") {
		body.Isolation = a.Any("isolation")
	}
	if a.Bool("approved_by") {
		body.ApprovedBy = a.Any("approved_by")
	}
	if a.Bool("because") {
		body.Because = a.Any("because")
	}
	if text != nil && trimPySpace(*text) != "" {
		body.Brief = *text
	}
	path, hasOutputSchema, err := applyLaunchDocsAndSchema(&body, a, fresh)
	return body, path, hasOutputSchema, err
}

func resolveSpawnTool(requested string, r *spawnResponse, actTool string, params *spawnParameters, paramsFr *spawnParamsFr) string {
	if requested != "" && !strings.EqualFold(requested, "auto") {
		return requested
	}
	switch {
	case r.Tool.String() != "":
		return r.Tool.String()
	case actTool != "":
		return actTool
	case params != nil && !params.absent && params.Tool.String() != "":
		return params.Tool.String()
	case paramsFr != nil && !paramsFr.absent && paramsFr.Tool.String() != "":
		return paramsFr.Tool.String()
	default:
		return "auto"
	}
}

func formatSpawnQuadExtra(r *spawnResponse, params *spawnParameters) []string {
	var quadExtra []string
	accVal := r.AccountLabel.String()
	if accVal == "" {
		accVal = r.Provider.String()
	}
	if accVal == "" && params != nil && !params.absent {
		accVal = params.AccountLabel.String()
		if accVal == "" {
			accVal = params.Provider.String()
		}
	}
	if acc := strings.TrimSpace(accVal); acc != "" {
		quadExtra = append(quadExtra, acc)
	}
	modVal := r.Model.String()
	if modVal == "" && params != nil && !params.absent {
		modVal = params.Model.String()
	}
	if mod := strings.TrimSpace(modVal); mod != "" {
		quadExtra = append(quadExtra, mod)
	}
	return quadExtra
}

func formatSpawnOutput(a A, r *spawnResponse, fresh, hasOutputSchema bool) string {
	idStr, state := actionIDAndState(r)
	threadID := r.ThreadID.String()
	briefMsgID := r.BriefMsgID.String()
	actTool := r.Tool.String()
	var params *spawnParameters
	var paramsFr *spawnParamsFr
	if r.Action != nil && !r.Action.absent {
		if tid := r.Action.ThreadID.String(); tid != "" {
			threadID = tid
		}
		if bmid := r.Action.BriefMsgID.String(); bmid != "" {
			briefMsgID = bmid
		}
		if t := r.Action.Tool.String(); t != "" {
			actTool = t
		}
		params = r.Action.Parameters
		paramsFr = r.Action.ParamsFr
	}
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
	if len(r.AttachedDocs) > 0 {
		word := "doc"
		if len(r.AttachedDocs) > 1 {
			word = "docs"
		}
		tail += fmt.Sprintf("; %d %s attached", len(r.AttachedDocs), word)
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
	displayedTool := resolveSpawnTool(a.String("tool"), r, actTool, params, paramsFr)
	if r.LevelFallback != nil && !r.LevelFallback.absent && r.LevelFallback.Line.String() != "" {
		tail += "\n" + r.LevelFallback.Line.String()
	}
	if r.Warning.String() != "" {
		tail += "\n" + r.Warning.String()
	}
	targetDesc := displayedTool + " on " + a.String("machine")
	if quadExtra := formatSpawnQuadExtra(r, params); len(quadExtra) > 0 {
		targetDesc += " (" + strings.Join(quadExtra, " · ") + ")"
	}
	return "ok spawn requested (action " + idStr + ", " + state + "): " +
		targetDesc + ", role \"" + a.String("role") + "\"; " + tail + "\n" + end
}

func actionIDAndState(r *spawnResponse) (string, string) {
	idStr := r.ID.String()
	state := r.State.String()
	if r.Action != nil && !r.Action.absent {
		idStr = r.Action.ID.String()
		state = r.Action.State.String()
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
	// a session OR the action of a never declared spawn.
	if a.Bool("session") == a.Bool("action") {
		return Output{}, usage("a session or --action (one of the two)", "a declared session: odea terminate <session>; a never-declared spawn: odea terminate --action <spawn action #>")
	}
	if a.Bool("action") {
		var resp spawnResponse
		raw, err := g.sendRuntime("POST", "/api/v3/actions/"+a.String("action")+"/terminate", nil, &resp)
		if err != nil {
			return Output{}, err
		}
		id, state := actionIDAndState(&resp)
		return Output{Text: "ok stop of spawn action " + a.String("action") + " requested (action " + id + ", " +
			state + ")", Raw: raw}, nil
	}
	// `session` can be a role (spaces, accents) — a path segment, not a
	// query string: `url.PathEscape`, not `QueryEscape` (`Q`, format.go),
	// which would encode the space as `+`.
	var resp spawnResponse
	raw, err := g.sendRuntime("POST", "/api/v3/sessions/"+url.PathEscape(a.String("session"))+"/terminate", nil, &resp)
	if err != nil {
		return Output{}, err
	}
	id, state := actionIDAndState(&resp)
	return Output{Text: "ok termination of session " + a.String("session") + " requested (action " + id + ", " +
		state + ")", Raw: raw}, nil
}

// -- handing off --

// HandoffLine: the output of `odea handoff` — the number of the handoff and
// the server's sentence (who must write the handoff note, before what time).
func HandoffLine(r *handoffResponse) string {
	var id string
	if r != nil && r.Handoff != nil && !r.Handoff.absent {
		id = r.Handoff.ID.String()
	}
	line := "requested"
	if r != nil && r.Line.String() != "" {
		line = r.Line.String()
	}
	return "ok handoff #" + id + " · " + line
}

// HandoffBody builds the request body of `odea handoff`: reason, tool, model,
// reasoning effort, target intelligence level, confirm flag and the human
// approval of a max successor (approved_by), only when
// provided (`--model ""` selects the tool default); returns nil when none are set.
func HandoffBody(a A) *handoffRequestBody {
	if !a.Bool("reason") && !a.Bool("tool") && a.Any("model") == nil && !a.Bool("effort") && !a.Bool("level") && !a.Bool("confirm") && !a.Bool("confirm_exhausted") && !a.Bool("approved_by") {
		return nil
	}
	confirm, confirmExhausted, confirmRunning := confirmFlags(a)
	body := &handoffRequestBody{
		Confirm:          confirm,
		ConfirmExhausted: confirmExhausted,
		ConfirmRunning:   confirmRunning,
	}
	if a.Bool("reason") {
		body.Reason = a.Any("reason")
	}
	if a.Bool("tool") {
		body.Tool = a.Any("tool")
	}
	if a.Any("model") != nil {
		m := a.String("model")
		body.Model = &m
	}
	if a.Bool("effort") {
		body.Reasoning = a.Any("effort")
	}
	if a.Bool("level") {
		body.Level = a.Any("level")
	}
	if a.Bool("approved_by") {
		body.ApprovedBy = a.Any("approved_by")
	}
	return body
}

func (g *Operations) handoff(a A, _ *string) (Output, error) {
	// `session` can be a role (spaces, accents): a path segment.
	var body any
	if c := HandoffBody(a); c != nil {
		body = c
	}
	var resp handoffResponse
	raw, err := g.sendRuntime("POST", "/api/v3/sessions/"+url.PathEscape(a.String("session"))+"/handoffs", body, &resp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: HandoffLine(&resp), Raw: raw}, nil
}
