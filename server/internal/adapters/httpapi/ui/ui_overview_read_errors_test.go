package ui

import (
	"errors"
	"testing"

	"odea/server/internal/domain"
)

func TestOverviewKeepsTheFirstFailedReadButNotAnAbsentRow(t *testing.T) {
	t.Parallel()
	first, second := errors.New("first"), errors.New("second")
	cache := newOverviewReadCache()
	cache.fail(nil)
	cache.fail(domain.ErrNotFound)
	if cache.err != nil {
		t.Fatalf("err = %v, want none", cache.err)
	}
	cache.fail(first)
	cache.fail(second)
	if !errors.Is(cache.err, first) {
		t.Fatalf("err = %v, want %v", cache.err, first)
	}
}
