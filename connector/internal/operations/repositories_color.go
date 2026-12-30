package operations

import (
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

const colorUsage = "odea projects edit <display_name|id> --color <name>"

var sheetEditArgs = []string{"name", "title", "mission", "purpose", "ask", "responsibilities", "out-of-scope",
	"ref", "lasting", "project", "status", "reason", "version", "remote", "path", "role", "machine", "confirm"}

func (g *Operations) reposColor(target string, args A, text *string) (Output, error) {
	for _, key := range sheetEditArgs {
		if args.Has(key) {
			return Output{}, usage("--color changes the color only: send --"+key+" in another command", colorUsage)
		}
	}
	if text != nil && strings.TrimSpace(*text) != "" {
		return Output{}, usage("--color takes no text", colorUsage)
	}
	repo, _, _, err := g.resolveRepo(target)
	if err != nil {
		return Output{}, err
	}
	body := map[string]string{"color": strings.ToLower(strings.TrimSpace(args.String("color")))}
	raw, err := g.sendRuntime("PUT", "/api/v3/projects/"+strconv.FormatInt(repo.ID, 10)+"/color", body, nil)
	if err != nil {
		return Output{}, err
	}
	var changed apiv3.ProjectColorChanged
	decodeProjectReply(raw, &changed)
	line := "ok project #" + strconv.FormatInt(changed.ProjectID, 10) + " " + changed.DisplayName + " · color " + string(changed.Color)
	if len(changed.AlsoWornBy) > 0 {
		line += "\nalso worn by: " + strings.Join(changed.AlsoWornBy, ", ")
	}
	return Output{Text: line, Raw: raw}, nil
}
