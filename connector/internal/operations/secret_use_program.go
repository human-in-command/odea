package operations

import (
	"fmt"
	"strings"
	"time"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
)

const (
	secretProgramTimeout   = 10 * time.Minute
	secretProgramOutputMax = 8 << 10
	secretHidden           = "[secret hidden]"
)

type startedProgram interface {
	deliver(value string) error
	abort()
	finish() programEnd
}

type programStarter func(program string, args []string, dir string) (startedProgram, error)

type programEnd struct {
	exit   int
	status string
	stdout *cappedBuffer
	stderr *cappedBuffer
}

type cappedBuffer struct {
	data      []byte
	limit     int
	truncated bool
}

func (b *cappedBuffer) Write(chunk []byte) (int, error) {
	size := len(chunk)
	room := max(b.limit-len(b.data), 0)
	if size > room {
		b.truncated = true
		chunk = chunk[:room]
	}
	b.data = append(b.data, chunk...)
	return size, nil
}

type programRun struct {
	id        int64
	program   string
	hidden    []string
	end       programEnd
	inputLost bool
}

func (g *Operations) secretUseProgram(args A, program string) (Output, error) {
	started, err := g.startProgram(program, programArgs(args), args.String(cwdKey))
	if err != nil {
		return Output{}, programStartRefusal(program, err)
	}
	secret, err := g.claimSecret(args)
	if err != nil {
		started.abort()
		return Output{}, err
	}
	writeErr := started.deliver(secret.Secret)
	run := programRun{
		id:        secret.ID,
		program:   program,
		hidden:    secretCandidates(secret.Secret),
		end:       started.finish(),
		inputLost: writeErr != nil,
	}
	return run.output(), nil
}

func programArgs(args A) []string {
	items := args.List("arg")
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.Str(); ok {
			out = append(out, s)
		}
	}
	return out
}

func programStartRefusal(program string, err error) error {
	return &local.LocalRefusal{
		Code:     "program",
		Why:      "cannot start " + program + " (" + errText(err) + "): nothing was claimed, the secret is still available",
		WhatToDo: "check the program's path and that it is executable, then run the command again",
	}
}

func programStatus(timedOut bool, exit int, abnormal bool) (int, string) {
	switch {
	case timedOut:
		return grammar.REFUSAL, "stopped after " + secretProgramTimeout.String() + ", killed"
	case abnormal:
		return grammar.REFUSAL, "ended abnormally"
	}
	return exit, ""
}

func (r programRun) output() Output {
	var lines []string
	if text := r.redact(r.end.stdout); text != "" {
		lines = append(lines, text)
	}
	if text := r.redact(r.end.stderr); text != "" {
		lines = append(lines, "stderr:", text)
	}
	summary := fmt.Sprintf("secret #%d used by %s · exit code %d · consumed: a one-time secret, it cannot be read again", r.id, r.program, r.end.exit)
	if r.end.status != "" {
		summary += " · " + r.end.status
	}
	if r.inputLost {
		summary += " · the program did not read its standard input"
	}
	lines = append(lines, summary)
	return Output{Text: strings.Join(lines, "\n"), Code: r.end.exit}
}

func (r programRun) redact(buf *cappedBuffer) string {
	if buf == nil {
		return ""
	}
	text := hideSecret(buf.data, r.hidden, buf.truncated)
	if buf.truncated {
		text += fmt.Sprintf("\n(output cut after %d bytes)", secretProgramOutputMax)
	}
	return strings.TrimRight(text, "\n")
}

func secretCandidates(value string) []string {
	out := []string{value}
	if trimmed := strings.TrimSpace(value); trimmed != "" && trimmed != value {
		out = append(out, trimmed)
	}
	return out
}

func hideSecret(data []byte, values []string, truncated bool) string {
	text := string(data)
	for _, value := range values {
		text = strings.ReplaceAll(text, value, secretHidden)
	}
	if truncated {
		for _, value := range values {
			text = trimPartialSuffix(text, value)
		}
	}
	return strings.ToValidUTF8(text, "?")
}

func trimPartialSuffix(text, value string) string {
	for k := len(value) - 1; k > 0; k-- {
		if strings.HasSuffix(text, value[:k]) {
			return text[:len(text)-k]
		}
	}
	return text
}
