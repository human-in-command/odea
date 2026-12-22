package grammar

import (
	"strings"
	"testing"

	grammardata "odea/connector/grammar"
	"odea/shared/apiv3"
)

// The levels the server quotes when it asks an agent for one (apiv3.LevelGuide) are the
// text of the help of `odea spawn --level`: one source, checked here.
func TestSpawnLevelHelpCarriesTheLevelGuide(t *testing.T) {
	files, err := grammardata.Files()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("'", `'`, `"`, `\"`).Replace(apiv3.LevelGuide)
	for _, f := range files {
		if strings.Contains(string(f.Data), want) {
			return
		}
	}
	t.Fatalf("the grammar files do not carry apiv3.LevelGuide: %q", apiv3.LevelGuide)
}
