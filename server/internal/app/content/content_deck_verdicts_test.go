package content

import (
	"testing"

	"odea/server/internal/domain"
)

func TestVerdictReadOnFormerChoicesIsLeftToTheVersionCheck(t *testing.T) {
	t.Parallel()
	status := "kept"
	blk := domain.Block{Type: "text", Version: 3, Choices: []domain.DeckChoice{{Key: "red"}}}
	for version, refused := range map[int]bool{0: true, 2: false, 3: true} {
		if err := checkBlockVerdictAllowed(blk, &status, version); (err != nil) != refused {
			t.Errorf("version %d: %v", version, err)
		}
	}
}
