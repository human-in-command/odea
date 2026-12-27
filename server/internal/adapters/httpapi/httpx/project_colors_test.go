package httpx

import (
	"testing"

	"odea/server/internal/domain"
)

func TestProjectColorPrefersRegisteredColor(t *testing.T) {
	hex := "#123456"
	registered := map[string]RepoColor{"odea": {Slot: 4, Color: &hex}}
	got := ProjectColor(registered, "odea")
	if got.Slot != 4 || got.Color == nil || *got.Color != hex {
		t.Fatalf("registered color not used: %+v", got)
	}
}

func TestProjectColorFallsBackToServerSlotOfKey(t *testing.T) {
	got := ProjectColor(map[string]RepoColor{}, "odea")
	if want := domain.RepoColorSlotFromKey("odea"); got.Slot != want || got.Color != nil {
		t.Fatalf("fallback = %+v, want slot %d without custom color", got, want)
	}
}

func TestProjectColorEmptyKeyIsSlotZero(t *testing.T) {
	if got := ProjectColor(map[string]RepoColor{}, ""); got.Slot != 0 || got.Color != nil {
		t.Fatalf("empty key = %+v", got)
	}
}

func TestProjectColorKeyIsIslandKey(t *testing.T) {
	if got := ProjectColorKey("Acme / Odea Web", "acme/odea-web"); got != domain.ProjectIslandKey(domain.ProjectIndexRepo{DisplayName: "Acme / Odea Web", CanonicalKey: "acme/odea-web"}) {
		t.Fatalf("island key = %q", got)
	}
}
