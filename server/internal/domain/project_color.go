package domain

import (
	"fmt"
	"sort"
	"strings"

	"odea/shared/apiv3"
)

type RegisteredProjectColor struct {
	Key  string
	Slot int
	Hex  string
}

func ProjectColorRight(launchProjectID, targetProjectID int64, targetName string) *Refusal {
	if launchProjectID > 0 && launchProjectID == targetProjectID {
		return nil
	}
	why := fmt.Sprintf("Your session was not launched in project %q: an agent only changes the color of its launch project.", targetName)
	return Forbidden(apiv3.CodeNotLaunchProject, why,
		"Ask an agent of that project, or tell the person to change it in the Projects view of the interface.")
}
func ProjectColorSlot(name apiv3.ProjectColorName) (int, *Refusal) {
	if slot, ok := name.Slot(); ok {
		return slot, nil
	}
	names := make([]string, 0, RepoColorPaletteSize)
	for _, n := range apiv3.AllProjectColorNames() {
		names = append(names, string(n))
	}
	return 0, InvalidInput(apiv3.CodeInvalidField,
		fmt.Sprintf("Unknown color %q.", TruncateRunes(string(name), 40)),
		"Use one of: "+strings.Join(names, ", ")+".",
		apiv3.FieldProblem{Name: "color", Problem: "unknown"})
}
func ProjectsWearingColor(slot int, targetID int64, projects []Repository, registered []RegisteredProjectColor) []string {
	slots := make(map[string]int, len(registered))
	hexes := make(map[string]string, len(registered))
	for _, c := range registered {
		slots[c.Key], hexes[c.Key] = c.Slot, c.Hex
	}
	worn := []string{}
	for _, p := range projects {
		if p.ID == targetID || p.MergedIntoID != nil || p.Status != string(ProjectStatusActive) {
			continue
		}
		key := ProjectIslandKey(ProjectIndexRepo{DisplayName: p.DisplayName, CanonicalKey: p.CanonicalKey})
		if key == "" {
			continue
		}
		own, hex := ProjectColor(key, slots, hexes)
		if hex == "" && own%RepoColorPaletteSize == slot {
			worn = append(worn, p.DisplayName)
		}
	}
	sort.Strings(worn)
	return worn
}
