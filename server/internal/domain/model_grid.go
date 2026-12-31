package domain

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"odea/server/models"
)

// Stands for a version number and for nothing else: neither '-fast', nor '-thinking', nor an effort.
const versionMark = "{version}"

const versionPattern = `(\d+(?:-\d+)*)`

// Model ids are matched against data files, never by a rule written for one model name.
type modelLine struct {
	model        AvailableModel
	versioned    bool
	full, prefix *regexp.Regexp
}

var (
	shippedFiles = mustReadModelFiles(models.FS)
	modelGrid    = gridOf(shippedFiles, nil)
)

type ModelFile struct {
	Provider string          `json:"provider"`
	Models   []ModelFileLine `json:"models"`
}

type ModelFileLine struct {
	Model  string `json:"model"`
	Effort string `json:"effort,omitempty"`
	Level  string `json:"level"`
	UpTo   string `json:"up_to,omitempty"`
}

type toolModels struct {
	tool string
	file ModelFile
}

func (f toolModels) gridKey() string {
	return f.tool + "|" + f.file.Provider
}

func splitModelFileStem(stem string) (tool, providerSuffix string, hasSuffix bool) {
	if t, p, ok := strings.Cut(stem, "__"); ok {
		return t, p, true
	}
	return stem, "", false
}

func mustReadModelFiles(fsys fs.FS) []toolModels {
	files, problems := readModelFiles(fsys)
	if len(files) == 0 || len(problems) > 0 {
		panic(fmt.Sprintf("model grid: %d file(s), %v", len(files), problems))
	}
	return files
}

func readModelFiles(fsys fs.FS) (files []toolModels, problems []error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, []error{err}
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		stem, isModels := strings.CutSuffix(e.Name(), ".json")
		if !isModels {
			continue
		}
		raw, err := fs.ReadFile(fsys, e.Name())
		if err == nil {
			var file ModelFile
			if file, err = parseModelFile(stem, raw); err == nil {
				tool, _, _ := splitModelFileStem(stem)
				files = append(files, toolModels{tool: tool, file: file})
				continue
			}
		}
		problems = append(problems, fmt.Errorf("%s: %w", e.Name(), err))
	}
	return files, problems
}

// Called at start-up, before anything reads the grid.
func LoadInstanceModels(fsys fs.FS) (tools []string, problems []error) {
	files, problems := readModelFiles(fsys)
	for _, f := range files {
		tools = append(tools, f.tool)
	}
	modelGrid = gridOf(shippedFiles, files)
	return tools, problems
}

func gridOf(shipped, instance []toolModels) []modelLine {
	own := make(map[string][]ModelFileLine)
	for _, f := range instance {
		own[f.gridKey()] = f.file.Models
	}
	var out []modelLine
	done := make(map[string]bool)
	for _, f := range append(append([]toolModels(nil), shipped...), instance...) {
		k := f.gridKey()
		if done[k] {
			continue
		}
		done[k] = true
		if lines := own[k]; len(lines) > 0 {
			f.file.Models = append([]ModelFileLine(nil), f.file.Models...)
			merged := len(f.file.Models)
			at := make(map[string]int)
			for i, l := range f.file.Models {
				at[l.key()] = i
			}
			for _, l := range lines {
				if i, ok := at[l.key()]; ok {
					f.file.Models[i] = l
				} else {
					f.file.Models = append(f.file.Models, l)
				}
			}
			// While settings ids are given, the instance's lines come after, so that the shipped ids do not change.
			all := f.lines()
			out = append(append(out, all[merged:]...), all[:merged]...)
			continue
		}
		out = append(out, f.lines()...)
	}
	return out
}

func (l ModelFileLine) key() string { return normalizeModelID(l.Model) + "|" + l.Effort }

func (f toolModels) lines() []modelLine {
	first := make(map[string]bool)
	out := make([]modelLine, 0, len(f.file.Models))
	for _, l := range f.file.Models {
		id := normalizeModelID(l.Model)
		expr := strings.Replace(regexp.QuoteMeta(id), regexp.QuoteMeta(versionMark), versionPattern, 1)
		rank, _ := rankOfLevel(l.Level)
		upToRank := 0
		if l.UpTo != "" {
			upToRank, _ = rankOfLevel(l.UpTo)
		}
		line := modelLine{
			model:     AvailableModel{ID: l.Model, Rank: rank, UpToRank: upToRank, Account: f.file.Provider, Tool: f.tool, Effort: l.Effort},
			versioned: strings.Contains(id, versionMark),
			full:      regexp.MustCompile(`^` + expr + `$`),
			prefix:    regexp.MustCompile(`^(` + expr + `)(?:-.*)?$`),
		}
		if first[id] {
			line.model.SettingsID = l.Model + "-" + l.Effort
		}
		first[id] = true
		out = append(out, line)
	}
	return out
}

func rankOfLevel(level string) (int, bool) {
	for rank, name := range LevelRoles {
		if name == level {
			return rank, true
		}
	}
	return 0, false
}

func knownGridProvider(prov string) bool {
	return ActiveModelCatalog().KnownProvider(prov)
}

func parseModelFile(stem string, raw []byte) (ModelFile, error) {
	var file ModelFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return ModelFile{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return ModelFile{}, fmt.Errorf("something follows the file's object")
	}
	tool, suffix, hasSuffix := splitModelFileStem(stem)
	cat := ActiveModelCatalog()
	if cat.ProviderOfTool(tool) == "" || cat.NormalizeToolAlias(tool) != tool {
		return ModelFile{}, fmt.Errorf("unknown tool %q", tool)
	}
	prov := strings.ToLower(strings.TrimSpace(file.Provider))
	if !knownGridProvider(prov) {
		return ModelFile{}, fmt.Errorf("unknown provider %q", file.Provider)
	}
	if hasSuffix && (suffix == "" || suffix != prov) {
		return ModelFile{}, fmt.Errorf("filename provider suffix %q does not match provider %q", suffix, prov)
	}
	file.Provider = prov
	seen := make(map[string]bool)
	for i, l := range file.Models {
		id := normalizeModelID(l.Model)
		rank, known := rankOfLevel(l.Level)
		switch {
		case id == "" || id != strings.ReplaceAll(l.Model, ".", "-") || strings.Count(id, versionMark) > 1:
			return ModelFile{}, fmt.Errorf("line %d: invalid model %q (lowercase, without a path)", i+1, l.Model)
		case !known:
			return ModelFile{}, fmt.Errorf("line %d: unknown level %q", i+1, l.Level)
		case l.Effort != "" && effortOrder[l.Effort] == 0:
			return ModelFile{}, fmt.Errorf("line %d: unknown effort %q", i+1, l.Effort)
		case seen[l.key()]:
			return ModelFile{}, fmt.Errorf("line %d: %s is listed twice", i+1, l.Model)
		}
		if l.UpTo != "" {
			upToRank, ok := rankOfLevel(l.UpTo)
			if !ok {
				return ModelFile{}, fmt.Errorf("line %d: unknown up_to level %q", i+1, l.UpTo)
			}
			if upToRank <= rank || upToRank >= MaxRank {
				return ModelFile{}, fmt.Errorf("line %d: invalid up_to %q for level %q (must be strictly above level and below max)", i+1, l.UpTo, l.Level)
			}
		}
		seen[l.key()] = true
	}
	return file, nil
}

func normalizeModelID(modelID string) string {
	return strings.ReplaceAll(CanonicalModelID(modelID), ".", "-")
}

func ShippedModels() []AvailableModel {
	out := make([]AvailableModel, 0, len(modelGrid))
	for _, l := range modelGrid {
		if !l.versioned {
			out = append(out, l.model)
		}
	}
	return out
}

func ModelsFor(insts []Installation) []AvailableModel {
	declared := make(map[string]map[string]string)
	for _, inst := range insts {
		tool := strings.ToLower(NormalizeToolAlias(inst.Tool))
		addDeclared := func(list []declaredModel) {
			for _, m := range list {
				if declared[tool] == nil {
					declared[tool] = make(map[string]string)
				}
				if id := normalizeModelID(m.id); declared[tool][id] == "" {
					declared[tool][id] = m.id
				}
			}
		}
		addDeclared(declaredModels(inst.Capabilities))
		for _, ia := range inst.Accounts {
			if len(ia.Models) > 0 {
				addDeclared(declaredModelsFromArray(ia.Models))
			}
		}
	}
	out := make([]AvailableModel, 0, len(modelGrid))
	for _, l := range modelGrid {
		if m, ok := l.declaredAs(declared[l.model.Tool]); ok {
			out = append(out, m)
		}
	}
	return out
}

func (l modelLine) declaredAs(ids map[string]string) (AvailableModel, bool) {
	if !l.versioned {
		return l.model, true
	}
	if l.namedOutright(ids) {
		return AvailableModel{}, false
	}
	newest, best := "", []int(nil)
	for id, raw := range ids {
		m := l.full.FindStringSubmatch(id)
		if m == nil {
			continue
		}
		v := versionNumbers(m[1])
		if c := compareVersions(v, best); newest == "" || c > 0 || (c == 0 && raw < newest) {
			newest, best = raw, v
		}
	}
	if newest == "" {
		return AvailableModel{}, false
	}
	m := l.model
	m.ID = newest
	if m.SettingsID != "" {
		m.SettingsID = newest + "-" + m.Effort
	}
	return m, true
}

func (l modelLine) namedOutright(declared map[string]string) bool {
	for _, o := range modelGrid {
		if o.versioned || o.model.Tool != l.model.Tool || o.model.Account != l.model.Account || o.model.Rank != l.model.Rank || o.model.Effort != l.model.Effort {
			continue
		}
		id := normalizeModelID(o.model.ID)
		if !l.full.MatchString(id) {
			continue
		}
		for _, suffix := range []string{"", "-medium", "-high", "-low"} {
			if declared[id+suffix] != "" {
				return true
			}
		}
	}
	return false
}

// versionNumbers splits a version; a date ("20261201") says nothing of it.
func versionNumbers(v string) []int {
	var out []int
	for _, part := range strings.Split(v, "-") {
		if n, err := strconv.Atoi(part); err == nil && n < 10000 {
			out = append(out, n)
		}
	}
	return out
}

func compareVersions(a, b []int) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] - b[i]
		}
	}
	return len(a) - len(b)
}

func gridLine(tool, modelID, effort string) (AvailableModel, bool) {
	return gridLineForAccount(tool, "", modelID, effort)
}

// A name shared by two providers of the same tool ('free' on opencode) never leaks the other provider's line.
func gridLineForProvider(tool, provider, modelID, effort string) (AvailableModel, bool) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return gridLine(tool, modelID, effort)
	}
	return gridLineForAccount(tool, provider, modelID, effort)
}

func gridLineForAccount(tool, account, modelID, effort string) (AvailableModel, bool) {
	id := normalizeModelID(modelID)
	if id == "" {
		return AvailableModel{}, false
	}
	eff := strings.ToLower(strings.TrimSpace(effort))
	names := []string{id}
	if eff != "" && !strings.HasSuffix(id, "-"+eff) {
		names = []string{id + "-" + eff, id}
	}
	tools := []string{NormalizeToolAlias(tool)}
	if tools[0] != "" {
		tools = append(tools, "")
	}
	for _, name := range names {
		for _, n := range []string{name, name + "-medium"} {
			for _, t := range tools {
				if line, ok := bestGridLineForAccount(t, account, n, eff); ok {
					return line, true
				}
			}
		}
	}
	return AvailableModel{}, false
}

func bestGridLineForAccount(tool, account, name, effort string) (AvailableModel, bool) {
	var best *modelLine
	base := ""
	for i := range modelGrid {
		l := &modelGrid[i]
		if tool != "" && !strings.EqualFold(l.model.Tool, tool) {
			continue
		}
		if account != "" && !strings.EqualFold(l.model.Account, account) {
			continue
		}
		m := l.prefix.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		if best == nil || (best.versioned && !l.versioned) || (best.versioned == l.versioned && len(m[1]) > len(base)) {
			best, base = l, m[1]
		}
	}
	if best == nil {
		return AvailableModel{}, false
	}
	if effort == "" {
		effort = name[strings.LastIndexByte(name, '-')+1:]
	}
	out := best.model
	for _, l := range modelGrid {
		need := effortOrder[l.model.Effort]
		if l.model.Tool == out.Tool && l.model.Account == out.Account && l.model.ID == best.model.ID &&
			need <= effortOrder[effort] && need > effortOrder[out.Effort] {
			out = l.model
		}
	}
	if best.versioned {
		out.ID = base
		if out.SettingsID != "" {
			out.SettingsID = base + "-" + out.Effort
		}
	}
	return out, true
}

func gridOrder(model AvailableModel) int {
	tool := strings.ToLower(NormalizeToolAlias(cmp.Or(model.GridTool, model.Tool)))
	account := canonicalProvider(model.Account)
	id := normalizeModelID(model.ID)
	if id == "" {
		return len(modelGrid)
	}
	effort := strings.ToLower(strings.TrimSpace(model.Effort))
	bestIdx, bestExactAcc, bestVer, bestLen, bestEff := len(modelGrid), false, true, -1, false
	for idx := range modelGrid {
		line := &modelGrid[idx]
		if tool != "" && !strings.EqualFold(line.model.Tool, tool) {
			continue
		}
		exactAcc := account == "" || strings.EqualFold(line.model.Account, account)
		if !exactAcc && !strings.EqualFold(line.model.Account, LocalAccountProvider) {
			continue
		}
		if effort != "" && line.model.Effort != "" && !strings.EqualFold(line.model.Effort, effort) {
			continue
		}
		match := line.prefix.FindStringSubmatch(id)
		if match == nil {
			continue
		}
		effMatch := strings.EqualFold(line.model.Effort, effort)
		better := bestIdx == len(modelGrid) ||
			(exactAcc && !bestExactAcc) ||
			(exactAcc == bestExactAcc && bestVer && !line.versioned) ||
			(exactAcc == bestExactAcc && bestVer == line.versioned && len(match[1]) > bestLen) ||
			(exactAcc == bestExactAcc && bestVer == line.versioned && len(match[1]) == bestLen && effMatch && !bestEff)
		if better {
			bestIdx, bestExactAcc, bestVer, bestLen, bestEff = idx, exactAcc, line.versioned, len(match[1]), effMatch
		}
	}
	return bestIdx
}

func ExpandLocalGridModels(catalog []AvailableModel, accounts []ToolAccount) []AvailableModel {
	if len(accounts) == 0 {
		return catalog
	}
	var localProviders []string
	seen := make(map[string]bool)
	for _, acc := range accounts {
		if EffectiveAccountBillingTier(acc) != BillingTierLocal {
			continue
		}
		prov := strings.ToLower(strings.TrimSpace(acc.Provider))
		if prov == "" || seen[prov] {
			continue
		}
		seen[prov] = true
		localProviders = append(localProviders, prov)
	}
	out := make([]AvailableModel, 0, len(catalog))
	for _, m := range catalog {
		if strings.EqualFold(strings.TrimSpace(m.Account), "local") {
			for _, prov := range localProviders {
				dup := m
				dup.Account = prov
				out = append(out, dup)
			}
			continue
		}
		out = append(out, m)
	}
	return out
}
