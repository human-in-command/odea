package domain

import (
	"testing"
	"time"
)

func TestCanBeSessionCode(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]bool{"23456": false, "a2345": true, "abcde": true, "": false} {
		if got := CanBeSessionCode(code); got != want {
			t.Errorf("CanBeSessionCode(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestChooseRelayByCode(t *testing.T) {
	t.Parallel()
	relay := func(id, machine int64, secret SessionSecretHash, ended bool) SessionDetail {
		detail := SessionDetail{Session: Session{ID: id, SecretHash: secret}, MachineID: machine}
		if ended {
			at := time.Unix(1, 0)
			detail.EndedAt = &at
		}
		return detail
	}
	current, former := relay(2, 1, "second", false), relay(1, 1, "first", false)
	for name, c := range map[string]struct {
		relays   []SessionDetail
		machine  int64
		secret   SessionSecretHash
		want     int64
		unproven bool
	}{
		"no secret names the current relay":     {[]SessionDetail{current, former}, 1, "", 2, false},
		"a secret names the former relay":       {[]SessionDetail{current, former}, 1, "first", 1, false},
		"an unknown secret proves none":         {[]SessionDetail{current, former}, 1, "other", 2, true},
		"not even an unprotected current relay": {[]SessionDetail{relay(2, 1, "", false), former}, 1, "other", 2, true},
		"one open relay is left to its check":   {[]SessionDetail{current, relay(1, 1, "first", true)}, 1, "other", 2, false},
		"the calling machine comes first":       {[]SessionDetail{relay(2, 9, "", false), former}, 1, "", 1, false},
		"elsewhere only: the current relay":     {[]SessionDetail{current, former}, 7, "", 2, false},
	} {
		got, unproven := ChooseRelayByCode(c.relays, c.machine, c.secret)
		if got.ID != c.want || unproven != c.unproven {
			t.Errorf("%s: relay %d unproven %v, want %d %v", name, got.ID, unproven, c.want, c.unproven)
		}
	}
}
