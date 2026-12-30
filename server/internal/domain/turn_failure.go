package domain

import "strings"

const turnFailureCauseMax = 200

// TurnFailureCause cleans the cause a connector gives for a failed turn: one
// bounded line.
func TurnFailureCause(raw string) string {
	s := strings.TrimRight(strings.Join(strings.Fields(raw), " "), ". ")
	if s == "" {
		return "unknown error"
	}
	if r := []rune(s); len(r) > turnFailureCauseMax {
		s = strings.TrimSpace(string(r[:turnFailureCauseMax-1])) + "…"
	}
	return s
}

// ModelGoneHint: appended to the line of a failure whose kind is model_gone.
const ModelGoneHint = " The model no longer exists on its provider: relaunch the session with another model."

// QuotaHint: appended to the line of a failure whose kind is quota.
const QuotaHint = " The usage limit is reached: wait for it to reset, or relaunch the session with another agent or model."

const CredentialHint = " Replace the API key of the subscription in Subscriptions, or relaunch the session on another subscription."

func TurnFailureLine(cause, tool, machine string, signIn bool) string {
	if !signIn {
		return cause + "."
	}
	if tool == "" {
		tool = "the tool"
	}
	if machine != "" {
		machine = " on " + machine
	}
	return cause + ". Sign in to " + tool + machine + " again."
}
