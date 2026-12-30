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
	if a.Has("name") {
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
	if a.Has("color") {
		if o := strings.ToLower(op); o != "edit" && o != "corriger" {
			return Output{}, usage("--color is only used with edit", colorUsage)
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
		if a.Has("color") {
			return g.reposColor(target, a, text)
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
				"odea projects presence <display_name|id> --path <path> [--role <role>] [--confirm]")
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

func (g *Operations) resolveRepo(target string) (*apiv3.ProjectView, *orderedMap[json.RawMessage], json.RawMessage, error) {
	path := "/api/v3/projects/by-name?name=" + url.QueryEscape(target)
	if _, convErr := strconv.Atoi(target); convErr == nil {
		path = "/api/v3/projects/" + target
	}
	raw, err := g.sendRuntime("GET", path, nil, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	var item apiv3.ProjectView
	decodeProjectReply(raw, &item)
	return &item, extractProjectSheetRaw(raw), raw, nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func prependConfidentialityNotice(text string, notice string) string {
	notice = strings.TrimSpace(notice)
	if notice == "" {
		return text
	}
	return "note: " + notice + "\n" + text
}

func formatMachinePresences(presences []apiv3.Presence, onlineKnown []bool) string {
	var parts []string
	seen := make(map[string]bool)
	for i, obj := range presences {
		if derefStr(obj.ArchivedAt) != "" || obj.Machine == "" || seen[obj.Machine] {
			continue
		}
		seen[obj.Machine] = true
		if i < len(onlineKnown) && onlineKnown[i] && !obj.MachineOnline {
			parts = append(parts, obj.Machine+" (offline)")
			continue
		}
		parts = append(parts, obj.Machine)
	}
	if len(parts) == 0 {
		return ""
	}
	return " [" + strings.Join(parts, ", ") + "]"
}

func formatWhoHandlesMachines(machines []apiv3.RepoMachineSummary, onlineKnown []bool) string {
	var parts []string
	seen := make(map[string]bool)
	for i, m := range machines {
		if m.Machine == "" || seen[m.Machine] {
			continue
		}
		seen[m.Machine] = true
		if i < len(onlineKnown) && onlineKnown[i] && !m.Online {
			parts = append(parts, m.Machine+" (offline)")
			continue
		}
		parts = append(parts, m.Machine)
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
	raw, err := g.sendRuntime("GET", "/api/v3/projects"+Q(params...), nil, nil)
	if err != nil {
		return Output{}, err
	}
	var resp apiv3.ProjectListResponse
	decodeProjectReply(raw, &resp)
	rawItems := rawArrayObjects(raw, "items")
	var lines []string
	for i, repo := range resp.Items {
		line := "#" + strconv.FormatInt(repo.ID, 10) + " " + repo.DisplayName
		if st := string(repo.Status); st != "" && st != "active" {
			line += " [" + st + "]"
		}
		if m := derefStr(repo.Mark); m != "" {
			line += " [" + m + "]"
		}
		if repo.Stale && repo.CurrentVersion > 0 {
			line += " [stale]"
		}
		var onlineKnown []bool
		if i < len(rawItems) {
			onlineKnown = rawArrayFieldFlags(rawItems[i], "presences", "machine_online")
		}
		line += formatMachinePresences(repo.Presences, onlineKnown)
		if repo.Sheet != nil {
			if mission := OneLine(repo.Sheet.Mission, 120); mission != "" {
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
	t = prependConfidentialityNotice(t, resp.ConfidentialityNotice)
	return Output{Text: t, Raw: raw}, nil
}

func appendRepoSheetLines(lines []string, sh *apiv3.SheetVersion) []string {
	if sh == nil {
		return append(lines, "(no sheet yet)")
	}
	if sh.Title != "" {
		lines = append(lines, "title: "+sh.Title)
	}
	if sh.Mission != "" {
		lines = append(lines, "mission: "+sh.Mission)
	}
	if purpose := strings.TrimSpace(sh.Purpose); purpose != "" {
		lines = append(lines, "purpose: "+purpose)
	}
	if len(sh.WhatToAsk) > 0 {
		lines = append(lines, "what to ask:")
		for _, it := range sh.WhatToAsk {
			lines = append(lines, "  - "+it)
		}
	}
	if resp := strings.TrimSpace(sh.Responsibilities); resp != "" {
		lines = append(lines, "responsibilities: "+resp)
	}
	if len(sh.OutOfScope) > 0 {
		lines = append(lines, "out of scope:")
		for _, it := range sh.OutOfScope {
			lines = append(lines, "  - "+it)
		}
	}
	if sh.LastingKnowledge != "" {
		lines = append(lines, "lasting decisions and tasks: "+sh.LastingKnowledge)
	}
	if len(sh.References) > 0 {
		lines = append(lines, "references (internal):")
		for _, ref := range sh.References {
			lines = append(lines, "  - "+ref.Topic+" -> "+ref.TargetDisplayName)
		}
	}
	if pk := derefStr(sh.ProjectKey); pk != "" {
		lines = append(lines, "project: "+pk)
	}
	return lines
}

func appendRepoMandateLines(lines []string, mnd *apiv3.Mandate) []string {
	if mnd == nil || !mnd.Active {
		return lines
	}
	scope := strings.TrimSpace(mnd.Scope)
	if scope == "" {
		return lines
	}
	lines = append(lines, "mandate (internal): "+scope)
	if exc := strings.TrimSpace(mnd.Exceptions); exc != "" {
		lines = append(lines, "  exceptions: "+exc)
	}
	var meta []string
	if mnd.GrantedBy != "" {
		meta = append(meta, "by "+mnd.GrantedBy)
	}
	if mnd.GrantedAt != "" {
		meta = append(meta, mnd.GrantedAt)
	}
	if len(meta) > 0 {
		lines = append(lines, "  granted: "+strings.Join(meta, " · "))
	}
	return lines
}

func appendRepoPresenceLines(lines []string, presences []apiv3.Presence, onlineKnown []bool) []string {
	if len(presences) == 0 {
		return lines
	}
	lines = append(lines, "presences:")
	for i, p := range presences {
		pl := "  - " + p.Machine + ": " + p.Path
		if p.Role != "" {
			pl += " (" + p.Role + ")"
		}
		if i < len(onlineKnown) && onlineKnown[i] {
			if p.MachineOnline {
				pl += " [online]"
			} else {
				pl += " [offline]"
			}
		}
		lines = append(lines, pl)
	}
	return lines
}

func appendRepoMetaLines(lines []string, repo *apiv3.ProjectView, onlineKnown []bool) []string {
	lines = appendRepoMandateLines(lines, repo.Mandate)
	if len(repo.ActiveAgents) > 0 {
		var handles []string
		for _, ag := range repo.ActiveAgents {
			if ag.Handle != "" {
				handles = append(handles, ag.Handle)
			}
		}
		if len(handles) > 0 {
			lines = append(lines, "active agents (30d): "+strings.Join(handles, ", "))
		}
	}
	return appendRepoPresenceLines(lines, repo.Presences, onlineKnown)
}

func (g *Operations) reposShow(target string) (Output, error) {
	repo, _, raw, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	header := "#" + strconv.FormatInt(repo.ID, 10) + " " + repo.DisplayName + " (" + string(repo.Status) + ")"
	if repo.CurrentVersion > 0 {
		header += " · v" + strconv.Itoa(repo.CurrentVersion)
	}
	if m := derefStr(repo.Mark); m != "" {
		header += " · " + m
	}
	if repo.Stale {
		header += " · stale"
	}
	lines = append(lines, header)
	if repo.CanonicalKey != "" {
		lines = append(lines, "key: "+repo.CanonicalKey)
	}
	if rawHasNonNullField(raw, "client_zdr") {
		if repo.ClientZDR {
			lines = append(lines, "client_zdr: true")
		} else {
			lines = append(lines, "client_zdr: false")
		}
	}
	if mr := derefStr(repo.MarkReason); mr != "" {
		markLine := "mark: " + derefStr(repo.Mark) + " — " + mr
		if mb := derefStr(repo.MarkBy); mb != "" {
			markLine += " (by " + mb + ")"
		}
		lines = append(lines, markLine)
	}
	lines = appendRepoSheetLines(lines, repo.Sheet)
	lines = appendRepoMetaLines(lines, repo, rawArrayFieldFlags(raw, "presences", "machine_online"))
	t := prependConfidentialityNotice(attached(lines), repo.ConfidentialityNotice)
	return Output{Text: t, Raw: raw}, nil
}

type orderedSheetBody struct {
	keys []string
	vals map[string]json.RawMessage
}

func newOrderedSheetBody() *orderedSheetBody {
	return &orderedSheetBody{vals: make(map[string]json.RawMessage)}
}

func (b *orderedSheetBody) setRaw(k string, raw json.RawMessage) {
	if _, ok := b.vals[k]; !ok {
		b.keys = append(b.keys, k)
	}
	b.vals[k] = raw
}

func (b *orderedSheetBody) setString(k, v string) {
	if encoded, err := json.Marshal(v); err == nil {
		b.setRaw(k, encoded)
	}
}

func (b *orderedSheetBody) setStrings(k string, v []string) {
	if encoded, err := json.Marshal(v); err == nil {
		b.setRaw(k, encoded)
	}
}

func (b *orderedSheetBody) setInt64(k string, v int64) {
	b.setRaw(k, strconv.AppendInt(nil, v, 10))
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
	return asShown(buf.Bytes()), nil
}

func seedSheetBody(body *orderedSheetBody, text *string, existingSheetRaw *orderedMap[json.RawMessage]) error {
	if text != nil && strings.TrimSpace(*text) != "" {
		rawText := strings.TrimSpace(*text)
		if !json.Valid([]byte(rawText)) {
			return usage("invalid JSON on stdin",
				"Pass a valid JSON object for sheet fields, or use --title/--mission/… options")
		}
		var om orderedMap[json.RawMessage]
		if json.Unmarshal([]byte(rawText), &om) == nil {
			for _, kv := range om.entries {
				body.setRaw(kv.Key, kv.Val)
			}
		}
	}
	// Seed missing fields from existing sheet when editing with partial flags.
	if existingSheetRaw != nil {
		for _, k := range []string{"title", "mission", "purpose", "what_to_ask", "responsibilities",
			"out_of_scope", "status", "references", "project_key"} {
			if !body.has(k) {
				if rawVal, ok := existingSheetRaw.byKey[k]; ok && hasRawValue(rawVal) {
					body.setRaw(k, rawVal)
				}
			}
		}
	}
	return nil
}

func applySheetFlagValues(body *orderedSheetBody, a A) {
	if v := a.String("title"); v != "" {
		body.setString("title", v)
	}
	if v := a.String("mission"); v != "" {
		body.setString("mission", v)
	}
	if v := a.String("purpose"); v != "" {
		body.setString("purpose", v)
	}
	if asks := argStringList(a, "ask"); len(asks) > 0 {
		body.setStrings("what_to_ask", asks)
	}
	if v := a.String("responsibilities"); v != "" {
		body.setString("responsibilities", v)
	}
	if oos := argStringList(a, "out-of-scope"); len(oos) > 0 {
		body.setStrings("out_of_scope", oos)
	}
	if refsRaw := argStringList(a, "ref"); len(refsRaw) > 0 {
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
		if encoded, err := json.Marshal(refs); err == nil {
			body.setRaw("references", encoded)
		}
	}
	if a.Has("lasting") {
		body.setString("lasting_knowledge", a.String("lasting"))
	}
	if v := a.String("project"); v != "" {
		body.setString("project_key", v)
	}
	if st := normalizeStatusFlag(a.String("status")); st != "" {
		body.setString("status", st)
	}
	if v := a.String("reason"); v != "" {
		body.setString("reason", v)
	}
}

func buildSheetBody(a A, text *string, existing *apiv3.ProjectView, existingSheetRaw *orderedMap[json.RawMessage]) (*orderedSheetBody, error) {
	body := newOrderedSheetBody()
	if err := seedSheetBody(body, text, existingSheetRaw); err != nil {
		return nil, err
	}
	applySheetFlagValues(body, a)
	if a.Has("version") {
		if encoded, err := json.Marshal(a["version"]); err == nil {
			body.setRaw("base_version", encoded)
		}
	} else if !body.has("base_version") && existing != nil {
		body.setInt64("base_version", int64(existing.CurrentVersion))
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
