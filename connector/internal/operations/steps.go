package operations

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/shared/apiv3"
)

func (g *Operations) steps(a A, text *string) (Output, error) {
	thread := a.String("thread")
	t, raw, err := answered[apiv3.ThreadDetail](g, "GET", "/api/v3/threads/"+thread, nil)
	if err != nil {
		return Output{}, err
	}
	current := t.Steps.Items

	hasText := text != nil && strings.TrimSpace(*text) != ""
	hasDone := a.Has("done")
	hasCurrent := a.Has("current")
	if !hasText && !hasDone && !hasCurrent {
		return g.showSteps(thread, t.Steps, raw), nil
	}
	if hasText && (hasDone || hasCurrent) {
		return Output{}, usage("steps on standard input cannot be combined with --done or --current",
			"either replace the list: odea steps "+thread+" <<'EOF' … EOF, or advance a step: odea steps "+thread+" --done <n>")
	}

	var inputs []apiv3.ThreadStepInput
	if hasDone || hasCurrent {
		inputs, err = stepAdvanceInputs(thread, a, current)
		if err != nil {
			return Output{}, err
		}
	} else {
		inputs = stepInputsFromText(text, current)
	}

	res, rawPut, err := answered[apiv3.ReplaceThreadStepsResponse](g, "PUT",
		"/api/v3/threads/"+thread+"/steps",
		apiv3.ReplaceThreadStepsRequest{Version: t.Steps.Version, Steps: inputs})
	if err != nil {
		var ra *api.Refusal
		if errors.As(err, &ra) && ra.Code == http.StatusConflict &&
			ra.ErrorName == string(apiv3.CodeStaleVersion) {
			return Output{Code: grammar.REFUSAL, Text: stepStale(thread, ra),
				Raw: shownRefusal(ra)}, nil
		}
		return Output{}, err
	}
	return g.showSteps(thread, res.Steps, rawPut), nil
}

func (g *Operations) showSteps(thread string, steps apiv3.ThreadSteps, raw json.RawMessage) Output {
	if len(steps.Items) == 0 {
		return Output{Text: "no step · thread " + thread, Raw: raw}
	}
	head := "Steps · thread " + thread
	if steps.Stale {
		head += " (stale)"
	}
	lines := []string{head}
	for i, st := range steps.Items {
		lines = append(lines, strconv.Itoa(i+1)+" ["+string(st.Status)+"] "+OneLine(st.Body, 80))
	}
	return Output{Text: attached(lines), Raw: raw}
}

func stepStale(thread string, ra *api.Refusal) string {
	fresh, _ := decodeStaleSteps(ra)
	var lines []string
	if len(fresh) == 0 {
		lines = append(lines, "no step · thread "+thread)
	} else {
		lines = append(lines, "current steps · thread "+thread+":")
		for i, st := range fresh {
			lines = append(lines, strconv.Itoa(i+1)+" ["+string(st.Status)+"] "+OneLine(st.Body, 80))
		}
	}
	lines = append(lines, "version mismatch: nothing was saved; re-run with the fresh list above: "+
		"odea steps "+thread+" --done <n>, odea steps "+thread+" --current <n>, or "+
		"odea steps "+thread+" <<'EOF' … EOF")
	return strings.Join(lines, "\n")
}

type staleStepsDetails struct {
	CurrentVersion string             `json:"current_version"`
	Steps          []apiv3.ThreadStep `json:"steps"`
}

func decodeStaleSteps(ra *api.Refusal) ([]apiv3.ThreadStep, string) {
	if ra == nil {
		return nil, ""
	}
	var body struct {
		Details staleStepsDetails `json:"details"`
	}
	if len(ra.Raw) > 0 && json.Unmarshal(ra.Raw, &body) == nil &&
		(body.Details.Steps != nil || body.Details.CurrentVersion != "") {
		return body.Details.Steps, body.Details.CurrentVersion
	}
	if ra.Envelope != nil && ra.Envelope.Details != nil {
		rawDetails, err := json.Marshal(ra.Envelope.Details)
		if err != nil {
			return nil, ""
		}
		var details staleStepsDetails
		if json.Unmarshal(rawDetails, &details) == nil {
			return details.Steps, details.CurrentVersion
		}
	}
	return nil, ""
}

func checkedStepIndex(thread string, current []apiv3.ThreadStep, n int64, target string) (int, error) {
	idx := int(n) - 1
	if idx < 0 || idx >= len(current) {
		return 0, usage(target+" <n>: no step number "+strconv.FormatInt(n, 10),
			"pass a step number between 1 and "+strconv.Itoa(len(current))+": odea steps "+thread+" "+target+" <n>")
	}
	return idx, nil
}

func stepAdvanceInputs(thread string, a A, current []apiv3.ThreadStep) ([]apiv3.ThreadStepInput, error) {
	done, hasDone := a.Int64("done")
	cur, hasCurrent := a.Int64("current")
	if len(current) == 0 {
		return nil, usage("no steps in thread "+thread,
			"odea steps "+thread+" <<'EOF'\nfirst step\nEOF")
	}
	if hasDone && hasCurrent && done == cur {
		return nil, usage("--done and --current cannot target the same step",
			"pass two different steps: odea steps "+thread+" --done <n> --current <m>")
	}
	inputs := make([]apiv3.ThreadStepInput, len(current))
	for i, st := range current {
		inputs[i] = apiv3.ThreadStepInput{ID: &st.ID, Body: st.Body, Status: st.Status}
	}
	if hasDone {
		idx, err := checkedStepIndex(thread, current, done, "--done")
		if err != nil {
			return nil, err
		}
		inputs[idx].Status = apiv3.ThreadStepStatusDone
	}
	if hasCurrent {
		idx, err := checkedStepIndex(thread, current, cur, "--current")
		if err != nil {
			return nil, err
		}
		inputs[idx].Status = apiv3.ThreadStepStatusInProgress
		for i := range inputs {
			if i == idx || inputs[i].Status != apiv3.ThreadStepStatusInProgress {
				continue
			}
			inputs[i].Status = apiv3.ThreadStepStatusToDiscuss
		}
	}
	return inputs, nil
}

func stepInputsFromText(text *string, current []apiv3.ThreadStep) []apiv3.ThreadStepInput {
	if text == nil {
		return nil
	}
	used := make([]bool, len(current))
	var inputs []apiv3.ThreadStepInput
	for _, line := range strings.Split(*text, "\n") {
		body := strings.TrimSpace(line)
		if body == "" {
			continue
		}
		in := apiv3.ThreadStepInput{Body: body, Status: apiv3.ThreadStepStatusToDiscuss}
		for i, cur := range current {
			if used[i] || cur.Body != body {
				continue
			}
			used[i] = true
			id := cur.ID
			in.ID = &id
			in.Status = cur.Status
			break
		}
		inputs = append(inputs, in)
	}
	return inputs
}
