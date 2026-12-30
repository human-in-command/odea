package operations

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

type fakeProgram struct {
	delivered  string
	deliverErr error
	aborted    bool
	end        programEnd
}

func (f *fakeProgram) deliver(value string) error {
	f.delivered = value
	return f.deliverErr
}

func (f *fakeProgram) abort() { f.aborted = true }

func (f *fakeProgram) finish() programEnd { return f.end }

func fakeStarter(prog *fakeProgram, startErr error, seen *[]string) programStarter {
	return func(name string, args []string, dir string) (startedProgram, error) {
		*seen = append(*seen, name+" "+strings.Join(args, " ")+" in "+dir)
		if startErr != nil {
			return nil, startErr
		}
		return prog, nil
	}
}

func claimReply(value string, calls *[]string, refusal error) func(method, path string, body any) (any, error) {
	return func(method, path string, body any) (any, error) {
		*calls = append(*calls, method+" "+path)
		if refusal != nil {
			return nil, refusal
		}
		return pyjson.O("id", int64(7), "secret", value, "erased", true, "note", "Staging key"), nil
	}
}

func useArgs(extra A) A {
	args := A{"thread": grammar.Int64(35), "secret": grammar.Int64(7)}
	for k, v := range extra {
		args[k] = v
	}
	return args
}

func TestSecretUseNeedsExactlyOneMode(t *testing.T) {
	var calls []string
	ops := testOps(t, claimReply("unused-value", &calls, nil))
	both := useArgs(A{"program": grammar.Str("tool"), "to_file": grammar.Str(filepath.Join(t.TempDir(), "out"))})
	if _, err := Table["secret-use"](ops, both, nil); err == nil {
		t.Fatal("expected usage error when both --program and --to-file are given")
	}
	if _, err := Table["secret-use"](ops, useArgs(A{}), nil); err == nil {
		t.Fatal("expected usage error when neither --program nor --to-file is given")
	}
	if len(calls) != 0 {
		t.Fatalf("no claim expected without a mode, got %v", calls)
	}
}

func TestSecretUseFileRefusesArgBeforeClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unwritten.env")
	var calls []string
	ops := testOps(t, claimReply("unclaimed-value-99", &calls, nil))
	args := useArgs(A{"to_file": grammar.Str(path), "arg": grammar.StrList("-v")})
	if _, err := Table["secret-use"](ops, args, nil); err == nil {
		t.Fatal("expected a usage error when --arg is given with --to-file")
	}
	if len(calls) != 0 {
		t.Fatalf("the secret must not be claimed, got %v", calls)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("no file must be created, stat error = %v", err)
	}
}

func TestSecretUseProgramGetsValueHidesItAndReturnsExitCode(t *testing.T) {
	const value = "sk-helper-value-4242"
	var calls, starts []string
	prog := &fakeProgram{end: programEnd{
		exit:   3,
		stdout: &cappedBuffer{data: []byte("got: " + value + "\n"), limit: 1024},
		stderr: &cappedBuffer{data: []byte("err: " + value), limit: 1024},
	}}
	ops := testOps(t, claimReply(value, &calls, nil))
	ops.startProgram = fakeStarter(prog, nil, &starts)
	dir := t.TempDir()
	args := useArgs(A{"program": grammar.Str("tool"), "arg": grammar.StrList("-v", "x"), cwdKey: grammar.Str(dir)})
	out, err := Table["secret-use"](ops, args, nil)
	if err != nil {
		t.Fatalf("secret-use failed: %v", err)
	}
	if prog.delivered != value {
		t.Fatalf("the program received %q on its standard input, want the secret", prog.delivered)
	}
	if out.Code != 3 {
		t.Fatalf("exit code = %d, want the program's 3", out.Code)
	}
	if strings.Contains(out.Text, value) {
		t.Fatal("output must never contain the secret value")
	}
	for _, want := range []string{"got: [secret hidden]", "err: [secret hidden]", "stderr:", "exit code 3", "consumed"} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("output %q lacks %q", out.Text, want)
		}
	}
	if len(calls) != 1 || calls[0] != "POST /api/v3/threads/35/secrets/7/claim" {
		t.Fatalf("unexpected calls: %v", calls)
	}
	if len(starts) != 1 || starts[0] != "tool -v x in "+dir {
		t.Fatalf("unexpected starts: %v", starts)
	}
}

func TestSecretUseProgramThatCannotStartKeepsSecret(t *testing.T) {
	const value = "unclaimed-value-77"
	var calls, starts []string
	ops := testOps(t, claimReply(value, &calls, nil))
	ops.startProgram = fakeStarter(nil, errors.New("no such file"), &starts)
	_, err := Table["secret-use"](ops, useArgs(A{"program": grammar.Str("missing-tool")}), nil)
	if err == nil {
		t.Fatal("expected a refusal when the program cannot start")
	}
	if len(calls) != 0 {
		t.Fatalf("the secret must not be claimed when the program cannot start, got %v", calls)
	}
	if strings.Contains(err.Error(), value) {
		t.Fatal("refusal must never contain the secret value")
	}
}

func TestSecretUseProgramStopsWhenClaimIsRefused(t *testing.T) {
	var calls, starts []string
	prog := &fakeProgram{}
	ops := testOps(t, claimReply("", &calls, errors.New("secret already claimed")))
	ops.startProgram = fakeStarter(prog, nil, &starts)
	out, err := Table["secret-use"](ops, useArgs(A{"program": grammar.Str("tool")}), nil)
	if err == nil {
		t.Fatalf("expected the claim refusal, got output %q", out.Text)
	}
	if !prog.aborted || prog.delivered != "" {
		t.Fatalf("a refused claim must stop the program without delivering: aborted=%v delivered=%q", prog.aborted, prog.delivered)
	}
	if out.Text != "" {
		t.Fatalf("no output expected when the claim is refused, got %q", out.Text)
	}
}

func TestSecretUseProgramReportsUnreadInput(t *testing.T) {
	const value = "unread-value-9"
	var calls, starts []string
	prog := &fakeProgram{deliverErr: errors.New("broken pipe"), end: programEnd{exit: 0}}
	ops := testOps(t, claimReply(value, &calls, nil))
	ops.startProgram = fakeStarter(prog, nil, &starts)
	out, err := Table["secret-use"](ops, useArgs(A{"program": grammar.Str("tool")}), nil)
	if err != nil {
		t.Fatalf("secret-use failed: %v", err)
	}
	if !strings.Contains(out.Text, "did not read its standard input") || !strings.Contains(out.Text, "consumed") {
		t.Fatalf("output must say the input was lost after the claim: %q", out.Text)
	}
	if strings.Contains(out.Text, value) {
		t.Fatal("output must never contain the secret value")
	}
}

func TestSecretUseProgramHidesValueInCutOutput(t *testing.T) {
	const value = "sk-live-4242"
	var calls, starts []string
	prog := &fakeProgram{end: programEnd{
		stdout: &cappedBuffer{data: []byte("result sk-"), limit: 10, truncated: true},
	}}
	ops := testOps(t, claimReply(value, &calls, nil))
	ops.startProgram = fakeStarter(prog, nil, &starts)
	out, err := Table["secret-use"](ops, useArgs(A{"program": grammar.Str("tool")}), nil)
	if err != nil {
		t.Fatalf("secret-use failed: %v", err)
	}
	if strings.Contains(out.Text, "sk-") {
		t.Fatalf("a cut output must not leak the start of the secret: %q", out.Text)
	}
	if !strings.Contains(out.Text, "output cut after") {
		t.Fatalf("a cut output must say so: %q", out.Text)
	}
}

func TestSecretUseFileWritesNewPrivateFile(t *testing.T) {
	const value = "file-value-123"
	path := filepath.Join(t.TempDir(), "secret.env")
	var calls []string
	ops := testOps(t, claimReply(value, &calls, nil))
	out, err := Table["secret-use"](ops, useArgs(A{"to_file": grammar.Str(path)}), nil)
	if err != nil {
		t.Fatalf("secret-use --to-file failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != value {
		t.Fatalf("file content = %q, want the secret value", data)
	}
	if strings.Contains(out.Text, value) {
		t.Fatal("output must never contain the secret value")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("file mode = %o, want 600", perm)
		}
	}
}

func TestSecretUseFileRefusesExistingFileBeforeClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.env")
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	var calls []string
	ops := testOps(t, claimReply("unclaimed-value-88", &calls, nil))
	if _, err := Table["secret-use"](ops, useArgs(A{"to_file": grammar.Str(path)}), nil); err == nil {
		t.Fatal("expected a refusal for an existing file")
	}
	if len(calls) != 0 {
		t.Fatalf("the secret must not be claimed when the file exists, got %v", calls)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep me" {
		t.Fatalf("existing file was modified: %q", data)
	}
}

func TestSecretUseFileRemovedWhenClaimIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "refused.env")
	var calls []string
	ops := testOps(t, claimReply("", &calls, errors.New("gone")))
	if _, err := Table["secret-use"](ops, useArgs(A{"to_file": grammar.Str(path)}), nil); err == nil {
		t.Fatal("expected the claim refusal")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the empty file must be removed after a refused claim, stat error = %v", err)
	}
}

func TestCappedBufferKeepsOnlyItsLimit(t *testing.T) {
	b := &cappedBuffer{limit: 4}
	written, err := b.Write([]byte("abcdefghij"))
	if err != nil || written != 10 {
		t.Fatalf("Write = %d, %v: a capped writer must accept everything", written, err)
	}
	if string(b.data) != "abcd" || !b.truncated {
		t.Fatalf("kept %q truncated=%v", b.data, b.truncated)
	}
}

func TestProgramStatusNamesTimeoutAndAbnormalEnd(t *testing.T) {
	if code, status := programStatus(false, 5, false); code != 5 || status != "" {
		t.Fatalf("normal end = %d %q", code, status)
	}
	if code, status := programStatus(true, 0, false); code != grammar.REFUSAL || !strings.Contains(status, "killed") {
		t.Fatalf("timeout = %d %q", code, status)
	}
	if code, status := programStatus(false, 0, true); code != grammar.REFUSAL || status != "ended abnormally" {
		t.Fatalf("abnormal end = %d %q", code, status)
	}
}

func TestHideSecretRedactsWholeAndCutValues(t *testing.T) {
	if got := hideSecret([]byte("a sk-1 b sk-1\n"), []string{"sk-1"}, false); got != "a [secret hidden] b [secret hidden]\n" {
		t.Fatalf("whole values: %q", got)
	}
	if got := hideSecret([]byte("x sk-"), []string{"sk-1"}, true); got != "x " {
		t.Fatalf("cut value must not leak its prefix: %q", got)
	}
	if got := hideSecret([]byte("x sk-"), []string{"sk-1"}, false); got != "x sk-" {
		t.Fatalf("untruncated output keeps its text: %q", got)
	}
}

func TestPrepareSecretUseResolvesPaths(t *testing.T) {
	current := t.TempDir()
	toFile := useArgs(A{"to_file": grammar.Str(filepath.Join("out", "secret.env"))})
	if err := PrepareSecretUse(toFile, current); err != nil {
		t.Fatal(err)
	}
	if got := toFile.String("to_file"); got != filepath.Join(current, "out", "secret.env") {
		t.Fatalf("to_file = %q, want it made absolute from the current folder", got)
	}
	program := useArgs(A{"program": grammar.Str("./tool")})
	if err := PrepareSecretUse(program, current); err != nil {
		t.Fatal(err)
	}
	if got := program.String("program"); got != filepath.Join(current, "tool") {
		t.Fatalf("program = %q, want it made absolute from the current folder", got)
	}
	unknown := useArgs(A{"program": grammar.Str("no-such-program-odea-test")})
	if err := PrepareSecretUse(unknown, current); err == nil {
		t.Fatal("expected a refusal for a program absent from PATH")
	}
	if err := PrepareSecretUse(toFile, ""); err == nil {
		t.Fatal("expected a refusal when the current folder is unknown")
	}
}

func TestSecretUseGrammarParses(t *testing.T) {
	gram, err := grammar.Embedded()
	if err != nil {
		t.Fatalf("Embedded grammar: %v", err)
	}
	res, err := gram.Parse([]string{"secret-use", "35", "7", "--program", "./check", "--arg", "-v", "--arg", "x"})
	if err != nil {
		t.Fatalf("Parse secret-use: %v", err)
	}
	secret, ok := res.Args.Int64("secret")
	if res.Command != "secret-use" || !ok || secret != 7 || res.Args.String("program") != "./check" || len(res.Args.List("arg")) != 2 {
		t.Fatalf("unexpected parsed args: %+v", res)
	}
	if _, err := gram.Parse([]string{"secret-use", "35", "7", "leaked-value"}); err == nil {
		t.Fatal("expected usage error for a positional value")
	}
	toSession, err := gram.Parse([]string{"secret", "35", "--label", "API key", "--to", "61"})
	if err != nil {
		t.Fatalf("Parse secret --to: %v", err)
	}
	if session, ok := toSession.Args.Int64("to"); !ok || session != 61 {
		t.Fatalf("--to = %d, %v", session, ok)
	}
}
