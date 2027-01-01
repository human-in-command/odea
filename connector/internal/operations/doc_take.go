package operations

import (
	"encoding/json"
	"errors"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

type panelTakenBody struct {
	Details struct {
		Writer       string `json:"writer"`
		WritingSince string `json:"writing_since"`
	} `json:"details"`
}

type panelClaimRequest struct {
	Confirm bool `json:"confirm"`
}

func checkDocPanelOptions(act string, args A) error {
	if args.Bool("to_write") && act != "add" {
		return usage("--to-write goes with doc add: the panel is announced by its title alone",
			"odea doc add <thread> <n> --title \"Costs\" --to-write")
	}
	if args.Bool("keep") && act != "edit" {
		return usage("--keep goes with doc edit: the panel stays yours after that edit",
			"odea doc edit <thread> <n>.<panel> --keep <<'EOF' … EOF")
	}
	return nil
}

func (g *Operations) docClaim(args A, rest []string, act string) (Output, error) {
	again := "odea doc " + act + " <thread> <n>.<panel>"
	if len(rest) != 2 || !isPositiveInt(rest[0]) {
		return Output{}, usage("doc "+act+" requires <thread> <n>.<panel>", again)
	}
	thread := rest[0]
	deckID, blockRef, err := parseDocTarget(rest[1])
	if err != nil {
		return Output{}, err
	}
	if blockRef == "" {
		return Output{}, usage("doc "+act+" names a panel: <n>.<panel>", again)
	}
	if act == "release" && args.Bool("confirm") {
		return Output{}, usage("--confirm takes a panel over: it goes with doc take",
			"odea doc take <thread> <n>.<panel> --confirm")
	}
	blockID, pos, _, _, _, err := g.resolveBlockForEdit(thread, deckID, blockRef)
	if err != nil {
		return Output{}, err
	}
	var blk apiv3.BlockResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/blocks/"+blockID+"/"+act, panelClaimRequest{Confirm: args.Bool("confirm")}, &blk)
	if err != nil {
		return Output{}, g.panelClaimRefusal(err, thread, deckID+"."+pos, act)
	}
	done := "taken: you write it, and its next edit gives it back"
	if act == "release" {
		done = "released"
	}
	return Output{Text: "ok doc #" + deckID + "." + pos + " " + done + " · thread " + thread, Raw: raw}, nil
}

func (g *Operations) panelClaimRefusal(err error, thread, panel, act string) error {
	var refusal *api.Refusal
	if !errors.As(err, &refusal) || refusal.ErrorName != string(apiv3.CodePanelTaken) {
		return err
	}
	var body panelTakenBody
	_ = json.Unmarshal(refusal.Raw, &body)
	writer := body.Details.Writer
	if writer == "" {
		writer = "another session"
	}
	since := body.Details.WritingSince
	whatToDo := "take it over with odea doc take " + thread + " " + panel + " --confirm"
	if act == "release" {
		whatToDo = "only its writer gives it back; to take it over: odea doc take " + thread + " " + panel + " --confirm"
	}
	return &local.LocalRefusal{
		Code:     "panel_taken",
		Why:      writer + " is writing this panel since " + g.hm(since),
		WhatToDo: whatToDo,
	}
}
