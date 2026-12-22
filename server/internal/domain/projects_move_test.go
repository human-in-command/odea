package domain_test

import (
	"testing"

	"odea/server/internal/domain"
)

func TestDecideRepositoryMove(t *testing.T) {
	cases := []struct {
		name     string
		declared string
		arrival  string
		live     []string
		want     domain.RepositoryMove
	}{
		{"same path", "/home/a/app", "/home/a/app", nil, domain.RepositoryMoveNone},
		{"inside declared folder", "/home/a/app", "/home/a/app/sub", nil, domain.RepositoryMoveNone},
		{"case and slash insensitive", "C:\\Work\\App\\", "c:/work/app", nil, domain.RepositoryMoveNone},
		{"nothing declared", "", "/home/a/new", nil, domain.RepositoryMoveNone},
		{"no arrival path", "/home/a/app", "", nil, domain.RepositoryMoveNone},
		{"moved, old folder idle", "/home/a/app", "/srv/app", nil, domain.RepositoryMoveFollow},
		{"moved, other live session elsewhere", "/home/a/app", "/srv/app", []string{"/srv/app/x"}, domain.RepositoryMoveFollow},
		{"clone: old folder still worked in", "/home/a/app", "/srv/app", []string{"/home/a/app/pkg"}, domain.RepositoryMoveAmbiguous},
		{"sibling with same prefix is not inside", "/home/a/app", "/srv/app", []string{"/home/a/app-two"}, domain.RepositoryMoveFollow},
		{"same basename elsewhere is still a move, never a name match", "/home/a/app", "/other/app", nil, domain.RepositoryMoveFollow},
	}
	for _, c := range cases {
		if got := domain.DecideRepositoryMove(c.declared, c.arrival, c.live); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}
