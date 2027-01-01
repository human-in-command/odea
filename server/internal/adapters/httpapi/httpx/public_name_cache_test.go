package httpx

import (
	"context"
	"testing"

	"odea/server/internal/domain"
)

func TestPublicNameCacheResolvesEachAgentSessionPairOnce(t *testing.T) {
	ctx := WithPublicNameCache(context.Background())
	cache := RequestPublicNames(ctx)
	var calls [][]int64
	resolve := func(ids []int64, _ map[int64]int64) map[int64]domain.PublicAgentName {
		calls = append(calls, append([]int64(nil), ids...))
		out := map[int64]domain.PublicAgentName{}
		for _, id := range ids {
			if id != 3 {
				out[id] = domain.PublicAgentName{}
			}
		}
		return out
	}

	first := cache.ResolveWithCache([]int64{1, 2, 3}, nil, resolve)
	if len(first) != 2 || len(calls) != 1 {
		t.Fatalf("first: %d names, %d calls", len(first), len(calls))
	}
	second := cache.ResolveWithCache([]int64{1, 2, 3}, nil, resolve)
	if len(second) != 2 || len(calls) != 1 {
		t.Fatalf("second: %d names, %d calls", len(second), len(calls))
	}
	cache.ResolveWithCache([]int64{2, 4}, nil, resolve)
	if len(calls) != 2 || len(calls[1]) != 1 || calls[1][0] != 4 {
		t.Fatalf("third call asked for %v", calls)
	}
	cache.ResolveWithCache([]int64{1}, map[int64]int64{1: 77}, resolve)
	if len(calls) != 3 {
		t.Fatalf("session-hinted lookup was served from the hint-less cache: %v", calls)
	}
}
