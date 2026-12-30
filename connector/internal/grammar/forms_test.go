package grammar

import (
	"errors"
	"testing"
)

func TestTypedFormsAccepted(t *testing.T) {
	gram := testGrammar(t)
	for _, c := range []struct {
		argv []string
		want map[string]string
	}{
		{[]string{"react", "#253", "#14366", "approved"}, map[string]string{"thread": "253", "message": "14366", "reaction": "approved"}},
		{[]string{"read", "#35", "--since", "#2740"}, map[string]string{"thread": "35", "since": "2740"}},
		{[]string{"read", "35", "-n5"}, map[string]string{"thread": "35", "count": "5"}},
		{[]string{"write", "35", "--reply_to", "2741"}, map[string]string{"thread": "35", "reply_to": "2741"}},
		{[]string{"wake", "#88", "check the CI", "--in", "20m"}, map[string]string{"thread": "88", "text": "check the CI", "in": "20m"}},
		{[]string{"status", "2741", "--result", "lot delivered"}, map[string]string{"message": "2741", "state": "done", "result": "lot delivered"}},
	} {
		req, err := gram.Parse(c.argv)
		if err != nil {
			t.Errorf("%q : %v", c.argv, err)
			continue
		}
		for k, want := range c.want {
			if got := req.Args.String(k); got != want {
				t.Errorf("%q : %s = %q, want %q", c.argv, k, got, want)
			}
		}
	}
}

func TestTypedFormsRefused(t *testing.T) {
	gram := testGrammar(t)
	for _, c := range []struct {
		argv []string
		line string
	}{
		{[]string{"react", "253", "approved", "14366"}, "usage: <message>: an integer is expected (got 'approved') → odea react 253 14366 approved · odea help react"},
		{[]string{"react", "253", "approved"}, "usage: <message>: an integer is expected (got 'approved') → odea react 253 <message> approved · odea help react"},
		{[]string{"react", "253"}, "usage: <message> is missing → odea react 253 <message> <reaction> (quote #N: an unquoted # starts a shell comment) · odea help react"},
		{[]string{"react", "253", "14366"}, "usage: <reaction> is missing → odea react 253 14366 <reaction> · odea help react"},
		{[]string{"read", "35", "2740"}, "usage: too many arguments: '2740' (a text with spaces goes between quotes) → odea read 35 --since 2740 · odea help read"},
		{[]string{"read", "35", "--from", "2740"}, "usage: unknown option --from for \"read\" (known: --json --new --session --since -n) → --since <m> · odea help read"},
		{[]string{"write", "35", "hello", "world"}, "usage: too many arguments: 'hello world' (a text with spaces goes between quotes) → the text goes on standard input: odea write 35 <<'EOF' … EOF · odea help write"},
		{[]string{"status", "2741", "done", "lot", "delivered"}, "usage: too many arguments: 'lot delivered' (a text with spaces goes between quotes) → odea status 2741 done --result \"lot delivered\" · odea help status"},
		{[]string{"status", "2741"}, "usage: <state> is missing → odea help status"},
		{[]string{"status", "--result", "x"}, "usage: <message> is missing → odea status <message> <state> [--result \"<line>\"] · odea help status"},
		{[]string{"status", "done", "--result", "x"}, "usage: <message>: an integer is expected (got 'done') → odea status <message> done [--result \"<line>\"] · odea help status"},
		{[]string{"read", "#-5"}, "usage: <thread>: an integer is expected (got '#-5') → odea help read"},
		{[]string{"read", "#+5"}, "usage: <thread>: an integer is expected (got '#+5') → odea help read"},
		{[]string{"close", "88"}, "usage: <conclusion> is missing → odea close 88 <conclusion, one line> · odea help close"},
		{[]string{"wake"}, "usage: <thread> is missing → odea wake <thread> <what to do on waking> --in <duration> · odea help wake"},
		{[]string{"wakes"}, "usage: <thread> is missing → odea wakes <thread> · odea help wakes"},
		{[]string{"usage", "--window", "1d"}, "usage: --window: '1d' is not one of 15m | 1h | 5h | 24h | 7d | 30d | 90d | all → use --window 24h · odea help usage"},
		{[]string{"usage", "--window", "60m"}, "usage: --window: '60m' is not one of 15m | 1h | 5h | 24h | 7d | 30d | 90d | all → use --window 1h · odea help usage"},
		{[]string{"usage", "--window", "2h"}, "usage: --window: '2h' is not one of 15m | 1h | 5h | 24h | 7d | 30d | 90d | all → odea help usage"},
		{[]string{"reply", "35"}, "usage: unknown command \"reply\" → odea write <thread> --reply-to <m> <<'EOF' … EOF · odea help"},
	} {
		if line := formRefusal(t, gram, c.argv).Line(); line != c.line {
			t.Errorf("%q :\n want %s\n  got %s", c.argv, c.line, line)
		}
	}
}

func TestOptionHintsNameTheRightOption(t *testing.T) {
	gram := testGrammar(t)
	for _, c := range []struct {
		argv []string
		fix  string
	}{
		{[]string{"read", "35", "--limit", "5"}, "-n <count>"},
		{[]string{"file", "35", "42", "--output", "/tmp/x"}, "--to <path>"},
		{[]string{"write", "35", "--message", "hi"}, "the text goes on standard input: odea write <thread> <<'EOF' … EOF"},
		{[]string{"wake", "88", "x", "--in", "20m", "--repeat", "20m"}, "--every <duration>"},
		{[]string{"search", "x", "--type", "messages"}, "--in <kind>"},
		{[]string{"close", "88", "fin", "--yes"}, "--confirm"},
		{[]string{"status", "2741", "--note", "x"}, "--result <line>"},
		{[]string{"react", "253", "14366", "approved", "--delete"}, "--remove"},
		{[]string{"read", "35", "--unknown-flag"}, ""},
	} {
		if fix := formRefusal(t, gram, c.argv).Fix; fix != c.fix {
			t.Errorf("%q : fix %q, want %q", c.argv, fix, c.fix)
		}
	}
}

func TestDurationChoiceOnlyWhenOneChoiceMatches(t *testing.T) {
	choices := []string{"15m", "1h", "5h", "24h", "7d", "30d", "90d", "all"}
	for raw, want := range map[string]string{"1d": "24h", "1w": "7d", "60m": "1h", "1440m": "24h", "2h": "", "all": "", "x": "", "": ""} {
		got, ok := durationChoice(raw, choices)
		if ok != (want != "") || got != want {
			t.Errorf("durationChoice(%q) = (%q, %v), want %q", raw, got, ok, want)
		}
	}
}

func TestFileDownloadWithHashIsNotAWrite(t *testing.T) {
	gram := testGrammar(t)
	if gram.Writing("file", []string{"file", "#35", "#42"}) {
		t.Error("file #35 #42 : a download does not write")
	}
	if !gram.Writing("file", []string{"file", "archive", "#35", "#42"}) {
		t.Error("file archive #35 #42 : archiving writes")
	}
}

func formRefusal(t *testing.T, gram *Grammar, argv []string) *UsageError {
	t.Helper()
	_, err := gram.Parse(argv)
	var u *UsageError
	if !errors.As(err, &u) {
		t.Fatalf("%q : usage refusal expected, err = %v", argv, err)
	}
	return u
}
