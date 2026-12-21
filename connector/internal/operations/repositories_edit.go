package operations

import (
	"cmp"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

type createProjectBody struct {
	DisplayName string `json:"display_name"`
	Remote      string `json:"remote,omitempty"`
	Path        string `json:"path,omitempty"`
	Role        string `json:"role,omitempty"`
	Machine     string `json:"machine,omitempty"`
	Status      string `json:"status,omitempty"`
}

func (g *Operations) reposDescribe(target string, a A, text *string) (Output, error) {
	repo, _, err := g.resolveRepo(target)
	if err != nil {
		// Refuse before creating: an unknown field must not leave a
		// half-created project behind.
		body, err := sheetWriteBodyForDescribe(a, text, nil, target)
		if err != nil {
			return Output{}, err
		}
		createBody := createProjectBody{
			DisplayName: target,
			Remote:      a.String("remote"),
			Path:        a.String("path"),
			Role:        a.String("role"),
			Machine:     a.String("machine"),
			Status:      normalizeStatusFlag(a.String("status")),
		}
		var created projectItem
		_, err = g.sendRuntime("POST", "/api/v3/projects", createBody, &created)
		if err != nil {
			return Output{}, err
		}
		return g.putSheet(&created, body)
	}
	body, err := sheetWriteBodyForDescribe(a, text, repo, "")
	if err != nil {
		return Output{}, err
	}
	return g.putSheet(repo, body)
}

// sheetWriteBodyForDescribe builds the sheet body of a describe, adding the
// remote, the display name and base_version 0 when they are not set.
func sheetWriteBodyForDescribe(a A, text *string, existing *projectItem, displayName string) (*orderedSheetBody, error) {
	body, err := buildSheetBody(a, text, existing)
	if err != nil {
		return nil, err
	}
	if v := strings.TrimSpace(a.String("remote")); v != "" {
		body.set("remote", v)
	}
	if displayName != "" {
		body.set("display_name", displayName)
	}
	if !body.has("base_version") {
		body.set("base_version", int64(0))
	}
	return body, nil
}

// putSheet writes a sheet and returns the standard success line.
func (g *Operations) putSheet(repo *projectItem, body *orderedSheetBody) (Output, error) {
	var r projectItem
	raw, err := g.sendRuntime("PUT", "/api/v3/projects/"+repo.ID.String()+"/sheet", body, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: fmt.Sprintf("ok project #%s %s · v%s", r.ID.String(), r.DisplayName.String(), r.CurrentVersion.String()),
		Raw:  raw,
	}, nil
}

func (g *Operations) reposEdit(target string, a A, text *string) (Output, error) {
	repo, _, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	body, err := buildSheetBody(a, text, repo)
	if err != nil {
		return Output{}, err
	}
	if v := strings.TrimSpace(a.String("name")); v != "" {
		body.set("display_name", v)
	}
	var r projectItem
	raw, err := g.sendRuntime("PUT", "/api/v3/projects/"+repo.ID.String()+"/sheet", body, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: fmt.Sprintf("ok project #%s %s · v%s", r.ID.String(), r.DisplayName.String(), r.CurrentVersion.String()),
		Raw:  raw,
	}, nil
}

func (g *Operations) reposCheck(target string, a A, text *string) (Output, error) {
	repo, _, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	body, err := buildSheetBody(a, text, repo)
	if err != nil {
		return Output{}, err
	}
	var r sheetCheckResponse
	raw, err := g.sendRuntime("POST", "/api/v3/projects/"+repo.ID.String()+"/sheet/check", body, &r)
	if err != nil {
		return Output{}, err
	}
	if r.OK {
		return Output{Text: "ok pre-flight passed (0 issues)", Raw: raw}, nil
	}
	lines := []string{"pre-flight refused:"}
	for _, it := range r.Issues {
		lines = append(lines, "  - "+it.Field.String()+": "+it.Message.String()+" -> "+it.Suggestion.String())
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

func (g *Operations) reposVerify(target string) (Output, error) {
	repo, _, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	var r projectItem
	raw, err := g.sendRuntime("POST", "/api/v3/projects/"+repo.ID.String()+"/verify", struct{}{}, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: fmt.Sprintf("ok verified %s (v%s)", r.DisplayName.String(), r.CurrentVersion.String()),
		Raw:  raw,
	}, nil
}

func (g *Operations) reposDispute(target string, a A, text *string) (Output, error) {
	reason := strings.TrimSpace(a.String("reason"))
	if reason == "" && text != nil {
		reason = strings.TrimSpace(*text)
	}
	if reason == "" {
		return Output{}, usage("--reason is required",
			"odea projects dispute <display_name|id> --reason <reason>")
	}
	repo, _, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	var r projectItem
	raw, err := g.sendRuntime("POST", "/api/v3/projects/"+repo.ID.String()+"/dispute", struct {
		Reason string `json:"reason"`
	}{Reason: reason}, &r)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: fmt.Sprintf("ok disputed #%s %s: %s", r.ID.String(), r.DisplayName.String(), reason),
		Raw:  raw,
	}, nil
}

func (g *Operations) reposSame(target string) (Output, error) {
	parts := strings.Fields(target)
	if len(parts) != 2 {
		return Output{}, usage("two project names or ids are required",
			"odea projects same <first> <second>")
	}
	first, _, err := g.resolveRepo(parts[0])
	if err != nil {
		return Output{}, err
	}
	second, _, err := g.resolveRepo(parts[1])
	if err != nil {
		return Output{}, err
	}
	firstID, _ := first.ID.Int64()
	secondID, _ := second.ID.Int64()
	body := struct {
		FirstRepositoryID  int64 `json:"first_repository_id"`
		SecondRepositoryID int64 `json:"second_repository_id"`
	}{FirstRepositoryID: firstID, SecondRepositoryID: secondID}
	var r projectSameResponse
	raw, err := g.sendRuntime("POST", "/api/v3/projects/same", body, &r)
	if err != nil {
		return Output{}, err
	}
	keptID, keptName := "", ""
	if r.Kept != nil && !r.Kept.absent {
		keptID = r.Kept.ID.String()
		keptName = r.Kept.DisplayName.String()
	}
	return Output{
		Text: fmt.Sprintf("ok merged #%s %s into #%s %s (reversible: odea projects unmerge %s)",
			r.AbsorbedID.String(), r.AbsorbedDisplayName.String(), keptID, keptName, r.AbsorbedID.String()),
		Raw: raw,
	}, nil
}

func (g *Operations) reposUnmerge(target string) (Output, error) {
	id := strings.TrimSpace(target)
	if _, err := strconv.Atoi(id); err != nil {
		return Output{}, usage("unmerge requires the numeric id of the absorbed project",
			"odea projects unmerge <id>")
	}
	var r projectUnmergeResponse
	raw, err := g.sendRuntime("POST", "/api/v3/projects/"+id+"/unmerge", struct{}{}, &r)
	if err != nil {
		return Output{}, err
	}
	name := ""
	if r.Restored != nil && !r.Restored.absent {
		name = r.Restored.DisplayName.String()
	}
	return Output{
		Text: fmt.Sprintf("ok unmerged #%s %s", id, name),
		Raw:  raw,
	}, nil
}

func (g *Operations) reposPresence(target string, a A) (Output, error) {
	pathVal := strings.TrimSpace(a.String("path"))
	if pathVal == "" {
		return Output{}, usage("--path is required",
			"odea projects presence <display_name|id> --path <path> [--role <role>] [--machine <name>]")
	}
	repo, _, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	machineName := strings.TrimSpace(a.String("machine"))
	if machineName == "" {
		var me apiv3.CallerMeResponse
		if _, err := g.getRuntime("/api/v3/me", &me); err == nil {
			machineName = me.Machine
		}
	}
	if machineName == "" {
		return Output{}, usage("--machine is required when current machine is unknown",
			"odea projects presence <name> --machine <machine> --path <path>")
	}
	body := struct {
		Path string `json:"path"`
		Role string `json:"role"`
	}{Path: pathVal, Role: strings.TrimSpace(a.String("role"))}
	raw, err := g.sendRuntime("PUT", "/api/v3/projects/"+repo.ID.String()+"/presences/"+url.PathEscape(machineName), body, nil)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: fmt.Sprintf("ok presence %s on %s: %s", repo.DisplayName.String(), machineName, pathVal),
		Raw:  raw,
	}, nil
}

func (g *Operations) reposPropose(pathVal string, a A) (Output, error) {
	pathVal = strings.TrimSpace(pathVal)
	if pathVal == "" {
		return Output{}, usage("folder path is missing",
			"odea projects propose <path> [--machine <machine>] [--name <name>]")
	}
	machineName := strings.TrimSpace(a.String("machine"))
	nameVal := strings.TrimSpace(a.String("name"))
	if a.Any("name") != nil && nameVal == "" {
		return Output{}, usage("the proposed name is empty",
			"odea projects propose <path> [--machine <machine>] [--name <name>]")
	}
	body := struct {
		Path    string `json:"path"`
		Machine string `json:"machine,omitempty"`
		Name    string `json:"name,omitempty"`
	}{
		Path:    pathVal,
		Machine: machineName,
		Name:    nameVal,
	}
	var r projectProposeResponse
	raw, err := g.sendRuntime("POST", "/api/v3/projects/propose", body, &r)
	if err != nil {
		return Output{}, err
	}
	displayPath := cmp.Or(r.Path.String(), pathVal)
	displayMachine := cmp.Or(r.Machine.String(), machineName)
	where := ""
	if displayMachine != "" {
		where = " on " + displayMachine
	}
	if r.Status.String() == "already_confirmed" {
		return Output{
			Text: fmt.Sprintf("ok already confirmed%s: %s", where, displayPath),
			Raw:  raw,
		}, nil
	}
	return Output{
		Text: fmt.Sprintf("ok proposed%s: %s (pending owner confirmation)", where, displayPath),
		Raw:  raw,
	}, nil
}

func (g *Operations) whoHandles(a A, _ *string) (Output, error) {
	topic := strings.TrimSpace(a.String("topic"))
	if topic == "" {
		return Output{}, usage("topic is missing", "odea who-handles <topic>")
	}
	var r whoHandlesResponse
	raw, err := g.getRuntime("/api/v3/projects/who-handles?topic="+url.QueryEscape(topic), &r)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, hit := range r.Results {
		line := "[" + hit.MatchKind.String() + "] " + hit.DisplayName.String()
		line += formatMachinePresences(hit.Machines, true)
		if mission := OneLine(hit.Mission.String(), 100); mission != "" {
			line += " — " + mission
		}
		lines = append(lines, line)
	}
	notice := r.ConfidentialityNotice.String()
	if len(lines) == 0 {
		t := "no matching project"
		if hint := r.Hint.String(); hint != "" {
			t = "no matching project (" + hint + ")"
		}
		return Output{Text: prependConfidentialityNotice(t, notice), Raw: raw}, nil
	}
	return Output{Text: prependConfidentialityNotice(attached(lines), notice), Raw: raw}, nil
}
