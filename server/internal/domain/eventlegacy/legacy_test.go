package eventlegacy

import "testing"

func TestParseDocAndBlockLines(t *testing.T) {
	t.Parallel()

	if actor, n, title, ok := ParseDocActorFiles(`a@m added 3 files to "Review deck"`); !ok || actor != "a@m" || n != "3" || title != "Review deck" {
		t.Fatalf("ParseDocActorFiles EN: (%q, %q, %q, %v)", actor, n, title, ok)
	}
	if actor, n, title, ok := ParseDocActorFiles(`a@m a ajouté 2 fichiers à « Revue UX »`); !ok || actor != "a@m" || n != "2" || title != "Revue UX" {
		t.Fatalf("ParseDocActorFiles FR: (%q, %q, %q, %v)", actor, n, title, ok)
	}
	if actor, title, ver, ok := ParseDocActorUpdated(`a@m updated "Spec" (v2)`); !ok || actor != "a@m" || title != "Spec" || ver != "2" {
		t.Fatalf("ParseDocActorUpdated: (%q, %q, %q, %v)", actor, title, ver, ok)
	}
	if actor, excerpt, label, block, title, ok := ParseBlockStatusLine(`op@a marked "Intro": Kept (block 1 of "Spec")`); !ok || actor != "op@a" || excerpt != "Intro" || label != "Kept" || block != "1" || title != "Spec" {
		t.Fatalf("ParseBlockStatusLine: (%q, %q, %q, %q, %q, %v)", actor, excerpt, label, block, title, ok)
	}
	if n, actor, text, cad, ok := ParseWakeSetLine("⏰ Wake-up #5 set by op@a: Check CI — hourly"); !ok || n != "5" || actor != "op@a" || text != "Check CI" || cad != "hourly" {
		t.Fatalf("ParseWakeSetLine: (%q, %q, %q, %q, %v)", n, actor, text, cad, ok)
	}
}

func TestParseWakeWithdrawnLine(t *testing.T) {
	t.Parallel()

	// The former line, without an author, still reads.
	if n, who, ok := ParseWakeWithdrawnLine("Wakeup #3 withdrawn."); !ok || n != "3" || who != "" {
		t.Fatalf("ParseWakeWithdrawnLine former: (%q, %q, %v)", n, who, ok)
	}
	if n, who, ok := ParseWakeWithdrawnLine("Wakeup #3 withdrawn"); !ok || n != "3" || who != "" {
		t.Fatalf("ParseWakeWithdrawnLine former, no dot: (%q, %q, %v)", n, who, ok)
	}
	// The current line names who withdrew it.
	if n, who, ok := ParseWakeWithdrawnLine("Wakeup #3 withdrawn by op@a."); !ok || n != "3" || who != "op@a" {
		t.Fatalf("ParseWakeWithdrawnLine current: (%q, %q, %v)", n, who, ok)
	}
	if _, _, ok := ParseWakeWithdrawnLine("Wakeup #3 withdrawn by ."); ok {
		t.Fatal("ParseWakeWithdrawnLine accepted an empty author")
	}
	if _, _, ok := ParseWakeWithdrawnLine("Wakeup #3 done."); ok {
		t.Fatal("ParseWakeWithdrawnLine accepted another line")
	}
}

func TestParseLifecycleLines(t *testing.T) {
	t.Parallel()

	if actor, launch, outside, with, ok := ParseOpenedLine("Fil ouvert par louis@a pour a@m, b@m"); !ok || actor != "louis@a" || launch || !outside || with != "a@m, b@m" {
		t.Fatalf("ParseOpenedLine: (%q, %v, %v, %q, %v)", actor, launch, outside, with, ok)
	}
	if actor, concl, ok := ParseClosedLine("Fil fermé par chef@h, pas son créateur (absent). Conclusion : livré"); !ok || actor != "chef@h" || concl != "livré" {
		t.Fatalf("ParseClosedLine: (%q, %q, %v)", actor, concl, ok)
	}
	if d, ok := ParseClosedColdDays("Thread closed after no message for 21 d (inactivity)."); !ok || d != "21" {
		t.Fatalf("ParseClosedColdDays: (%q, %v)", d, ok)
	}
	if actor, oldT, newT, ok := ParseRenamedThreadLine(`Fil renommé par chef@h : « Ancien » → « Nouveau »`); !ok || actor != "chef@h" || oldT != "Ancien" || newT != "Nouveau" {
		t.Fatalf("ParseRenamedThreadLine: (%q, %q, %q, %v)", actor, oldT, newT, ok)
	}
	if inv, by, ok := ParseInvitedSpawnLine("worker@m#abc joined: session spawned by op@a (without history)"); !ok || inv != "worker@m#abc" || by != "op@a" {
		t.Fatalf("ParseInvitedSpawnLine: (%q, %q, %v)", inv, by, ok)
	}
	if actor, reason, ok := ParseLeftLine("a@m left the thread — reason: done."); !ok || actor != "a@m" || reason != "done" {
		t.Fatalf("ParseLeftLine: (%q, %q, %v)", actor, reason, ok)
	}
	if actor, rem, ok := ParseRemovedGoLine("a@m removed b@m from the thread."); !ok || actor != "a@m" || rem != "b@m" {
		t.Fatalf("ParseRemovedGoLine: (%q, %q, %v)", actor, rem, ok)
	}
}
