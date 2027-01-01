package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestReplacementHolds(t *testing.T) {
	declared := []byte(`{"session_id":"abc"}`)
	for _, tc := range []struct {
		state  ActionState
		opened bool
		result []byte
		want   bool
	}{
		{ActionStateRequested, false, nil, true},
		{ActionStateInProgress, false, nil, true},
		{ActionStateDone, true, declared, true},
		{ActionStateDone, false, declared, true},
		{ActionStateDone, false, nil, false},
		{ActionStateFailed, true, nil, true},
		{ActionStateFailed, false, nil, false},
		{ActionStateCancelled, false, nil, false},
		{ActionStateRejected, false, nil, false},
	} {
		if got := ReplacementHolds(tc.state, tc.opened, tc.result); got != tc.want {
			t.Errorf("ReplacementHolds(%s, %v, %s) = %v, want %v", tc.state, tc.opened, tc.result, got, tc.want)
		}
	}
}

func TestCheckRoleTakeover(t *testing.T) {
	paused := RoleHolder{SessionID: 7, Code: "k7m2p", Paused: true, LaunchedByAgora: true}
	byHand := RoleHolder{SessionID: 7, Code: "k7m2p", Paused: true}
	for name, tc := range map[string]struct {
		take    RoleTakeover
		holders []RoleHolder
		wantID  int64
		refusal apiv3.RefusalCode
	}{
		"paused holder refuses":           {holders: []RoleHolder{paused}, refusal: apiv3.CodePausedSessionHoldsRole},
		"one Odea never relaunches":       {holders: []RoleHolder{byHand}},
		"which can still be replaced":     {take: RoleTakeover{Replaces: "k7m2p"}, holders: []RoleHolder{byHand}, wantID: 7},
		"confirmed launches both":         {take: RoleTakeover{Confirmed: true}, holders: []RoleHolder{paused}},
		"replaces the paused one":         {take: RoleTakeover{Replaces: "K7M2P"}, holders: []RoleHolder{paused}, wantID: 7},
		"working holder is no obstacle":   {holders: []RoleHolder{{SessionID: 7, Code: "k7m2p"}}},
		"already replaced is no obstacle": {holders: []RoleHolder{{SessionID: 7, Code: "k7m2p", Paused: true, Replaced: true}}},
		"working one cannot be replaced":  {take: RoleTakeover{Replaces: "k7m2p"}, holders: []RoleHolder{{SessionID: 7, Code: "k7m2p"}}, refusal: apiv3.CodeReplacedSessionNotPaused},
		"unknown one cannot be replaced":  {take: RoleTakeover{Replaces: "zzzzz", Confirmed: true}, holders: []RoleHolder{paused}, refusal: apiv3.CodeReplacedSessionNotPaused},
	} {
		got, ref := CheckRoleTakeover(tc.take, tc.holders)
		code := apiv3.RefusalCode("")
		if ref != nil {
			code = ref.Code
		}
		if got != tc.wantID || code != tc.refusal {
			t.Errorf("%s: got (%d, %q), want (%d, %q)", name, got, code, tc.wantID, tc.refusal)
		}
	}
}
