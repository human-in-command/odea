package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestBuildPulseTrees_HandoffChainAndRedirect(t *testing.T) {
	t.Parallel()
	goal := "Ship pulse trees"
	roleCoord := "Coordinator"
	roleWorker := "Builder"

	trees := BuildPulseTrees(PulseTreeInput{
		CallerUserID: 1,
		Scope:        PulseScopeAll,
		Sessions: []PulseTreeSessionInput{
			{
				SessionID: 102, AgentID: 10, OwnerUserID: 1, OwnerName: "Louis",
				Code: "c002", Handle: "coord@box", Role: roleCoord, State: SessionStateListening,
				RelaunchOf: ptrInt64(101),
				// Handoff action itself might point to predecessor; must inherit root (100)'s human launcher.
				LaunchRequesterKind:   "agent",
				LaunchRequesterSessID: ptrInt64(101),
				LaunchRequesterLabel:  "coord@box#c001 (ended)",
			},
			{
				SessionID: 201, AgentID: 20, OwnerUserID: 1, OwnerName: "Louis",
				Code: "w001", Handle: "worker@box", Role: roleWorker, State: SessionStateBusy,
				LaunchRequesterKind:   "agent",
				LaunchRequesterSessID: ptrInt64(100), // launched by replaced root 100
				LaunchRequesterLabel:  "coord@box#c000 (ended)",
				LaunchThread:          &apiv3.PulseLaunchThread{ThreadID: 55, Subject: "Build #1276", Goal: &goal},
			},
		},
		Ancestors: []PulseTreeAncestorInput{
			{
				SessionID: 101, OwnerUserID: 1, Code: "c001", Handle: "coord@box",
				RelaunchOf: ptrInt64(100), Ended: true,
			},
			{
				SessionID: 100, OwnerUserID: 1, Code: "c000", Handle: "coord@box",
				Ended:                true,
				LaunchRequesterKind:  "human",
				LaunchRequesterLabel: "louis@odea",
				HasLaunchThreadID:    true,
				LaunchThread:         &apiv3.PulseLaunchThread{ThreadID: 50, Subject: "Chantier"},
			},
		},
	})

	if len(trees) != 1 {
		t.Fatalf("got %d trees, want 1", len(trees))
	}
	if len(trees[0].Roots) != 1 {
		t.Fatalf("got %d roots, want 1", len(trees[0].Roots))
	}
	root := trees[0].Roots[0]
	if root.SessionID != 102 {
		t.Fatalf("root session_id = %d, want 102", root.SessionID)
	}
	if !root.LauncherHuman || root.Launcher == nil || *root.Launcher != "louis@odea" {
		t.Fatalf("root launcher = (%v, %v), want (louis@odea, true)", root.Launcher, root.LauncherHuman)
	}
	if root.LaunchThread == nil || root.LaunchThread.ThreadID != 50 {
		t.Fatalf("root launch_thread = %+v, want thread 50 inherited from 100", root.LaunchThread)
	}
	if len(root.Children) != 1 || root.Children[0].SessionID != 201 {
		t.Fatalf("expected worker 201 redirected under live successor 102, got %+v", root.Children)
	}
	if root.Children[0].LaunchThread == nil || root.Children[0].LaunchThread.Goal == nil || *root.Children[0].LaunchThread.Goal != goal {
		t.Fatalf("expected child goal %q, got %+v", goal, root.Children[0].LaunchThread)
	}
}

func TestBuildPulseTrees_StandbyAndMissingAndUnreadable(t *testing.T) {
	t.Parallel()
	trees := BuildPulseTrees(PulseTreeInput{
		CallerUserID: 1,
		Scope:        PulseScopeAll,
		Sessions: []PulseTreeSessionInput{
			{
				SessionID: 10, AgentID: 1, OwnerUserID: 1, OwnerName: "Louis",
				Code: "stby", Handle: "lead@box", State: SessionStateHibernated, Hibernated: true,
				LaunchRequesterKind: "human", LaunchRequesterLabel: "louis@odea",
			},
			{
				SessionID: 11, AgentID: 2, OwnerUserID: 1, OwnerName: "Louis",
				Code: "ch1", Handle: "dev@box", State: SessionStateListening,
				LaunchRequesterKind: "agent", LaunchRequesterSessID: ptrInt64(10),
			},
			{
				SessionID: 12, AgentID: 3, OwnerUserID: 1, OwnerName: "Louis",
				Code: "miss", Handle: "orphan@box", State: SessionStateListening,
				LaunchRequesterKind: "agent", LaunchRequesterSessID: ptrInt64(99),
				LaunchRequesterLabel: "dead@box#d99 (ended)",
			},
			{
				SessionID: 13, AgentID: 4, OwnerUserID: 1, OwnerName: "Louis",
				Code: "priv", Handle: "sealed@box", State: SessionStateListening,
				LaunchRequesterKind:   "agent",
				LaunchRequesterSessID: nil, // unreadable launcher sanitized to nil
				LaunchRequesterLabel:  "",  // omitted
				HasLaunchThreadID:     true,
				LaunchThread:          nil, // unreadable thread omitted
			},
		},
	})

	if len(trees) != 1 || len(trees[0].Roots) != 3 {
		t.Fatalf("got %+v, want 1 person with 3 roots (10, 12, 13)", trees)
	}
	r0 := trees[0].Roots[0]
	if r0.SessionID != 10 || !r0.Hibernated || r0.State != SessionStateHibernated {
		t.Fatalf("expected hibernated node 10, got %+v", r0)
	}
	if len(r0.Children) != 1 || r0.Children[0].SessionID != 11 {
		t.Fatalf("expected child 11 under hibernated parent 10, got %+v", r0.Children)
	}
	r1 := trees[0].Roots[1]
	if r1.SessionID != 12 || r1.Launcher == nil || *r1.Launcher != "dead@box#d99 (ended)" {
		t.Fatalf("expected ended launcher label on 12, got %+v", r1)
	}
	r2 := trees[0].Roots[2]
	if r2.SessionID != 13 || r2.Launcher != nil || r2.LaunchThread != nil {
		t.Fatalf("expected unreadable launcher and thread omitted on 13, got %+v", r2)
	}
}

func TestBuildPulseTrees_CycleGuards(t *testing.T) {
	t.Parallel()

	t.Run("breaks launcher cycle deterministically at smallest session ID", func(t *testing.T) {
		t.Parallel()
		trees := BuildPulseTrees(PulseTreeInput{
			CallerUserID: 1,
			Scope:        PulseScopeAll,
			Sessions: []PulseTreeSessionInput{
				{
					SessionID: 10, AgentID: 1, OwnerUserID: 1, OwnerName: "Louis",
					Code: "a10", Handle: "a@box", State: SessionStateListening,
					LaunchRequesterKind:   "agent",
					LaunchRequesterSessID: ptrInt64(11),
				},
				{
					SessionID: 11, AgentID: 2, OwnerUserID: 1, OwnerName: "Louis",
					Code: "b11", Handle: "b@box", State: SessionStateListening,
					LaunchRequesterKind:   "agent",
					LaunchRequesterSessID: ptrInt64(10),
				},
				{
					SessionID: 12, AgentID: 3, OwnerUserID: 1, OwnerName: "Louis",
					Code: "c12", Handle: "c@box", State: SessionStateListening,
					LaunchRequesterKind:   "agent",
					LaunchRequesterSessID: ptrInt64(11),
				},
			},
		})

		if len(trees) != 1 || len(trees[0].Roots) != 1 {
			t.Fatalf("expected 1 cycle-broken root, got %+v", trees)
		}
		root := trees[0].Roots[0]
		if root.SessionID != 10 {
			t.Fatalf("expected min ID 10 as cycle-broken root, got %d", root.SessionID)
		}
		if root.Launcher != nil {
			t.Fatalf("expected cycle-broken root launcher nil, got %q", *root.Launcher)
		}
		if len(root.Children) != 1 || root.Children[0].SessionID != 11 {
			t.Fatalf("expected 11 under 10, got %+v", root.Children)
		}
		if len(root.Children[0].Children) != 1 || root.Children[0].Children[0].SessionID != 12 {
			t.Fatalf("expected 12 under 11, got %+v", root.Children[0].Children)
		}
	})

	t.Run("terminates safely on relaunch_of cycle", func(t *testing.T) {
		t.Parallel()
		trees := BuildPulseTrees(PulseTreeInput{
			CallerUserID: 1,
			Scope:        PulseScopeAll,
			Sessions: []PulseTreeSessionInput{
				{
					SessionID: 20, AgentID: 1, OwnerUserID: 1, OwnerName: "Louis",
					Code: "r20", Handle: "r@box", State: SessionStateListening,
					RelaunchOf:            ptrInt64(21),
					LaunchRequesterKind:   "agent",
					LaunchRequesterSessID: ptrInt64(21),
				},
				{
					SessionID: 21, AgentID: 1, OwnerUserID: 1, OwnerName: "Louis",
					Code: "r21", Handle: "r@box", State: SessionStateListening,
					RelaunchOf:            ptrInt64(20),
					LaunchRequesterKind:   "agent",
					LaunchRequesterSessID: ptrInt64(20),
				},
			},
		})
		if len(trees) != 1 || len(trees[0].Roots) != 2 {
			t.Fatalf("expected 2 cycle-broken roots for mutual relaunch_of cycle, got %+v", trees)
		}
	})
}

func TestBuildPulseTrees_ScopeFiltering(t *testing.T) {
	t.Parallel()
	baseSessions := []PulseTreeSessionInput{
		{
			SessionID: 1, AgentID: 1, OwnerUserID: 1, OwnerName: "Louis",
			Code: "ch01", Handle: "chef@box", State: SessionStateListening,
			Project: "Meta", ProjectKey: "github.com/org/meta",
			LaunchRequesterKind: "human", LaunchRequesterLabel: "louis@odea",
		},
		{
			SessionID: 2, AgentID: 2, OwnerUserID: 1, OwnerName: "Louis",
			Code: "od02", Handle: "odea-dev@box", State: SessionStateBusy,
			Project: "Odea", ProjectKey: "github.com/org/odea",
			LaunchRequesterKind: "agent", LaunchRequesterSessID: ptrInt64(1),
		},
		{
			SessionID: 3, AgentID: 3, OwnerUserID: 1, OwnerName: "Louis",
			Code: "ot03", Handle: "other-dev@box", State: SessionStateListening,
			Project: "Other", ProjectKey: "github.com/org/other",
			LaunchRequesterKind: "agent", LaunchRequesterSessID: ptrInt64(1),
		},
		{
			SessionID: 4, AgentID: 4, OwnerUserID: 2, OwnerName: "Alice",
			Code: "al04", Handle: "Alice · Codex", State: SessionStateListening,
			Project: "Other",
		},
	}

	t.Run("default scope keeps caller project and ancestor launchers above", func(t *testing.T) {
		t.Parallel()
		trees := BuildPulseTrees(PulseTreeInput{
			CallerUserID:     1,
			Scope:            PulseScopeDefault,
			CallerProject:    "Odea",
			CallerProjectKey: "github.com/org/odea",
			Sessions:         baseSessions,
		})
		if len(trees) != 1 || len(trees[0].Roots) != 1 {
			t.Fatalf("got %+v, want only Louis with ancestor chef -> odea-dev", trees)
		}
		root := trees[0].Roots[0]
		if root.SessionID != 1 || len(root.Children) != 1 || root.Children[0].SessionID != 2 {
			t.Fatalf("unexpected default scope tree: %+v", root)
		}
	})

	t.Run("project scope filters to requested project plus ancestors", func(t *testing.T) {
		t.Parallel()
		trees := BuildPulseTrees(PulseTreeInput{
			CallerUserID:  1,
			Scope:         PulseScopeProject,
			ProjectFilter: "other",
			Sessions:      baseSessions,
		})
		if len(trees) != 2 {
			t.Fatalf("got %d person trees, want 2 (Louis and Alice)", len(trees))
		}
		if trees[0].OwnerUserID != 1 || len(trees[0].Roots) != 1 || len(trees[0].Roots[0].Children) != 1 || trees[0].Roots[0].Children[0].SessionID != 3 {
			t.Fatalf("unexpected Louis tree for --project other: %+v", trees[0])
		}
		if trees[1].OwnerUserID != 2 || len(trees[1].Roots) != 1 || trees[1].Roots[0].SessionID != 4 {
			t.Fatalf("unexpected Alice tree for --project other: %+v", trees[1])
		}
	})

	t.Run("all scope includes every project", func(t *testing.T) {
		t.Parallel()
		trees := BuildPulseTrees(PulseTreeInput{
			CallerUserID:  1,
			Scope:         PulseScopeAll,
			CallerProject: "Odea",
			Sessions:      baseSessions,
		})
		if len(trees) != 2 {
			t.Fatalf("got %d trees, want 2", len(trees))
		}
		if len(trees[0].Roots[0].Children) != 2 {
			t.Fatalf("expected both workers 2 and 3 under root 1, got %+v", trees[0].Roots[0].Children)
		}
	})
}

func TestAllPulseScopes(t *testing.T) {
	t.Parallel()
	scopes := AllPulseScopes()
	if len(scopes) == 0 {
		t.Fatal("AllPulseScopes returned empty")
	}
	seen := make(map[PulseScope]bool, len(scopes))
	for _, sc := range scopes {
		if !sc.Valid() {
			t.Fatalf("AllPulseScopes returned invalid scope %q", sc)
		}
		seen[sc] = true
	}
	for _, want := range []PulseScope{PulseScopeDefault, PulseScopeProject, PulseScopeAll} {
		if !seen[want] {
			t.Fatalf("AllPulseScopes missing %q", want)
		}
	}
}

func TestBuildPulseTreesWithScope_HiddenCountAndOpenThreads(t *testing.T) {
	t.Parallel()
	baseSessions := []PulseTreeSessionInput{
		{
			SessionID: 1, AgentID: 1, OwnerUserID: 1, OwnerName: "Louis",
			Code: "od01", Handle: "odea-dev@box", State: SessionStateListening,
			Project: "Odea", ProjectKey: "github.com/org/odea",
		},
		{
			SessionID: 2, AgentID: 2, OwnerUserID: 1, OwnerName: "Louis",
			Code: "ot02", Handle: "other-dev@box", State: SessionStateListening,
			Project: "Other", ProjectKey: "github.com/org/other",
			InCallerOpenThread: true,
		},
		{
			SessionID: 3, AgentID: 3, OwnerUserID: 2, OwnerName: "Alice",
			Code: "al03", Handle: "Alice · Codex", State: SessionStateBusy,
			Project: "Other", ProjectKey: "github.com/org/other",
		},
		{
			SessionID: 4, AgentID: 4, OwnerUserID: 2, OwnerName: "Alice",
			Code: "al04", Handle: "Alice · Gemini", State: SessionStateUnreachable,
			Project: "Other", ProjectKey: "github.com/org/other",
		},
		{
			SessionID: 5, AgentID: 5, OwnerUserID: 1, OwnerName: "Louis",
			Code: "st05", Handle: "standby@box", State: SessionStateHibernated, Hibernated: true,
			Project: "Third", ProjectKey: "github.com/org/third",
		},
	}

	t.Run("default scope keeps open-thread participant and counts hidden listening sessions", func(t *testing.T) {
		t.Parallel()
		res := BuildPulseTreesWithScope(PulseTreeInput{
			CallerUserID:     1,
			Scope:            PulseScopeDefault,
			CallerProject:    "Odea",
			CallerProjectKey: "github.com/org/odea",
			Sessions:         baseSessions,
		})
		if !res.Filtered || res.ScopeProject != "Odea" {
			t.Fatalf("got Filtered=%v ScopeProject=%q, want true, Odea", res.Filtered, res.ScopeProject)
		}
		if res.HiddenListeningSessions != 2 {
			t.Fatalf("HiddenListeningSessions = %d, want 2", res.HiddenListeningSessions)
		}
		if len(res.Trees) != 1 || len(res.Trees[0].Roots) != 2 {
			t.Fatalf("expected Louis with 2 roots (1 and 2), got %+v", res.Trees)
		}
	})

	t.Run("default scope with no hidden sessions reports zero", func(t *testing.T) {
		t.Parallel()
		res := BuildPulseTreesWithScope(PulseTreeInput{
			CallerUserID:     1,
			Scope:            PulseScopeDefault,
			CallerProject:    "Odea",
			CallerProjectKey: "github.com/org/odea",
			Sessions:         baseSessions[:2],
		})
		if !res.Filtered || res.ScopeProject != "Odea" || res.HiddenListeningSessions != 0 {
			t.Fatalf("got %+v, want Filtered=true ScopeProject=Odea Hidden=0", res)
		}
	})

	t.Run("all scope is not filtered and has zero hidden count", func(t *testing.T) {
		t.Parallel()
		res := BuildPulseTreesWithScope(PulseTreeInput{
			CallerUserID:     1,
			Scope:            PulseScopeAll,
			CallerProject:    "Odea",
			CallerProjectKey: "github.com/org/odea",
			Sessions:         baseSessions,
		})
		if res.Filtered || res.ScopeProject != "" || res.HiddenListeningSessions != 0 {
			t.Fatalf("got %+v, want unfiltered", res)
		}
	})
}

func TestBuildPulseTrees_DuplicateRelaunchOfPrefersCanonicalSuccessor(t *testing.T) {
	t.Parallel()
	trees := BuildPulseTrees(PulseTreeInput{
		CallerUserID: 1,
		Scope:        PulseScopeAll,
		Sessions: []PulseTreeSessionInput{
			{
				SessionID: 102, AgentID: 10, OwnerUserID: 1, OwnerName: "Operator",
				Code: "dup02", Handle: "coord@box", Role: "Coordinator", State: SessionStateListening,
				RelaunchOf: ptrInt64(100),
			},
			{
				SessionID: 103, AgentID: 10, OwnerUserID: 1, OwnerName: "Operator",
				Code: "c0003", Handle: "coord@box", Role: "Coordinator", State: SessionStateListening,
				RelaunchOf: ptrInt64(101),
			},
			{
				SessionID: 201, AgentID: 20, OwnerUserID: 1, OwnerName: "Operator",
				Code: "w0001", Handle: "worker@box", Role: "Builder", State: SessionStateBusy,
				LaunchRequesterKind:   "agent",
				LaunchRequesterSessID: ptrInt64(100),
				LaunchRequesterLabel:  "coord@box#c0000 (ended)",
			},
		},
		Ancestors: []PulseTreeAncestorInput{
			{
				SessionID: 100, OwnerUserID: 1, Code: "c0000", Handle: "coord@box",
				Ended: true, CanonicalSuccessorID: ptrInt64(101),
				LaunchRequesterKind: "human", LaunchRequesterLabel: "operator@odea",
			},
			{
				SessionID: 101, OwnerUserID: 1, Code: "c0001", Handle: "coord@box",
				RelaunchOf: ptrInt64(100), Ended: true, CanonicalSuccessorID: ptrInt64(103),
			},
		},
	})
	if len(trees) != 1 || len(trees[0].Roots) != 2 {
		t.Fatalf("got %+v, want 1 tree with 2 roots", trees)
	}
	var canonicalRoot *struct{ children []int64 }
	for _, r := range trees[0].Roots {
		if r.SessionID == 103 {
			var ids []int64
			for _, ch := range r.Children {
				ids = append(ids, ch.SessionID)
			}
			canonicalRoot = &struct{ children []int64 }{children: ids}
		}
		if r.SessionID == 102 && len(r.Children) != 0 {
			t.Fatalf("duplicate successor 102 hijacked children: %+v", r.Children)
		}
	}
	if canonicalRoot == nil || len(canonicalRoot.children) != 1 || canonicalRoot.children[0] != 201 {
		t.Fatalf("canonical successor 103 should own child 201, got %+v", canonicalRoot)
	}
}
