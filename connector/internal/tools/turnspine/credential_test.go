package turnspine

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const leasedSample = "test-key-0123456789"

type doneTurn struct{ output, errs string }

func (t *doneTurn) Finished() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}
func (t *doneTurn) Result() (string, error)            { return t.output, nil }
func (t *doneTurn) Errors() string                     { return t.errs }
func (t *doneTurn) Active() bool                       { return false }
func (t *doneTurn) Stop() error                        { return nil }
func (t *doneTurn) Fingerprint() (int, string, string) { return 0, "", "" }

func managedConv(key string) *recConv {
	conv := &recConv{Record: NewRecord(key, key, "/repo", "", "", "google/demo")}
	conv.SetSpineSID(7)
	conv.SetSpineAccess(contract.AccountAccess{
		ToolAccountID: 30, AccessMode: apiv3.AccessModeAPIKey, Payer: apiv3.AllowancePayerPaid,
		CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	})
	return conv
}

func lease(value, fingerprint string) contract.LeasedCredential {
	return contract.LeasedCredential{Secret: contract.NewAccountSecret(value), Fingerprint: fingerprint}
}

func TestWakeAsksForTheKeyOfTheSessionEachTurn(t *testing.T) {
	core, _ := refusalCore(t)
	conv := managedConv("k1")
	core.Convs["k1"] = conv
	var asked []contract.CredentialRequest
	answers := []contract.LeasedCredential{lease("first-key-000", "fp-1"), lease("second-key-000", "fp-2")}
	core.WireTurnCredentials(func(request contract.CredentialRequest) (contract.LeasedCredential, error) {
		asked = append(asked, request)
		return answers[len(asked)-1], nil
	})
	for turn, want := range []string{"first-key-000", "second-key-000"} {
		got, err := WakeCredential(core, conv)
		if err != nil || got.Secret.Reveal() != want {
			t.Fatalf("turn %d: %v", turn, err)
		}
	}
	want := contract.CredentialRequest{ToolAccountID: 30, Purpose: apiv3.CredentialLeaseWake, SessionID: 7, Tool: "toolx"}
	if len(asked) != 2 || asked[0] != want || asked[1] != want {
		t.Fatalf("asked = %+v", asked)
	}
	if conv.SpineCredentialFingerprint() != "fp-2" {
		t.Errorf("fingerprint = %q, want that of the last key", conv.SpineCredentialFingerprint())
	}
	if _, err := WakeCredential(core, &recConv{Record: NewRecord("k2", "k2", "/repo", "", "", "")}); err != nil || len(asked) != 2 {
		t.Errorf("a session on a login asked for a key: %v", err)
	}
}

func TestFinalLeaseRefusalGivesUpAndATransientOneRetries(t *testing.T) {
	core, events := refusalCore(t)
	if got := TurnCredentialRefused(core, "k1", &contract.CredentialRefusal{Reason: "API key unavailable: suspended"}); got != TurnGaveUp {
		t.Fatalf("final refusal = %d, want given up", got)
	}
	if got := TurnCredentialRefused(core, "k1", contract.NewFailure("API key not received from Odea: timeout")); got != TurnFailed {
		t.Fatalf("transient failure = %d, want retried", got)
	}
	if len(*events) != 2 || !(*events)[0].GaveUp || !(*events)[0].CredentialRefused || (*events)[1].GaveUp || (*events)[1].CredentialRefused {
		t.Fatalf("events = %+v", *events)
	}
}

func TestLaunchErrorKeepsItsNature(t *testing.T) {
	var refusal *contract.Refusal
	if err := CredentialLaunchError(&contract.CredentialRefusal{Reason: "no"}); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeAccountCredentialUnavailable {
		t.Errorf("final refusal = %v", err)
	}
	var failure *contract.Failure
	if err := CredentialLaunchError(contract.NewFailure("timeout")); !errors.As(err, &failure) {
		t.Errorf("transient = %v", err)
	}
}

func TestLeasedKeyReplacesEveryOther(t *testing.T) {
	env := []string{"PATH=/bin", "OPENAI_API_KEY=a", "GEMINI_API_KEY=b", "HF_TOKEN=c", "NOTES=x_API_KEY"}
	got := WithLeasedKey(env, "linux", []string{"HF_TOKEN"}, "GEMINI_API_KEY", contract.NewAccountSecret(leasedSample))
	if want := []string{"PATH=/bin", "NOTES=x_API_KEY", "GEMINI_API_KEY=" + leasedSample}; !slices.Equal(got, want) {
		t.Errorf("environment has %d entries, want %d", len(got), len(want))
	}
	if left := WithLeasedKey([]string{"OpenAI_Api_Key=a"}, "windows", nil, "XAI_API_KEY", contract.NewAccountSecret("v")); len(left) != 1 {
		t.Errorf("windows keeps a key under another case: %d entries", len(left))
	}
}

func TestMaskedWriterHidesAKeyAcrossTheHoldLimit(t *testing.T) {
	for _, before := range []int{maskHold - len(leasedSample) + 2, maskHold - 4, maskHold} {
		var out strings.Builder
		writer := MaskedWriter(&out, leasedSample)
		text := strings.Repeat("a", before) + leasedSample + "zz"
		if _, err := writer.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		if got, want := out.String(), strings.Repeat("a", before)+MaskedSecret+"zz"; got != want {
			t.Errorf("key at %d: %d bytes written, want %d", before, len(got), len(want))
		}
	}
}

func TestLeasedKeyReplacesAKeyUnderAnotherCaseOnWindows(t *testing.T) {
	got := WithLeasedKey([]string{"hf_token=a", "Lease_Var=b"}, "windows", []string{"Hf_Token"}, "LEASE_VAR", contract.NewAccountSecret("v"))
	if want := []string{"LEASE_VAR=v"}; !slices.Equal(got, want) {
		t.Errorf("windows keeps %d entries, want %d", len(got), len(want))
	}
}

func batchOutcome(t *testing.T, core *Core[*recConv], conv *recConv, output string, facts Facts) BatchResult {
	t.Helper()
	core.CollectFacts = func(_ *recConv, out, errs string) Facts {
		if strings.Contains(out+errs, leasedSample) {
			t.Error("the tool's reader received the key")
		}
		facts.Tool, facts.Stderr = "toolx", errs
		return facts
	}
	KeepCredential(core, conv, lease(leasedSample, "fp-1"))
	return ReportTurn(core, TurnPrep[*recConv]{Conv: conv}, &doneTurn{output: output, errs: "echo " + leasedSample}, nil, time.Now())
}

func TestRefusedKeyEndsTheBatchWithoutRetry(t *testing.T) {
	var journal []string
	core, events := refusalCore(t)
	core.Journal = func(line string) { journal = append(journal, line) }
	conv := managedConv("k1")
	core.Convs["k1"] = conv
	for name, tc := range map[string]struct {
		facts       Facts
		outcome     int
		refused     bool
		fingerprint string
	}{
		"refused key":  {Facts{Outcome: "error", ErrStatus: 401, ErrMessage: "HTTP 401"}, TurnGaveUp, true, "fp-1"},
		"bare 403":     {Facts{Outcome: "error", ErrStatus: 403, ErrMessage: "flagged"}, TurnGaveUp, true, ""},
		"no credit":    {Facts{Outcome: "error", ErrStatus: 402, ErrMessage: "payment"}, TurnFailed, false, "fp-1"},
		"provider 503": {Facts{Outcome: "error", ErrStatus: 503, ErrMessage: "unavailable"}, TurnFailed, false, ""},
	} {
		*events = nil
		if got := batchOutcome(t, core, conv, "said "+leasedSample, tc.facts); got.Outcome != tc.outcome {
			t.Errorf("%s = %d, want %d", name, got.Outcome, tc.outcome)
		}
		if len(*events) != 1 || (*events)[0].CredentialRefused != tc.refused || (*events)[0].CredentialFingerprint != tc.fingerprint {
			t.Errorf("%s: events = %+v", name, *events)
		}
	}
	if !core.credentials.held("k1").Secret.Empty() {
		t.Error("the key outlives its turn in memory")
	}
	if strings.Contains(strings.Join(journal, "\n"), leasedSample) {
		t.Error("the journal holds the key")
	}
}

func TestSuccessConfirmsTheKeyThatRan(t *testing.T) {
	core, events := refusalCore(t)
	conv := managedConv("k1")
	core.Convs["k1"] = conv
	got := batchOutcome(t, core, conv, "ok", Facts{Settled: true, Outcome: "ok", Requests: 1, Text: "done"})
	if got.Outcome != TurnEntered || len(*events) != 1 || (*events)[0].Cause != "" || (*events)[0].CredentialFingerprint != "fp-1" {
		t.Fatalf("outcome = %+v, events = %+v", got, *events)
	}
}

func TestTurnFoundAfterARestartHidesItsKey(t *testing.T) {
	core, _ := refusalCore(t)
	conv := managedConv("k1")
	conv.SetSpineCredentialFingerprint("fp-1")
	core.CollectFacts = func(_ *recConv, out, errs string) Facts {
		return Facts{ErrMessage: out, Stderr: errs, Text: out}
	}
	core.WireTurnCredentials(func(contract.CredentialRequest) (contract.LeasedCredential, error) {
		return lease(leasedSample, "fp-1"), nil
	})
	if facts, errs := foldFacts(core, conv, "said "+leasedSample, leasedSample); facts.Text != "said "+MaskedSecret || errs != MaskedSecret {
		t.Errorf("same key: %q, %q", facts.Text, errs)
	}
	core.WireTurnCredentials(func(contract.CredentialRequest) (contract.LeasedCredential, error) {
		return lease("another-key-000", "fp-2"), nil
	})
	facts, errs := foldFacts(core, conv, "said key="+leasedSample, leasedSample)
	if strings.Contains(facts.Text+facts.ErrMessage+facts.Stderr+errs, leasedSample) {
		t.Errorf("replaced key shown: %+v, %q", facts, errs)
	}
}
