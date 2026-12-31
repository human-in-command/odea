package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const (
	// SpaceKeyAll selects every space in a list filter and is reserved so no
	// user-defined space can collide with the unfiltered mode.
	SpaceKeyAll     = "all"
	SpaceKeyDefault = "default"

	SpaceKeyMax             = 40
	SpaceLabelMax           = 100
	SpaceDeletePreviewLimit = 10
)

type Space struct {
	ID           int64
	OwnerUserID  int64
	Key          string
	Label        string
	IsDefault    bool
	ProjectCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type ProjectSpaceRef struct {
	ID          int64
	DisplayName string
}

// An item with AllSpaces, or with no valid space key (unclassified, no known project), stays visible under every filter.
type SpaceSet struct {
	Keys      []string
	AllSpaces bool
	// Marks a set whose project could not be read: hidden under any space filter, so it never shows more than a readable one would.
	// Visible when unfiltered. The read is named by its caller.
	Unreadable bool
}

func ResolveNewProjectSpaces(explicitKeys []string, allSpaces bool, defaultSpaceKey string) SpaceSet {
	if allSpaces || len(explicitKeys) > 0 {
		return SpaceSet{Keys: explicitKeys, AllSpaces: allSpaces}
	}
	defKey := strings.TrimSpace(defaultSpaceKey)
	if defKey == "" {
		defKey = SpaceKeyDefault
	}
	return SpaceSet{Keys: []string{defKey}, AllSpaces: false}
}

func NormalizeSpaceKey(raw string) (string, bool) {
	k := strings.ToLower(strings.TrimSpace(raw))
	if k == "" || len(k) > SpaceKeyMax || k == SpaceKeyAll {
		return "", false
	}
	if strings.Trim(k, "0123456789") == "" {
		return "", false
	}
	prevHyphen := false
	for i := 0; i < len(k); i++ {
		c := k[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if isAlphaNum {
			prevHyphen = false
			continue
		}
		if c == '-' && i > 0 && i < len(k)-1 && !prevHyphen {
			prevHyphen = true
			continue
		}
		return "", false
	}
	return k, true
}

func DeriveSpaceKey(label string) (string, bool) {
	var b strings.Builder
	b.Grow(len(label))
	lastHyphen := true
	for _, r := range strings.ToLower(strings.TrimSpace(label)) {
		folded := foldLatinRune(r)
		if folded != "" {
			b.WriteString(folded)
			lastHyphen = false
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastHyphen = false
			continue
		}
		if !lastHyphen {
			b.WriteByte('-')
			lastHyphen = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > SpaceKeyMax {
		slug = strings.TrimRight(slug[:SpaceKeyMax], "-")
	}
	return NormalizeSpaceKey(slug)
}

func foldLatinRune(r rune) string {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å':
		return "a"
	case 'æ':
		return "ae"
	case 'ç':
		return "c"
	case 'è', 'é', 'ê', 'ë':
		return "e"
	case 'ì', 'í', 'î', 'ï':
		return "i"
	case 'ñ':
		return "n"
	case 'ò', 'ó', 'ô', 'õ', 'ö', 'ø':
		return "o"
	case 'œ':
		return "oe"
	case 'ß':
		return "ss"
	case 'ù', 'ú', 'û', 'ü':
		return "u"
	case 'ý', 'ÿ':
		return "y"
	default:
		return ""
	}
}

func CheckSpaceLabel(label string) (string, *Refusal) {
	clean := strings.TrimSpace(label)
	problem := ""
	switch {
	case clean == "":
		problem = "must not be empty"
	case utf8.RuneCountInString(clean) > SpaceLabelMax:
		problem = fmt.Sprintf("at most %d characters", SpaceLabelMax)
	case strings.ContainsFunc(clean, unicode.IsControl):
		problem = "must be a single line"
	default:
		return clean, nil
	}
	return "", InvalidInput(
		apiv3.CodeInvalidField,
		"This label cannot be given to a space: "+problem+".",
		"Provide a valid space label.",
		apiv3.FieldProblem{Name: "label", Problem: problem},
	)
}

// Existence of the key for a given user is checked at the service layer.
func ParseSpaceMode(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	if clean == "" || clean == SpaceKeyAll {
		return SpaceKeyAll, true
	}
	return NormalizeSpaceKey(clean)
}

func NormalizeSpaceKeys(in []string) ([]string, bool) {
	seen := make(map[string]bool, len(in))
	out := []string{}
	for _, raw := range in {
		k, ok := NormalizeSpaceKey(raw)
		if !ok {
			return nil, false
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, true
}

func UnionSpaceKeys(sets [][]string) []string {
	if len(sets) == 0 {
		return []string{}
	}
	seen := map[string]bool{}
	for _, keys := range sets {
		for _, raw := range keys {
			k, ok := NormalizeSpaceKey(raw)
			if !ok {
				continue
			}
			seen[k] = true
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Projects with no valid space key and no AllSpaces contribute nothing, rather than erasing the spaces of classified projects.
// A thread with no classified project stays unclassified, visible under every filter.
func ThreadSpaceSet(projectSets []SpaceSet) SpaceSet {
	if len(projectSets) == 0 {
		return SpaceSet{Keys: []string{}}
	}
	keySets := make([][]string, 0, len(projectSets))
	allSpaces := false
	unreadable := false
	for _, ps := range projectSets {
		if ps.AllSpaces {
			allSpaces = true
		}
		if ps.Unreadable {
			unreadable = true
		}
		keySets = append(keySets, ps.Keys)
	}
	if unreadable && !allSpaces {
		// a project that cannot be read may be the one that places the thread: hidden under a filter
		return SpaceSet{Keys: []string{}, Unreadable: true}
	}
	return SpaceSet{
		Keys:      UnionSpaceKeys(keySets),
		AllSpaces: allSpaces,
	}
}

func MergeSpaceSets(target, source SpaceSet) SpaceSet {
	return SpaceSet{
		Keys:      UnionSpaceKeys([][]string{target.Keys, source.Keys}),
		AllSpaces: target.AllSpaces || source.AllSpaces,
	}
}

func SpaceVisible(keys []string, allSpaces bool, mode string) bool {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" || m == SpaceKeyAll || allSpaces {
		return true
	}
	hasValid := false
	for _, raw := range keys {
		k, ok := NormalizeSpaceKey(raw)
		if !ok {
			continue
		}
		hasValid = true
		if k == m {
			return true
		}
	}
	return !hasValid
}

func SpaceSetVisible(set SpaceSet, mode string) bool {
	if set.Unreadable {
		m := strings.ToLower(strings.TrimSpace(mode))
		return m == "" || m == SpaceKeyAll
	}
	return SpaceVisible(set.Keys, set.AllSpaces, mode)
}

func TeamSpaceVisible(threadSets, availabilitySets []SpaceSet, mode string) bool {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" || m == SpaceKeyAll || len(threadSets)+len(availabilitySets) == 0 {
		return true
	}
	for _, s := range threadSets {
		if SpaceSetVisible(s, m) {
			return true
		}
	}
	for _, s := range availabilitySets {
		if SpaceSetVisible(s, m) {
			return true
		}
	}
	return false
}

func ForeignSessionSpaceSet(affiliationSets []SpaceSet) SpaceSet {
	if len(affiliationSets) == 0 {
		return SpaceSet{Keys: []string{}}
	}
	// AllSpaces is visible under any filter; an unreadable affiliation is hidden under one, and
	// it outweighs an unclassified affiliation, which would otherwise show the session.
	for _, s := range affiliationSets {
		if s.AllSpaces {
			return SpaceSet{Keys: []string{}, AllSpaces: true}
		}
	}
	for _, s := range affiliationSets {
		if s.Unreadable {
			return SpaceSet{Keys: []string{}, Unreadable: true}
		}
	}
	seen := map[string]bool{}
	for _, s := range affiliationSets {
		if s.AllSpaces {
			return SpaceSet{Keys: []string{}, AllSpaces: true}
		}
		hasValid := false
		for _, raw := range s.Keys {
			k, ok := NormalizeSpaceKey(raw)
			if !ok {
				continue
			}
			hasValid = true
			seen[k] = true
		}
		if !hasValid {
			return SpaceSet{Keys: []string{}}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return SpaceSet{Keys: out}
}

func CheckDeleteSpace(space Space, affected []ProjectSpaceRef, confirm bool) *Refusal {
	if space.IsDefault || strings.EqualFold(strings.TrimSpace(space.Key), SpaceKeyDefault) {
		return Conflict(
			apiv3.CodeSpaceIsDefault,
			"The default space cannot be deleted.",
			"Rename it or delete another space.",
		)
	}
	if len(affected) == 0 || confirm {
		return nil
	}

	names := make([]string, 0, len(affected))
	for _, p := range affected {
		name := strings.TrimSpace(p.DisplayName)
		if name == "" {
			name = fmt.Sprintf("#%d", p.ID)
		}
		names = append(names, name)
	}
	sort.Strings(names)

	previewNames := names
	more := 0
	var preview string
	if len(names) > SpaceDeletePreviewLimit {
		previewNames = names[:SpaceDeletePreviewLimit]
		more = len(names) - SpaceDeletePreviewLimit
		preview = fmt.Sprintf("%s (+%d more)", strings.Join(previewNames, ", "), more)
	} else {
		preview = strings.Join(previewNames, ", ")
	}

	spaceName := strings.TrimSpace(space.Label)
	if spaceName == "" {
		spaceName = space.Key
	}

	return PreFlightRequired(
		apiv3.CodeSpaceInUse,
		fmt.Sprintf("Space %q still carries %d project(s): %s.", spaceName, len(names), preview),
		"Move them to other spaces, or retry with confirm=true: they will fall back to the default space.",
	).
		WithDetail("space_key", space.Key).
		WithDetail("project_count", len(names)).
		WithDetail("projects", previewNames).
		WithDetail("more", more)
}
