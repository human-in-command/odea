package connector

import (
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestFailedTurnsAreReportedOncePerSeries(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	crash := contract.TurnResult{Key: "k", Cause: "exit status 1"}
	signIn := contract.TurnResult{Key: "k", Cause: "Authentication required"}
	first := contract.TurnResult{Key: "k", First: true, Cause: "exit status 1"}
	ok := contract.TurnResult{Key: "k"}

	count := func(results ...contract.TurnResult) int {
		var w turnTroubles
		n := 0
		for i, r := range results {
			if w.due("k", r, now.Add(time.Duration(i)*time.Hour)) {
				n++
			}
		}
		return n
	}
	for name, x := range map[string]struct{ got, want int }{
		"two crashes":                 {count(crash, crash), 0},
		"a success in between":        {count(crash, crash, ok, crash, crash), 0},
		"many crashes":                {count(crash, crash, crash, crash, crash), 1},
		"sign-in, at once, then once": {count(signIn, signIn, crash), 1},
		"a second series":             {count(signIn, signIn, ok, signIn), 2},
		"a first turn, then wake-ups": {count(first, crash, crash, crash), 1},
	} {
		if x.got != x.want {
			t.Errorf("%s: reported %d times, want %d", name, x.got, x.want)
		}
	}

	var worked turnTroubles
	if !worked.due("k", first, now) {
		t.Fatal("a failed first turn must be reported at once")
	}
	worked.wait("k")
	for i, want := range []bool{false, true, false} {
		if got := worked.due("k", crash, now.Add(time.Second)); got != want {
			t.Fatalf("wake-up %d after a first turn that had worked: reported %v, want %v", i+1, got, want)
		}
	}

	var w turnTroubles
	if !w.due("k", contract.TurnResult{Key: "k", Cause: "exit status 1", GaveUp: true}, now) {
		t.Fatal("no attempt will follow: it must be reported at once")
	}
	w = turnTroubles{}
	if !w.due("k", signIn, now) {
		t.Fatal("a sign-in failure must be reported at once")
	}
	w.unsent("k")
	if w.due("k", signIn, now.Add(time.Second)) {
		t.Fatal("a report Odea did not take must wait before it is sent again")
	}
	if !w.due("k", signIn, now.Add(2*time.Minute)) {
		t.Fatal("a report Odea did not take must be sent again")
	}
}

func TestActionDetailInTheLog(t *testing.T) {
	failed := &ActionResult{Status: "failed", Detail: "claude --bg (code 1) : the blue notebook"}
	if got := journalDetail(failed); strings.Contains(got, "notebook") || !strings.Contains(got, "code 1") {
		t.Errorf("failed: %q", got)
	}
	refused := &ActionResult{Status: "rejected", Detail: "missing session_key"}
	if got := journalDetail(refused); got != "missing session_key" {
		t.Errorf("rejected: %q", got)
	}
}

// Only the server's answer to a success sets 'well'; a failure arriving while a success report is in flight wins over the late answer.
func TestSuccessReportedUntilTheServerAnswers(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ok := contract.TurnResult{Key: "k"}
	gaveUp := contract.TurnResult{Key: "k", Cause: "Not Found: The requested model demo-7b does not exist (HTTP 404)", GaveUp: true}

	var w turnTroubles
	if !w.successDue("k") {
		t.Fatal("the first success since start must be reported")
	}
	w.due("k", ok, now)
	seq := w.beginSuccess("k")
	w.endSuccess("k", seq, false)
	if !w.successDue("k") {
		t.Fatal("a success the server never took must stay due")
	}
	seq = w.beginSuccess("k")
	w.endSuccess("k", seq, true)
	if w.successDue("k") {
		t.Fatal("once the server answered, a plain success is not reported again")
	}
	if !w.due("k", gaveUp, now.Add(10*time.Hour)) {
		t.Fatal("a gave-up failure must be reported at once")
	}
	if !w.successDue("k") {
		t.Fatal("a success after a reported failure must be reported")
	}
	w.due("k", ok, now.Add(11*time.Hour))
	seq = w.beginSuccess("k")
	w.endSuccess("k", seq, false)
	if !w.successDue("k") {
		t.Fatal("still unanswered: must stay due until the server answers")
	}
	seq = w.beginSuccess("k")
	w.endSuccess("k", seq, true)
	if w.successDue("k") {
		t.Fatal("answered now: not due anymore")
	}
}

func TestFailureDuringInFlightSuccessWins(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ok := contract.TurnResult{Key: "k"}
	gaveUp := contract.TurnResult{Key: "k", Cause: "Not Found: The requested model demo-7b does not exist (HTTP 404)", GaveUp: true}

	var w turnTroubles
	if !w.due("k", gaveUp, now) {
		t.Fatal("the first failure must be reported")
	}
	w.due("k", ok, now.Add(time.Minute))
	seqSent := w.beginSuccess("k")
	if !w.due("k", gaveUp, now.Add(2*time.Minute)) {
		t.Fatal("a new failure after a reported one must be reported again")
	}
	w.endSuccess("k", seqSent, true)
	if !w.successDue("k") {
		t.Fatal("a failure arrived while the success was in flight: the late answer must not mark the session well")
	}
	w.due("k", ok, now.Add(3*time.Minute))
	seqSent = w.beginSuccess("k")
	w.endSuccess("k", seqSent, true)
	if w.successDue("k") {
		t.Fatal("no failure since the report: the answered success must mark the session well")
	}
}

func TestExhaustedPlanIsReportedAtTheFirstFailure(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	stopped := contract.TurnResult{Key: "k", Cause: "opencode: turn stopped: Insufficient credit"}
	fact := stopped
	fact.PlanExhausted = true

	var w turnTroubles
	if !w.due("k", fact, now) {
		t.Fatal("a plan the tool stopped must be reported at the first failure")
	}
	if got := failureKind(fact); got != apiv3.TurnFailureQuota {
		t.Errorf("kind = %q, want %q", got, apiv3.TurnFailureQuota)
	}

	var v turnTroubles
	if v.due("k", stopped, now) {
		t.Error("a stop without the fact must wait for the wake-up threshold, as before")
	}
	if got := failureKind(stopped); got != apiv3.TurnFailureOther {
		t.Errorf("kind without the fact = %q, want %q", got, apiv3.TurnFailureOther)
	}
}

func TestFailureKindWithoutFactUnchanged(t *testing.T) {
	for cause, want := range map[string]apiv3.TurnFailureKind{
		"Rate limit exceeded":                apiv3.TurnFailureQuota,
		"upstream temporarily rate-limited":  apiv3.TurnFailureQuota,
		"connection refused":                 apiv3.TurnFailureNetwork,
		"The requested model does not exist": apiv3.TurnFailureModelGone,
		"Authentication required.":           apiv3.TurnFailureSignIn,
	} {
		if got := failureKind(contract.TurnResult{Key: "k", Cause: cause}); got != want {
			t.Errorf("failureKind(%q) = %q, want %q", cause, got, want)
		}
	}
}
