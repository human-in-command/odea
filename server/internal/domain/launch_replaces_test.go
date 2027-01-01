package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestReplacementHolds(t *testing.T) {
	for _, tc := range []struct {
		state  ActionState
		opened bool
		want   bool
	}{
		{ActionStateRequested, false, true},
		{ActionStateInProgress, false, true},
		{ActionStateDone, true, true},
		{ActionStateFailed, true, true},
		{ActionStateFailed, false, false},
		{ActionStateCancelled, false, false},
		{ActionStateRejected, false, false},
	} {
		if got := ReplacementHolds(tc.state, tc.opened); got != tc.want {
			t.Errorf("ReplacementHolds(%s, %v) = %v, want %v", tc.state, tc.opened, got, tc.want)
		}
	}
}

func TestCheckRoleTakeover(t *testing.T) {
	paused := RoleHolder{SessionID: 7, Code: "k7m2p", Paused: true}
	for name, tc := range map[string]struct {
		take    RoleTakeover
		holders []RoleHolder
		wantID  int64
		refusal apiv3.RefusalCode
	}{
		"paused holder refuses":           {holders: []RoleHolder{paused}, refusal: apiv3.CodePausedSessionHoldsRole},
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
