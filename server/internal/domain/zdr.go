package domain

import (
	"path"
	"strings"
	"unicode"

	"odea/shared/apiv3"
)

const (
	ChoiceStateConfirmed = "confirmed"
	ChoiceStateExcluded  = "excluded"
)

type DeclaredRepo struct {
	Name      string
	Path      string
	ToApprove bool
	Tool      string
}

type UnapprovedRepository struct {
	Repo string
	Key  string
	Path string
}

func ZDRAllowedProviders(accounts []ToolAccount) map[string]bool {
	out := make(map[string]bool)
	for _, acc := range accounts {
		if accountZDR(acc) {
			out[SubscriptionKey(acc.ID, acc.Provider)] = true
		}
		prov := strings.ToLower(strings.TrimSpace(acc.Provider))
		if prov != "" && providerZDR(prov, accounts) {
			out[prov] = true
		}
	}
	return out
}

func SupervisedProviders(accounts []ToolAccount) map[string]bool {
	out := make(map[string]bool)
	supByProv := make(map[string]bool)
	unsupByProv := make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		if acc.Supervised {
			out[SubscriptionKey(acc.ID, acc.Provider)] = true
			if prov != "" {
				supByProv[prov] = true
			}
		} else if prov != "" {
			unsupByProv[prov] = true
		}
	}
	for prov := range supByProv {
		if !unsupByProv[prov] {
			out[prov] = true
		}
	}
	return out
}

func isWindowsDrivePath(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	isAlpha := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
	return isAlpha && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 32 {
			return true
		}
	}
	return false
}

func cleanWindowsPath(v string) string {
	if len(v) == 0 || len(v) > 1024 || !isWindowsDrivePath(v) || hasControlChar(v) {
		return ""
	}
	rest := v[3:]
	if rest != "" {
		for _, part := range strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' }) {
			if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `<>:"|?*`) {
				return ""
			}
		}
		if strings.Contains(rest, "//") || strings.Contains(rest, `\\`) ||
			strings.Contains(rest, `/\`) || strings.Contains(rest, `\/`) ||
			strings.HasSuffix(rest, "/") || strings.HasSuffix(rest, `\`) {
			return ""
		}
	}
	return v
}

func cleanHostPath(v string) string {
	if len(v) == 0 || len(v) > 1024 || hasControlChar(v) {
		return ""
	}
	if isWindowsDrivePath(v) {
		return cleanWindowsPath(v)
	}
	if !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") {
		return ""
	}
	if path.Clean(v) != v {
		return ""
	}
	return v
}

func CanonicalRepoPathKey(rawPath string) string {
	s := strings.TrimSpace(rawPath)
	if s == "" {
		return ""
	}
	if isWindowsDrivePath(s) {
		stripped := strings.TrimRight(s, `/\`)
		if len(stripped) <= 2 {
			return ""
		}
		clean := cleanWindowsPath(stripped)
		if clean == "" || len(clean) <= 3 {
			return ""
		}
		return RepoPathKey(clean)
	}
	stripped := strings.TrimRight(s, "/")
	if stripped == "" {
		return ""
	}
	clean := cleanHostPath(stripped)
	if clean == "" || clean == "/" {
		return ""
	}
	return RepoPathKey(clean)
}

// Windows and POSIX paths never match each other.
func UnderRootPath(child, root string) bool {
	c, r := RepoPathKey(child), RepoPathKey(root)
	if c == "" || r == "" {
		return false
	}
	win := IsWindowsStylePath(c)
	if win != IsWindowsStylePath(r) {
		return false
	}
	sep := "/"
	if win {
		sep = `\`
	}
	return c == r || strings.HasPrefix(c, strings.TrimRight(r, sep)+sep)
}

func normalizeZDRChoiceKind(kind string) ChoiceKind {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "depot", "repository":
		return ChoiceKindRepository
	case "racine", "root":
		return ChoiceKindRoot
	case "racine_confiance", "trusted_root":
		return ChoiceKindTrustedRoot
	default:
		return ChoiceKind(strings.ToLower(strings.TrimSpace(kind)))
	}
}

func normalizeRepoNameKey(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '-' {
			b.WriteByte('_')
		} else {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func ExtractDeclaredRepos(rawCaps []byte) []DeclaredRepo {
	if len(rawCaps) == 0 {
		return nil
	}
	caps := ReadCapabilities(rawCaps)
	out := make([]DeclaredRepo, 0)
	seen := make(map[string]struct{})
	add := func(name, rawPath string, toApprove bool) {
		name = strings.TrimSpace(name)
		p := strings.TrimSpace(rawPath)
		if name == "" && p == "" {
			return
		}
		k := name + "|" + p
		if _, dup := seen[k]; dup {
			return
		}
		seen[k] = struct{}{}
		out = append(out, DeclaredRepo{
			Name:      name,
			Path:      p,
			ToApprove: toApprove,
		})
	}
	for _, item := range caps.RepositoryEntries() {
		repo, text := apiv3.DecodeStoredRepository(item)
		if text != "" {
			add(text, "", false)
			continue
		}
		add(repo.Name, repo.Path, repo.ToApprove)
	}
	return out
}

func PrepareDeclarations(installations []Installation) []DeclaredRepo {
	var out []DeclaredRepo
	for _, inst := range installations {
		for _, entry := range ExtractDeclaredRepos(inst.Capabilities) {
			entry.Tool = inst.Tool
			out = append(out, entry)
		}
	}
	return out
}

func DeclaredRepositoryPaths(declared []DeclaredRepo, repo string) []string {
	targetKey := normalizeRepoNameKey(repo)
	if targetKey == "" {
		return nil
	}
	var found []string
	seen := make(map[string]struct{})
	for _, entry := range declared {
		if normalizeRepoNameKey(entry.Name) != targetKey {
			continue
		}
		key := CanonicalRepoPathKey(entry.Path)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			found = append(found, key)
		}
	}
	return found
}

func lexicalPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if IsWindowsStylePath(s) {
		return strings.ReplaceAll(path.Clean(strings.ReplaceAll(s, `\`, "/")), "/", `\`)
	}
	return path.Clean(s)
}

// The folder designates the project when both are given, as it does on the machine.
// A project neither declared nor decided on is unknown here (nil): the machine judges it.
func RepositoryToApprove(tool string, installations []Installation, repo, folder string, choices []InventoryChoice) *UnapprovedRepository {
	aimed, repoKey := aimedRepository(tool, PrepareDeclarations(installations), repo, folder, choices)
	if aimed == nil {
		return nil
	}
	if repositoryApproved(aimed, repoKey, choices) {
		return nil
	}
	return &UnapprovedRepository{
		Repo: aimed.Name,
		Key:  repoKey,
		Path: aimed.Path,
	}
}

// The one decision the launch refusal and the launch offer share.
// A project the connector declares to approve is lifted only by the owner's confirmation of that project, not by a trusted root covering it.
func repositoryApproved(aimed *DeclaredRepo, repoKey string, choices []InventoryChoice) bool {
	return RepositoryLaunchApproved(aimed.ToApprove, repoKey, choices)
}

func RepositoryLaunchApproved(toApprove bool, repoKey string, choices []InventoryChoice) bool {
	if toApprove {
		return inventoryChoiceState(cleanRepoPathKey(repoKey), choices) == ChoiceStateConfirmed
	}
	approved, _ := CheckRepositoryApproval(repoKey, choices)
	return approved
}

func aimedRepository(tool string, declared []DeclaredRepo, repo, folder string, choices []InventoryChoice) (*DeclaredRepo, string) {
	// The launched tool's own names come first: they resolve the project on the machine.
	normTool := strings.ToLower(NormalizeToolAlias(tool))
	var known, others []DeclaredRepo
	for _, entry := range declared {
		if strings.EqualFold(NormalizeToolAlias(entry.Tool), normTool) {
			known = append(known, entry)
		} else {
			others = append(others, entry)
		}
	}
	known = append(known, others...)
	for _, c := range choices {
		if normalizeZDRChoiceKind(c.Kind) == ChoiceKindRepository {
			known = append(known, DeclaredRepo{Path: c.Key})
		}
	}

	var (
		aimed   *DeclaredRepo
		repoKey string
	)
	if cd := CanonicalRepoPathKey(lexicalPath(folder)); cd != "" {
		for i := range known {
			k := CanonicalRepoPathKey(known[i].Path)
			if k != "" && len(k) > len(repoKey) && UnderRootPath(cd, k) {
				aimed, repoKey = &known[i], k
			}
		}
	}
	if want := normalizeRepoNameKey(repo); aimed == nil && want != "" {
		for i := range known {
			k := CanonicalRepoPathKey(known[i].Path)
			if k != "" && normalizeRepoNameKey(known[i].Name) == want {
				aimed, repoKey = &known[i], k
				break
			}
		}
	}
	return aimed, repoKey
}
