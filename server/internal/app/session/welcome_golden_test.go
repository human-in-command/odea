package session

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

// The golden files were written from the free maps decoded before the welcome
// readers were typed: a line that no longer matches is a change of behavior.
func checkGolden(t *testing.T, path string, got map[string]string) {
	t.Helper()
	names := make([]string, 0, len(got))
	for name := range got {
		names = append(names, name)
	}
	slices.Sort(names)
	var out strings.Builder
	for _, name := range names {
		out.WriteString(name + "\t" + got[name] + "\n")
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Errorf("%s differs, got:\n%s", path, out.String())
	}
}

func goldenJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestWelcomeStoredJSONReadersKeepTheirResults(t *testing.T) {
	got := map[string]string{}

	for name, raw := range map[string]string{
		"empty": ``, "not_json": `{`, "array": `[1]`, "null": `null`, "plain": `{"os":"  Linux "}`,
		"wrong_type": `{"os":3}`, "other_case": `{"OS":"linux"}`,
	} {
		got["os/"+name] = goldenJSON(t, ExtractSystemOS([]byte(raw)))
	}

	for name, raw := range map[string]string{
		"empty": ``, "not_json": `{`, "tool": `{"tool":" codex "}`, "legacy": `{"outil":"vibe"}`,
		"blank_then_legacy": `{"tool":"  ","outil":"vibe"}`, "wrong_type_then_legacy": `{"tool":1,"outil":"vibe"}`,
		"other_case": `{"Tool":"codex"}`, "other_keys": `{"x":{"y":1}}`,
	} {
		got["tool/"+name] = goldenJSON(t, ResolveSessionTool([]byte(raw), "claude"))
	}

	for name, raw := range map[string]string{
		"empty": ``, "not_json": `{`, "reasoning": `{"reasoning":"high","level":"expert"}`,
		"level": `{"reasoning":"","level":"expert"}`, "effort": `{"reasoning":2,"effort":"low"}`, "none": `{}`,
	} {
		got["effort/"+name] = goldenJSON(t, extractActionEffortLevel([]byte(raw)))
	}

	for name, raw := range map[string]string{
		"empty":        ``,
		"not_json":     `{`,
		"array":        `[]`,
		"current":      `{"gaps":[{"instruction":"i","reading":"r","when":"always"}],"stale":[{"kind":"skill","path":"p","repository":"o/r","lines":[1,2.9],"reasons":["a","b"]}],"repositories_detail":[{"name":"n","path":"/p"}]}`,
		"legacy":       `{"ecarts":[{"consigne":"i","lecture":"r","quand":"launched"}],"perimes":[{"genre":"guide","chemin":"p","depot":"o/r","lignes":[3],"motifs":["m"]}],"depots_detail":[{"nom":"n","chemin":"/p"}]}`,
		"current_wins": `{"gaps":[],"ecarts":[{"consigne":"x"}],"stale":[],"perimes":[{"genre":"guide"}],"repositories_detail":[],"depots_detail":[{"nom":"n","chemin":"/p"}]}`,
		"not_arrays":   `{"gaps":{},"ecarts":[{"consigne":"x"}],"stale":"s","perimes":[{"genre":"guide","lines":"no","lignes":[4],"reasons":7,"motifs":["m"]}],"repositories_detail":null,"depots_detail":[{"nom":"n","chemin":"/p"}]}`,
		"bad_elements": `{"gaps":[null,1,"s",[],{},{"instruction":5,"consigne":"  kept  "}],"stale":[null,{"lines":[null,"2",true,5],"reasons":[null,3,"","z"]}],"repositories_detail":[null,{"name":"only"},{"path":"only"},{"name":"n","path":"/p"}]}`,
		"empty_lists":  `{"stale":[{"lines":[],"reasons":[]}]}`,
	} {
		gaps, stale, paths := ParseInstallationCapabilities([]byte(raw))
		got["caps/"+name] = goldenJSON(t, []any{gaps, stale, paths})
	}

	for name, raw := range map[string]string{
		"none":                     ``,
		"not_json":                 `{`,
		"current":                  `{"brief_message_id":7,"model":"m","model_source":"requested","level_fallback":{"requested":"expert","obtained":"standard","reason":"r"}}`,
		"legacy":                   `{"brief_msg":8,"modele":"m","modele_source":"agora","relais":true,"ancienne":"dev","fils":[{"id":4},{"id":5}]}`,
		"handoff":                  `{"handoff":{},"previous":"dev","threads":[{"id":9}]}`,
		"nulls":                    `{"brief_msg":null,"brief_message_id":3,"relais":null,"handoff":null,"level_fallback":null}`,
		"wrong_types":              `{"brief_msg":"7","model":4,"level_fallback":"x","relais":0,"previous":1,"fils":"no","threads":[{"id":"1"}]}`,
		"empty_first":              `{"handoff":1,"fils":[],"threads":[{"id":2}]}`,
		"bad_first":                `{"handoff":1,"fils":[null],"threads":[{"id":2}]}`,
		"source_only":              `{"model_source":"outil"}`,
		"fallback_without_request": `{"level_fallback":{"obtained":"standard"}}`,
	} {
		birth := BuildWelcomeBirth(&sessionports.WelcomeLaunchAction{ActionID: 1, RequesterHandle: "a@m", Parameters: []byte(raw)}, sessionports.WelcomeSessionExtras{}, "")
		got["birth/"+name] = goldenJSON(t, birth)
	}

	checkGolden(t, "testdata/welcome_readers.golden", got)
}

type roleHolderBindings struct{ sessionports.SessionBindings }

func (roleHolderBindings) FindRoleHolder(context.Context, int64, string, int64) (*domain.SessionDetail, error) {
	holder := &domain.SessionDetail{}
	holder.ID, holder.Code, holder.Role = 12, "ab12", "dev"
	return holder, nil
}

func TestRoleTakenRefusalKeepsItsDetails(t *testing.T) {
	s := &Service{stores: Stores{Bindings: roleHolderBindings{}}}
	role := "dev"
	_, err := s.patchSessionRoleInTx(context.Background(), domain.SessionDetail{}, 1, &role, false, time.Time{})
	_, env := domain.ToErrorResponse(err)
	checkGolden(t, "testdata/role_taken.golden", map[string]string{"details": goldenJSON(t, env.Details)})
}
