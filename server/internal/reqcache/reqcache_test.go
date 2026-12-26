package reqcache

import (
	"context"
	"testing"

	"odea/server/internal/domain"
)

func TestPublicNamesCacheDeduplicatesAndMemoizesAcrossCalls(t *testing.T) {
	t.Parallel()
	ctx := WithPublicNames(context.Background())
	cache := PublicNamesFrom(ctx)
	if cache == nil {
		t.Fatal("expected PublicNames cache on context")
	}

	var calls [][]int64
	resolve := func(ids []int64, sessions map[int64]int64) map[int64]domain.PublicAgentName {
		calls = append(calls, append([]int64(nil), ids...))
		out := make(map[int64]domain.PublicAgentName, len(ids))
		for _, id := range ids {
			if id == 3 {
				continue
			}
			name := "Public Agent"
			if sessions[id] == 99 {
				name = "Session Agent"
			}
			out[id] = domain.PublicAgentName{Name: name, Source: domain.PublicNameSourceSheet}
		}
		return out
	}

	first := cache.ResolveWithCache([]int64{1, 1, 2, 3}, nil, resolve)
	if len(calls) != 1 || len(calls[0]) != 3 {
		t.Fatalf("first resolve calls = %v, want 1 call with 3 unique IDs", calls)
	}
	if len(first) != 2 || first[1].Name != "Public Agent" {
		t.Fatalf("first result = %+v", first)
	}

	second := cache.ResolveWithCache([]int64{1, 2, 3, 4}, nil, resolve)
	if len(calls) != 2 || len(calls[1]) != 1 || calls[1][0] != 4 {
		t.Fatalf("second resolve calls = %v, want only [4]", calls)
	}
	if len(second) != 3 || second[2].Name != "Public Agent" || second[4].Name != "Public Agent" {
		t.Fatalf("second result = %+v", second)
	}

	third := cache.ResolveWithCache([]int64{1}, map[int64]int64{1: 99}, resolve)
	if len(calls) != 3 || len(calls[2]) != 1 || calls[2][0] != 1 {
		t.Fatalf("session-hinted resolve calls = %v, want [1]", calls)
	}
	if third[1].Name != "Session Agent" {
		t.Fatalf("third result = %+v, want Session Agent", third)
	}
}

func TestUserTeamsCacheMemoizesAndCopies(t *testing.T) {
	t.Parallel()
	ctx := WithUserTeams(context.Background())
	cache := UserTeamsFrom(ctx)
	if cache == nil {
		t.Fatal("expected UserTeams cache on context")
	}
	if _, ok := cache.Get(7); ok {
		t.Fatal("expected miss before Put")
	}
	src := []int64{10, 20}
	cache.Put(7, src)
	src[0] = 999
	got, ok := cache.Get(7)
	if !ok || len(got) != 2 || got[0] != 10 || got[1] != 20 {
		t.Fatalf("got = %v (ok=%v), want [10 20]", got, ok)
	}
}
