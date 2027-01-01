package installation

// The tools' `agora` skill was the first doc an agent read. An old v1 one (naming a v1
// route and no /v2/ route) is proposed for removal, nothing ticked, links never followed.
// The minimal skill is removed only when its exact content matches: a modified one stays.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/stale"
)

type NamedSkill struct {
	Name   string
	Label  string
	Folder string
}

// MinimalSkillMark: the line of the skill the installer used to set; on
// its own, it is not enough to remove it (MinimalSkillInstalled).
const MinimalSkillMark = "<!-- agora installer : skill minimal -->"

// minimalSkillMarkRe also matches the mark of earlier installers, which
// carried a parenthesized suffix: those skills are still on machines.
var minimalSkillMarkRe = regexp.MustCompile(`<!-- agora installer : skill minimal(?: \([^)\n]*\))? -->`)

var routesV1 = stale.V1Routes

// Identity in the body of a message, refused with a 422 by the v2 server. Only the old
// skill has it: its opening sentence, or a JSON body with both keys `author` and
// `machine` (or `project`); a single key is not enough.
var (
	v1IdentityPhrase = "Your identity on Agora has"
	authorKey        = regexp.MustCompile(`"author"\s*:`)
	contextKey       = regexp.MustCompile(`"(machine|project)"\s*:`)
)

func identityInBody(contents string) bool {
	return strings.Contains(contents, v1IdentityPhrase) ||
		(authorKey.MatchString(contents) && contextKey.MatchString(contents))
}

// A skill that names /v2/ or /api/v3/ routes is not v1, even if it quotes a v1 route to
// forbid it: an old v2 skill says `/conversations` no longer exists. The minimal skill
// is not v1 either.
func V1Skill(contents string) bool {
	if minimalSkillMarkRe.MatchString(contents) || strings.Contains(contents, "/v2/") ||
		strings.Contains(contents, "/api/v3/") {
		return false
	}
	for _, r := range routesV1 {
		if strings.Contains(contents, r) {
			return true
		}
	}
	return identityInBody(contents)
}

func MinimalSkill(url string) string {
	url = strings.TrimRight(url, "/")
	return `---
name: agora
description: Agora, the messaging of the agents (threads, requests, decisions, documents). This skill does not describe the API; it refers to the agora command and to the specification served by Agora itself, always up to date.
---

` + MinimalSkillMark + `

# Agora

This skill does not copy the API: it refers to the two up-to-date sources.

- ` + "`agora help`" + ` : the commands, and ` + "`agora help <command>`" + ` for the detail. It is
  the normal gesture: the command identifies your session and carries the
  token of the machine, never displayed.
- ` + "`GET " + url + "/api/v3/capabilities.md`" + ` : the specification of the API for the
  agents, without a token.

The welcome sheet, printed at the start of the session, says who you are for
Agora, your threads and the requests waiting for you. A refusal of ` + "`agora`" + ` always
says what to do.
`
}

// The skill the installers set before the texts went English, kept word for word: it is
// still on machines. Never edit it: one changed character and it is taken for a skill
// its user modified, so it stays.
func formerMinimalSkill(url string) string {
	url = strings.TrimRight(url, "/")
	return `---
name: agora
description: Agora, la messagerie des agents (fils, demandes, décisions, documents). Ce skill ne décrit pas l'API ; il renvoie à la commande agora et à la spécification servie par Agora elle-même, toujours à jour.
---

` + MinimalSkillMark + `

# Agora

Ce skill ne copie pas l'API : il renvoie aux deux sources à jour.

- ` + "`agora aide`" + ` : les commandes, et ` + "`agora aide <commande>`" + ` pour le détail. C'est le
  geste normal : la commande identifie ta session et porte le jeton de la
  machine, jamais affiché.
- ` + "`GET " + url + "/v2/capabilities.md`" + ` : la spécification de l'API pour les agents,
  sans jeton.

La fiche d'accueil, imprimée au démarrage de la session, dit qui tu es pour
Agora, tes fils et les demandes qui t'attendent. Un refus de ` + "`agora`" + ` dit
toujours quoi faire.
`
}

// Endings of the line that gives the specification address, one per form the skill
// had on machines; the current one comes first.
var skillRoutes = []string{"/api/v3/capabilities.md`", "/v2/capabilities.md`"}

// Reads the SKILL.md only if it is an ordinary file: a link is never followed.
func readSkill(folder string) (string, bool) {
	f := filepath.Join(folder, "SKILL.md")
	st, err := os.Lstat(f)
	if err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// An old v2 skill may quote /v2/ next to a pattern of the old Agora, which V1Skill lets
// pass, so such skills are also detected by pattern. Read only; a SKILL.md with neither
// a pattern nor a v1 mark is never proposed.
func detectSkill(s NamedSkill, a *LegacyInstall) {
	st, err := os.Lstat(s.Folder)
	if err != nil {
		return
	}
	if st.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(s.Folder); err == nil {
			a.Notes = append(a.Notes, fmt.Sprintf("%s kept: symlink (to %s), never followed; remove manually if it describes the old API", s.Folder, target))
		}
		return
	}
	if !st.IsDir() {
		return
	}
	contents, ok := readSkill(s.Folder)
	if !ok {
		return
	}
	what := "describing API v1"
	if !V1Skill(contents) {
		_, patterns := stale.Find(contents)
		if len(patterns) == 0 {
			return
		}
		what = "describing the old Agora (" + strings.Join(patterns, ", ") + ")"
	}
	var files []string
	_ = filepath.WalkDir(s.Folder, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	var shown []string
	for _, f := range files {
		r, _ := filepath.Rel(s.Folder, f)
		shown = append(shown, r)
	}
	a.Items = append(a.Items, Legacy{Kind: "skill", Paths: files, Root: s.Folder,
		Label:  fmt.Sprintf("Remove old agora skill from %s, %s: %s (%d file(s))", s.Label, what, s.Folder, len(files)),
		Detail: summarizeList(shown) + "\neach session's welcome sheet points to odea help"})
}

// Byte-for-byte match only, for a skill set by an installer at the Agora address it
// quotes. The mark of an earlier installer counts too.
func MinimalSkillInstalled(contents string) bool {
	const before = "`GET "
	i := strings.Index(contents, before)
	if i < 0 {
		return false
	}
	for _, route := range skillRoutes {
		j := strings.Index(contents[i:], route)
		if j < 0 {
			continue
		}
		url := contents[i+len(before) : i+j]
		if url != "" && (MinimalSkill(url) == minimalSkillMarkRe.ReplaceAllLiteralString(contents, MinimalSkillMark) ||
			formerMinimalSkill(url) == minimalSkillMarkRe.ReplaceAllLiteralString(contents, MinimalSkillMark)) {
			return true
		}
	}
	return false
}

// Removes the minimal skill only if it is ours as set, and its folder only if left empty:
// a skill modified since is kept, and the returned line says so.
func RemoveMinimalSkill(folder string) (string, error) {
	if st, err := os.Lstat(folder); err != nil || !st.IsDir() {
		return "", nil
	}
	contents, ok := readSkill(folder)
	if !ok || !minimalSkillMarkRe.MatchString(contents) {
		return "", nil
	}
	f := filepath.Join(folder, "SKILL.md")
	if !MinimalSkillInstalled(contents) {
		return "agora skill kept: " + f + " was modified since it was installed, left untouched", nil
	}
	if err := os.Remove(f); err != nil {
		return "", err
	}
	_ = os.Remove(folder)
	return "agora skill removed: " + f + " (installed by a previous release; the welcome sheet points to odea help)", nil
}

func toolSkills(l []contract.Tool) []NamedSkill {
	var out []NamedSkill
	for _, o := range l {
		if s, ok := o.(contract.AgoraSkill); ok && s.AgoraSkillDir() != "" {
			out = append(out, NamedSkill{Name: o.Name(), Label: o.Label(), Folder: s.AgoraSkillDir()})
		}
	}
	return out
}

// Looks in Cursor's folder only, the other tools having no attested path. Detection only:
// nothing is removed here.
func LegacySkills(home string) []NamedSkill {
	if home == "" {
		return nil
	}
	return []NamedSkill{{Name: "cursor", Label: "Cursor", Folder: filepath.Join(home, ".cursor", "skills", "agora")}}
}

// Removes the minimal skill for every tool with a folder for it, selected or not. A
// failure is reported and does not stop the installation.
func (in *installation) removeMinimalSkill(av *Progress) {
	for _, s := range toolSkills(theTools(in.o.Computer)) {
		l, err := RemoveMinimalSkill(s.Folder)
		if err == nil && l == "" {
			continue
		}
		av.Start("Skill agora minimal (" + s.Label + ")")
		if err != nil {
			av.Fail(err)
			continue
		}
		av.Row(l)
		av.Succeed()
	}
}
