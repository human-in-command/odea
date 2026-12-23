package postgres

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

// The golden bytes of the parameters of a waiting card, fixed on what the
// untyped map wrote (#1791).
func TestPermissionWaitParamsGolden(t *testing.T) {
	for _, c := range []struct {
		name string
		perm *domain.PermissionBlock
		want string
	}{
		{"no permission", nil, `{"depuis":"k1"}`},
		{"empty", &domain.PermissionBlock{}, `{"depuis":"k1"}`},
		{"described", &domain.PermissionBlock{Tool: "Bash", Description: "ls"}, `{"depuis":"k1","description":"ls","tool":"Bash"}`},
	} {
		got, err := json.Marshal(permissionWaitParams("k1", c.perm))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: parameters changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}
