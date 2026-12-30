package domain

import (
	"strings"
	"testing"
)

func TestNotLauncherRefusal(t *testing.T) {
	const ask = `odea terminate 42 --ask-human "<reason>"`
	cases := []struct {
		name     string
		launcher int64
		handle   string
		open     bool
		wantHas  []string
		wantNot  []string
	}{
		{
			name:     "open launcher is named and asked first",
			launcher: 37,
			handle:   "dev@host",
			open:     true,
			wantHas:  []string{"Ask session 37 (dev@host), which launched session 42 and is still open", "ask the owner with: " + ask},
			wantNot:  []string{"is closed or unknown"},
		},
		{
			name:     "open launcher without a handle is still named",
			launcher: 37,
			open:     true,
			wantHas:  []string{"Ask session 37, which launched session 42"},
		},
		{
			name:     "closed launcher gives the command",
			launcher: 37,
			handle:   "dev@host",
			open:     false,
			wantHas:  []string{"The session that launched session 42 is closed or unknown: ask the owner with: " + ask},
			wantNot:  []string{"Ask session"},
		},
		{
			name:    "no launcher gives the command",
			wantHas: []string{"closed or unknown: ask the owner with: " + ask},
			wantNot: []string{"Ask session"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refusal := NotLauncherRefusal(42, tc.launcher, tc.handle, tc.open)
			if refusal == nil {
				t.Fatal("refusal is nil")
			}
			if refusal.Status != 403 || refusal.Code != CodeNotLauncher {
				t.Fatalf("status %d code %q, want 403 not_launcher", refusal.Status, refusal.Code)
			}
			if !strings.Contains(refusal.Why, "Session 42 can only be terminated") {
				t.Errorf("why = %q", refusal.Why)
			}
			for _, want := range tc.wantHas {
				if !strings.Contains(refusal.WhatToDo, want) {
					t.Errorf("what_to_do = %q, want it to contain %q", refusal.WhatToDo, want)
				}
			}
			for _, unwanted := range tc.wantNot {
				if strings.Contains(refusal.WhatToDo, unwanted) {
					t.Errorf("what_to_do = %q, must not contain %q", refusal.WhatToDo, unwanted)
				}
			}
		})
	}
}
