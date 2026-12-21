// The directory of projects: projects (formerly repos, depots) and who-handles.
package operations

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

func (g *Operations) projects(a A, text *string) (Output, error) {
	op := strings.TrimSpace(a.String("operation"))
	target := strings.TrimSpace(a.String("target"))
	if a.Any("name") != nil {
		switch strings.ToLower(op) {
		case "edit", "corriger":
			if strings.TrimSpace(a.String("name")) == "" {
				return Output{}, usage("the new name is empty", "odea projects edit <display_name|id> --name <new name>")
			}
		case "propose":
			if strings.TrimSpace(a.String("name")) == "" {
				return Output{}, usage("the proposed name is empty", "odea projects propose <path> [--machine <machine>] [--name <name>]")
			}
		default:
			return Output{}, usage("--name is only used with edit or propose",
				"odea projects edit <display_name|id> --name <new name>")
		}
	}
	switch strings.ToLower(op) {
	case "", "list", "liste":
		return g.reposList(target, a.String("status"))
	case "show", "voir":
		if target == "" {
			return Output{}, usage("project name or id is missing",
				"odea projects show <display_name|id>")
		}
		return g.reposShow(target)
	case "describe", "decrire":
		if target == "" {
			return Output{}, usage("project display name is missing",
				"odea projects describe <display_name> --title ... --mission ...")
		}
		return g.reposDescribe(target, a, text)
	case "edit", "corriger":
		if target == "" {
			return Output{}, usage("project name or id is missing",
				"odea projects edit <display_name|id> --title ... --mission ... --reason ...")
		}
		return g.reposEdit(target, a, text)
	case "check", "essayer":
		if target == "" {
			return Output{}, usage("project name or id is missing",
				"odea projects check <display_name|id> --title ... --mission ...")
		}
		return g.reposCheck(target, a, text)
	case "verify", "verifier":
		if target == "" {
			return Output{}, usage("project name or id is missing",
				"odea projects verify <display_name|id>")
		}
		return g.reposVerify(target)
	case "dispute", "contester":
		if target == "" {
			return Output{}, usage("project name or id is missing",
				"odea projects dispute <display_name|id> --reason <reason>")
		}
		return g.reposDispute(target, a, text)
	case "same", "meme":
		return g.reposSame(target)
	case "unmerge", "defusionner", "separer":
		if target == "" {
			return Output{}, usage("merged project id is missing",
				"odea projects unmerge <id>")
		}
		return g.reposUnmerge(target)
	case "presence":
		if target == "" {
			return Output{}, usage("project name or id is missing",
				"odea projects presence <display_name|id> --path <path> [--role <role>]")
		}
		return g.reposPresence(target, a)
	case "propose":
		if target == "" {
			return Output{}, usage("folder path is missing",
				"odea projects propose <path> [--machine <machine>] [--name <name>]")
		}
		return g.reposPropose(target, a)
	default:
		// Free-text shorthand: `odea projects <query>`
		query := op
		if target != "" {
			query += " " + target
		}
		return g.reposList(query, a.String("status"))
	}
}

// projectsUsage names a use of `odea projects` in the usage totals: reading a
// sheet and changing one are counted apart from the list, which keeps the
// command's name. Never the word typed.
func projectsUsage(operation string) string {
	switch strings.ToLower(strings.TrimSpace(operation)) {
	case "show", "voir":
		return "projects-show"
	case "describe", "decrire", "edit", "corriger", "check", "essayer", "verify", "verifier",
		"dispute", "contester", "same", "meme", "unmerge", "defusionner", "separer", "presence", "propose":
		return "projects-edit"
	}
	return "projects"
}

func normalizeStatusFlag(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "actif", "active":
		return "active"
	case "archive", "archived":
		return "archived"
	default:
		return ""
	}
}

func (g *Operations) resolveRepo(target string) (*projectItem, any, error) {
	var item projectItem
	var raw any
	var err error
	if _, convErr := strconv.Atoi(target); convErr == nil {
		raw, err = g.getRuntime("/api/v3/projects/"+target, &item)
	} else {
		raw, err = g.getRuntime("/api/v3/projects/by-name?name="+url.QueryEscape(target), &item)
	}
	if err != nil {
		return nil, nil, err
	}
	return &item, raw, nil
}

func prependConfidentialityNotice(text string, notice string) string {
	notice = strings.TrimSpace(notice)
	if notice == "" {
		return text
	}
	return "note: " + notice + "\n" + text
}

func formatMachinePresences(presences []projectPresence, useOnlineField bool) string {
	var parts []string
	seen := make(map[string]bool)
	for _, obj := range presences {
		if obj.ArchivedAt.String() != "" {
			continue
		}
		name := obj.Machine.String()
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		rawOnline := obj.MachineOnline
		if useOnlineField {
			rawOnline = obj.Online
		}
		if len(bytes.TrimSpace(rawOnline)) > 0 {
			var online laxBool
			_ = json.Unmarshal(rawOnline, &online)
			if !online {
				parts = append(parts, name+" (offline)")
				continue
			}
		}
		parts = append(parts, name)
	}
	if len(parts) == 0 {
		return ""
	}
	return " [" + strings.Join(parts, ", ") + "]"
}

func (g *Operations) reposList(query, status string) (Output, error) {
	var params []Param
	if strings.TrimSpace(query) != "" {
		params = append(params, Param{"q", strings.TrimSpace(query)})
	}
	if st := normalizeStatusFlag(status); st != "" {
		params = append(params, Param{"status", st})
	}
	var resp projectListResponse
	raw, err := g.getRuntime("/api/v3/projects"+Q(params...), &resp)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, repo := range resp.Items {
		line := "#" + repo.ID.String() + " " + repo.DisplayName.String()
		if st := repo.Status.String(); st != "" && st != "active" {
			line += " [" + st + "]"
		}
		if m := repo.Mark.String(); m != "" {
			line += " [" + m + "]"
		}
		if repo.Stale && repo.CurrentVersion.String() != "" && repo.CurrentVersion.String() != "0" {
			line += " [stale]"
		}
		line += formatMachinePresences(repo.Presences, false)
		if repo.Sheet != nil && !repo.Sheet.absent {
			if mission := OneLine(repo.Sheet.Mission.String(), 120); mission != "" {
				line += " — " + mission
			}
		} else {
			line += " — (no sheet)"
		}
		lines = append(lines, line)
	}
	t := attached(lines)
	if t == "" {
		t = "no projects"
	}
	t = prependConfidentialityNotice(t, resp.ConfidentialityNotice.String())
	return Output{Text: t, Raw: raw}, nil
}

func appendRepoSheetLines(lines []string, sh *projectSheet) []string {
	if sh == nil || sh.absent {
		return append(lines, "(no sheet yet)")
	}
	if title := sh.Title.String(); title != "" {
		lines = append(lines, "title: "+title)
	}
	if mission := sh.Mission.String(); mission != "" {
		lines = append(lines, "mission: "+mission)
	}
	if purpose := strings.TrimSpace(sh.Purpose.String()); purpose != "" {
		lines = append(lines, "purpose: "+purpose)
	}
	if len(sh.WhatToAsk) > 0 {
		lines = append(lines, "what to ask:")
		for _, it := range sh.WhatToAsk {
			lines = append(lines, "  - "+it.String())
		}
	}
	if resp := strings.TrimSpace(sh.Responsibilities.String()); resp != "" {
		lines = append(lines, "responsibilities: "+resp)
	}
	if len(sh.OutOfScope) > 0 {
		lines = append(lines, "out of scope:")
		for _, it := range sh.OutOfScope {
			lines = append(lines, "  - "+it.String())
		}
	}
	if len(sh.References) > 0 {
		lines = append(lines, "references (internal):")
		for _, ref := range sh.References {
			lines = append(lines, "  - "+ref.Topic.String()+" -> "+ref.TargetDisplayName.String())
		}
	}
	if pk := sh.ProjectKey.String(); pk != "" {
		lines = append(lines, "project: "+pk)
	}
	return lines
}

func appendRepoMandateLines(lines []string, mnd *projectMandate) []string {
	if mnd == nil || mnd.absent || !bool(mnd.Active) {
		return lines
	}
	scope := strings.TrimSpace(mnd.Scope.String())
	if scope == "" {
		return lines
	}
	lines = append(lines, "mandate (internal): "+scope)
	if exc := strings.TrimSpace(mnd.Exceptions.String()); exc != "" {
		lines = append(lines, "  exceptions: "+exc)
	}
	var meta []string
	if by := mnd.GrantedBy.String(); by != "" {
		meta = append(meta, "by "+by)
	}
	if at := mnd.GrantedAt.String(); at != "" {
		meta = append(meta, at)
	}
	if len(meta) > 0 {
		lines = append(lines, "  granted: "+strings.Join(meta, " · "))
	}
	return lines
}

func appendRepoPresenceLines(lines []string, presences []projectPresence) []string {
	if len(presences) == 0 {
		return lines
	}
	lines = append(lines, "presences:")
	for _, p := range presences {
		pl := "  - " + p.Machine.String() + ": " + p.Path.String()
		if role := p.Role.String(); role != "" {
			pl += " (" + role + ")"
		}
		if len(bytes.TrimSpace(p.MachineOnline)) > 0 {
			var online laxBool
			_ = json.Unmarshal(p.MachineOnline, &online)
			if online {
				pl += " [online]"
			} else {
				pl += " [offline]"
			}
		}
		lines = append(lines, pl)
	}
	return lines
}

func appendRepoMetaLines(lines []string, repo *projectItem) []string {
	lines = appendRepoMandateLines(lines, repo.Mandate)
	if len(repo.ActiveAgents) > 0 {
		var handles []string
		for _, ag := range repo.ActiveAgents {
			if h := ag.Handle.String(); h != "" {
				handles = append(handles, h)
			}
		}
		if len(handles) > 0 {
			lines = append(lines, "active agents (30d): "+strings.Join(handles, ", "))
		}
	}
	return appendRepoPresenceLines(lines, repo.Presences)
}

func (g *Operations) reposShow(target string) (Output, error) {
	repo, raw, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	header := "#" + repo.ID.String() + " " + repo.DisplayName.String() + " (" + repo.Status.String() + ")"
	if ver := repo.CurrentVersion.String(); ver != "" && ver != "0" {
		header += " · v" + ver
	}
	if m := repo.Mark.String(); m != "" {
		header += " · " + m
	}
	if repo.Stale {
		header += " · stale"
	}
	lines = append(lines, header)
	if key := repo.CanonicalKey.String(); key != "" {
		lines = append(lines, "key: "+key)
	}
	if len(bytes.TrimSpace(repo.ClientZDR)) > 0 {
		var zdr laxBool
		_ = json.Unmarshal(repo.ClientZDR, &zdr)
		if zdr {
			lines = append(lines, "client_zdr: true")
		} else {
			lines = append(lines, "client_zdr: false")
		}
	}
	if mr := repo.MarkReason.String(); mr != "" {
		markLine := "mark: " + repo.Mark.String() + " — " + mr
		if mb := repo.MarkBy.String(); mb != "" {
			markLine += " (by " + mb + ")"
		}
		lines = append(lines, markLine)
	}
	lines = appendRepoSheetLines(lines, repo.Sheet)
	lines = appendRepoMetaLines(lines, repo)
	t := prependConfidentialityNotice(attached(lines), repo.ConfidentialityNotice.String())
	return Output{Text: t, Raw: raw}, nil
}

type orderedSheetBody struct {
	keys []string
	vals map[string]json.RawMessage
}

func newOrderedSheetBody() *orderedSheetBody {
	return &orderedSheetBody{vals: make(map[string]json.RawMessage)}
}

func (b *orderedSheetBody) set(k string, v any) {
	if _, ok := b.vals[k]; !ok {
		b.keys = append(b.keys, k)
	}
	if raw, ok := v.(json.RawMessage); ok {
		b.vals[k] = raw
		return
	}
	if encoded, err := json.Marshal(v); err == nil {
		b.vals[k] = encoded
	}
}

func (b *orderedSheetBody) has(k string) bool {
	_, ok := b.vals[k]
	return ok
}

func (b *orderedSheetBody) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range b.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(b.vals[k])
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func stringListFromAny(v any) []string {
	if v == nil {
		return nil
	}
	if s, ok := v.([]string); ok {
		return s
	}
	var out []string
	if raw, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func seedSheetBody(body *orderedSheetBody, text *string, existing *projectItem) error {
	if text != nil && strings.TrimSpace(*text) != "" {
		rawText := strings.TrimSpace(*text)
		var check any
		if err := json.Unmarshal([]byte(rawText), &check); err != nil {
			return usage("invalid JSON on stdin",
				"Pass a valid JSON object for sheet fields, or use --title/--mission/… options")
		}
		var om orderedMap[json.RawMessage]
		if json.Unmarshal([]byte(rawText), &om) == nil {
			for _, kv := range om.entries {
				body.set(kv.Key, kv.Val)
			}
		}
	}
	// Seed missing fields from existing sheet when editing with partial flags.
	if existing != nil && existing.SheetRaw != nil {
		for _, k := range []string{"title", "mission", "purpose", "what_to_ask", "responsibilities",
			"out_of_scope", "status", "references", "project_key"} {
			if !body.has(k) {
				if rawVal, ok := existing.SheetRaw.byKey[k]; ok && hasRawValue(rawVal) {
					body.set(k, rawVal)
				}
			}
		}
	}
	return nil
}

func applySheetFlagValues(body *orderedSheetBody, a A) {
	if v := a.String("title"); v != "" {
		body.set("title", v)
	}
	if v := a.String("mission"); v != "" {
		body.set("mission", v)
	}
	if v := a.String("purpose"); v != "" {
		body.set("purpose", v)
	}
	if asks := stringListFromAny(a.Any("ask")); len(asks) > 0 {
		body.set("what_to_ask", asks)
	}
	if v := a.String("responsibilities"); v != "" {
		body.set("responsibilities", v)
	}
	if oos := stringListFromAny(a.Any("out-of-scope")); len(oos) > 0 {
		body.set("out_of_scope", oos)
	}
	if refsRaw := stringListFromAny(a.Any("ref")); len(refsRaw) > 0 {
		type refBody struct {
			Topic             string `json:"topic"`
			TargetDisplayName string `json:"target_display_name,omitempty"`
		}
		var refs []refBody
		for _, item := range refsRaw {
			parts := strings.SplitN(item, "|", 2)
			refObj := refBody{Topic: strings.TrimSpace(parts[0])}
			if len(parts) == 2 {
				refObj.TargetDisplayName = strings.TrimSpace(parts[1])
			}
			refs = append(refs, refObj)
		}
		body.set("references", refs)
	}
	if v := a.String("project"); v != "" {
		body.set("project_key", v)
	}
	if st := normalizeStatusFlag(a.String("status")); st != "" {
		body.set("status", st)
	}
	if v := a.String("reason"); v != "" {
		body.set("reason", v)
	}
}

func buildSheetBody(a A, text *string, existing *projectItem) (*orderedSheetBody, error) {
	body := newOrderedSheetBody()
	if err := seedSheetBody(body, text, existing); err != nil {
		return nil, err
	}
	applySheetFlagValues(body, a)
	if a.Any("version") != nil {
		body.set("base_version", a.Any("version"))
	} else if !body.has("base_version") && existing != nil {
		ver, ok := existing.CurrentVersion.Int64()
		if !ok {
			ver = 0
		}
		body.set("base_version", ver)
	}
	if unknown := apiv3.SheetWriteUnknownFields(body.keys); len(unknown) > 0 {
		why, whatToDo, _ := apiv3.SheetWriteRefusal(unknown)
		return nil, &local.LocalRefusal{
			Code:     string(apiv3.CodeInvalidFields),
			Why:      why,
			WhatToDo: whatToDo,
		}
	}
	return body, nil
}
