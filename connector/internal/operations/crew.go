package operations

import (
	"slices"
	"strconv"
	"strings"
)

const (
	crewsPath      = "/api/v3/crews"
	crewInstallUse = `odea crew install <structure> --version <n> --name "<crew name>" [--project <project>] [--reason "<why>"]`
	crewModeUse    = `odea crew mode <crew> <observe|block> --reason "<why>"`
	crewReplaceUse = `odea crew replace <crew> <structure> --reason "<why>"`
	crewRemoveUse  = `odea crew remove <crew> --reason "<why>"`
	crewReadyUse   = `odea crew ready <crew> [--seat <seat>] [--confirm]`
	crewPauseUse   = `odea crew pause <crew>`
	crewResumeUse  = `odea crew resume <crew>`
)

type crewInstallBody struct {
	Name         string `json:"name"`
	Version      int64  `json:"version"`
	RepositoryID *int64 `json:"repository_id,omitempty"`
	Reason       string `json:"reason"`
}

type crewChangeBody struct {
	Mode        string `json:"mode,omitempty"`
	StructureID int64  `json:"structure_id,omitempty"`
	Reason      string `json:"reason"`
}

type crewReadyBody struct {
	Seat    string `json:"seat,omitempty"`
	Confirm bool   `json:"confirm"`
}

func (g *Operations) crew(args A, _ *string) (Output, error) {
	operation, target := args.String("operation"), strings.TrimSpace(args.String("target"))
	value := strings.TrimSpace(args.String("value"))
	if operation == "ready" {
		return g.crewReady(target, value, args)
	}
	if args.Has("seat") || args.Bool("confirm") {
		return Output{}, usage("--seat and --confirm go with odea crew ready only", crewReadyUse)
	}
	if operation == "install" {
		return g.crewInstall(strings.TrimSpace(target+" "+value), args)
	}
	for _, option := range []string{"version", "name", "project"} {
		if args.Has(option) {
			return Output{}, usage("--"+option+" goes with odea crew install only", "odea help crew")
		}
	}
	switch operation {
	case "mode":
		if !slices.Contains([]string{"observe", "block"}, value) {
			return Output{}, usage("the mode is observe or block", crewModeUse)
		}
		return g.crewChange(target, operation, crewModeUse, crewChangeBody{Mode: value, Reason: args.String("reason")})
	case "replace":
		if value == "" {
			return Output{}, usage("the number or the name of the new structure is missing", crewReplaceUse)
		}
		if _, err := crewNumber(target, crewReplaceUse); err != nil {
			return Output{}, err
		}
		path, err := g.structurePath(value)
		if err != nil {
			return Output{}, err
		}
		structureID, err := strconv.ParseInt(strings.TrimPrefix(path, structuresPath+"/"), 10, 64)
		if err != nil {
			return Output{}, err
		}
		return g.crewChange(target, operation, crewReplaceUse, crewChangeBody{StructureID: structureID, Reason: args.String("reason")})
	case "pause", "resume":
		return g.crewPauseResume(operation, target, value, args)
	}
	if value != "" {
		return Output{}, usage("remove takes one crew, by its number", crewRemoveUse)
	}
	return g.crewChange(target, "remove", crewRemoveUse, crewChangeBody{Reason: args.String("reason")})
}

func (g *Operations) crewChange(target, gesture, form string, body crewChangeBody) (Output, error) {
	number, err := crewNumber(target, form)
	if err != nil {
		return Output{}, err
	}
	if body.Reason = strings.TrimSpace(body.Reason); body.Reason == "" {
		return Output{}, usage("--reason is missing: the owner reads it to decide", form)
	}
	return g.structureCall("POST", crewsPath+"/"+number+"/"+gesture, body)
}

func (g *Operations) crewPauseResume(operation, target, value string, args A) (Output, error) {
	form := crewPauseUse
	if operation == "resume" {
		form = crewResumeUse
	}
	number, err := crewNumber(target, form)
	if err != nil {
		return Output{}, err
	}
	if value != "" {
		return Output{}, usage(operation+" takes one crew, by its number", form)
	}
	if args.Has("reason") {
		return Output{}, usage("--reason does not go with odea crew "+operation, form)
	}
	return g.structureCall("POST", crewsPath+"/"+number+"/"+operation, nil)
}

func (g *Operations) crewReady(target, value string, args A) (Output, error) {
	number, err := crewNumber(target, crewReadyUse)
	if err != nil {
		return Output{}, err
	}
	if value != "" {
		return Output{}, usage("ready takes one crew, by its number", crewReadyUse)
	}
	for _, option := range []string{"reason", "version", "name", "project"} {
		if args.Has(option) {
			return Output{}, usage("--"+option+" does not go with odea crew ready", crewReadyUse)
		}
	}
	body := crewReadyBody{Seat: strings.TrimSpace(args.String("seat")), Confirm: args.Bool("confirm")}
	return g.structureCall("POST", crewsPath+"/"+number+"/ready", body)
}

func crewNumber(target, form string) (string, error) {
	number, err := strconv.ParseInt(strings.TrimPrefix(target, "#"), 10, 64)
	if err != nil || number < 1 {
		return "", usage("a crew is given by its number, which odea structure <n> shows", form)
	}
	return strconv.FormatInt(number, 10), nil
}

func (g *Operations) crewInstall(target string, args A) (Output, error) {
	version, given := args.Int64("version")
	name := strings.TrimSpace(args.String("name"))
	if !given || name == "" {
		return Output{}, usage("--version and --name are both needed: the version the crew follows, and its name", crewInstallUse)
	}
	path, err := g.structurePath(target)
	if err != nil {
		return Output{}, err
	}
	body := crewInstallBody{Name: name, Version: version, Reason: args.String("reason")}
	if project := strings.TrimSpace(args.String("project")); project != "" {
		found, _, _, err := g.resolveRepo(project)
		if err != nil {
			return Output{}, err
		}
		body.RepositoryID = &found.ID
	}
	return g.structureCall("POST", path+"/crews", body)
}
