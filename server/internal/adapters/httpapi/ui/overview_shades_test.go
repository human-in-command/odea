package ui

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
)

func TestOverviewShadesAreReadOnceForTheSessionsServed(t *testing.T) {
	t.Parallel()
	var asked [][]string
	var reader int64
	handler := NewHandler(Deps{ListSessionShades: func(_ context.Context, userID int64, codes []string) (map[string]int, error) {
		reader, asked = userID, append(asked, codes)
		return map[string]int{"aaaaa": 3}, nil
	}})
	payload := OverviewResponse{Window: overviewWindow{
		Sessions: []OverviewSession{{Code: "aaaaa"}, {Code: "fffff"}},
		Threads:  []overviewThread{{Sessions: []overviewThreadSession{{Code: "ttttt"}}}},
	}}
	handler.addOverviewShades(context.Background(), 7, &payload)
	if reader != 7 || len(asked) != 1 || !slices.Equal(asked[0], []string{"aaaaa", "fffff", "ttttt"}) {
		t.Fatalf("read for %d: %v, want one read of the served sessions for 7", reader, asked)
	}
	if !maps.Equal(payload.Shades, map[string]int{"aaaaa": 3}) {
		t.Fatalf("shades = %v, want only those the read gives", payload.Shades)
	}
}

func TestOverviewIsServedWhenShadesCannotBeRead(t *testing.T) {
	t.Parallel()
	handler := NewHandler(Deps{ListSessionShades: func(context.Context, int64, []string) (map[string]int, error) {
		return nil, errors.New("unreachable")
	}})
	payload := OverviewResponse{Window: overviewWindow{Sessions: []OverviewSession{{Code: "aaaaa"}}}}
	handler.addOverviewShades(context.Background(), 7, &payload)
	if payload.Shades != nil || len(payload.Window.Sessions) != 1 {
		t.Fatalf("payload = %+v, want it unchanged", payload)
	}
}
