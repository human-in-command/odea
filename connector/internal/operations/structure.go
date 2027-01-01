package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	structuresPath       = "/api/v3/structures"
	structureTextHelp    = "odea help structure-text says how to write it; odea structure <n> --json prints one to start from"
	structureEditUsage   = `odea structure edit <n> --version <n> --reason "<why>" --file <path>`
	structureValidateUse = `odea structure validate <n> --version <n> --reason "<why>"`
	structureInstallForm = `odea structure install <n> --version <n> --name "<crew name>" [--project <project>] [--reason "<why>"]`
)

var structureOptions = map[string][]string{
	"":         {"version"},
	"new":      {"reason"},
	"edit":     {"version", "reason"},
	"validate": {"version", "reason"},
	"install":  {"version", "reason", "name", "project"},
}

type structureWriteBody struct {
	Structure   json.RawMessage `json:"structure"`
	BaseVersion int64           `json:"base_version,omitempty"`
	Reason      string          `json:"reason"`
}

type structureValidateBody struct {
	Reason string `json:"reason"`
}

type structureInstallBody struct {
	Name         string `json:"name"`
	Version      int64  `json:"version"`
	RepositoryID *int64 `json:"repository_id,omitempty"`
	Reason       string `json:"reason"`
}

type structureReply struct {
	Text      string          `json:"text"`
	Structure json.RawMessage `json:"structure"`
}

type structureNames struct {
	Structures []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"structures"`
}

func (g *Operations) structure(args A, text *string) (Output, error) {
	operation, target := args.String("operation"), strings.TrimSpace(args.String("target"))
	allowed, writes := structureOptions[operation]
	if !writes {
		operation, target, allowed = "", strings.TrimSpace(operation+" "+target), structureOptions[""]
	}
	if err := checkStructureOptions(args, operation, target, allowed); err != nil {
		return Output{}, err
	}
	switch operation {
	case "new":
		return g.structureNew(args, text)
	case "edit":
		return g.structureEdit(target, args, text)
	case "validate":
		return g.structureValidate(target, args)
	case "install":
		return g.structureInstall(target, args)
	}
	if target == "" {
		return g.structureCall("GET", structuresPath, nil)
	}
	return g.structureRead(target, args)
}

func checkStructureOptions(args A, operation, target string, allowed []string) error {
	shown := strings.TrimSpace("odea structure " + operation)
	for _, option := range []string{"version", "reason", "name", "project"} {
		if args.Has(option) && !slices.Contains(allowed, option) {
			return usage("--"+option+" has no use with "+shown, "odea help structure")
		}
	}
	if number, given := args.Int64("version"); given && number < 1 {
		return usage("a version is a number from 1", "odea structure <n> says which one is the last")
	}
	switch {
	case operation == "new" && target != "":
		return usage("new takes no number nor name: the name is in the text", structureTextHelp)
	case operation != "" && operation != "new" && target == "":
		return usage("the number or the name of the structure is missing", "odea structure lists them")
	}
	return nil
}

func (g *Operations) structureCall(method, path string, body any) (Output, error) {
	var reply structureReply
	raw, err := g.sendRuntime(method, path, body, &reply)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: reply.Text, Raw: g.shownForShell(raw)}, nil
}

func (g *Operations) structureRead(target string, args A) (Output, error) {
	path, err := g.structurePath(target)
	if err != nil {
		return Output{}, err
	}
	if args.Has("version") {
		path += Q(Param{"version", args.String("version")})
	}
	var reply structureReply
	raw, err := g.sendRuntime("GET", path, nil, &reply)
	if err != nil {
		return Output{}, err
	}
	if hasRawValue(reply.Structure) {
		raw = reply.Structure
	}
	return Output{Text: reply.Text, Raw: g.shownForShell(raw)}, nil
}

func (g *Operations) structureNew(args A, text *string) (Output, error) {
	written, err := structureText(text, "odea structure new --file <path>")
	if err != nil {
		return Output{}, err
	}
	return g.structureCall("POST", structuresPath, structureWriteBody{Structure: written, Reason: args.String("reason")})
}

func (g *Operations) structureEdit(target string, args A, text *string) (Output, error) {
	version, given := args.Int64("version")
	if !given {
		return Output{}, usage("--version is missing: the version your text was written from", structureEditUsage)
	}
	reason := strings.TrimSpace(args.String("reason"))
	if reason == "" {
		return Output{}, usage("--reason is missing: the fact that calls for this change, and what you do not know", structureEditUsage)
	}
	written, err := structureText(text, structureEditUsage)
	if err != nil {
		return Output{}, err
	}
	path, err := g.structurePath(target)
	if err != nil {
		return Output{}, err
	}
	return g.structureCall("POST", path+"/versions", structureWriteBody{Structure: written, BaseVersion: version, Reason: reason})
}

func (g *Operations) structureValidate(target string, args A) (Output, error) {
	version, given := args.Int64("version")
	reason := strings.TrimSpace(args.String("reason"))
	if !given || reason == "" {
		return Output{}, usage("--version and --reason are both needed: the version the owner would validate, and the fact that calls for it", structureValidateUse)
	}
	path, err := g.structurePath(target)
	if err != nil {
		return Output{}, err
	}
	return g.structureCall("POST", path+"/versions/"+strconv.FormatInt(version, 10)+"/validate", structureValidateBody{Reason: reason})
}

func (g *Operations) structureInstall(target string, args A) (Output, error) {
	version, given := args.Int64("version")
	name := strings.TrimSpace(args.String("name"))
	if !given || name == "" {
		return Output{}, usage("--version and --name are both needed: the version the crew follows, and its name", structureInstallForm)
	}
	path, err := g.structurePath(target)
	if err != nil {
		return Output{}, err
	}
	body := structureInstallBody{Name: name, Version: version, Reason: args.String("reason")}
	if project := strings.TrimSpace(args.String("project")); project != "" {
		found, _, _, err := g.resolveRepo(project)
		if err != nil {
			return Output{}, err
		}
		body.RepositoryID = &found.ID
	}
	return g.structureCall("POST", path+"/crews", body)
}

func (g *Operations) structurePath(target string) (string, error) {
	if number, err := strconv.ParseInt(strings.TrimPrefix(target, "#"), 10, 64); err == nil && number > 0 {
		return structuresPath + "/" + strconv.FormatInt(number, 10), nil
	}
	var known structureNames
	if _, err := g.sendRuntime("GET", structuresPath, nil, &known); err != nil {
		return "", err
	}
	var found []string
	for _, listed := range known.Structures {
		if listed.Name == target {
			found = append(found, strconv.FormatInt(listed.ID, 10))
		}
	}
	switch len(found) {
	case 0:
		return "", usage(fmt.Sprintf("no structure is called %q", target), "odea structure lists them; new, edit, validate and install write")
	case 1:
		return structuresPath + "/" + found[0], nil
	}
	return "", usage(fmt.Sprintf("several structures are called %q", target), "give its number instead: "+strings.Join(found, ", "))
}

func structureText(text *string, form string) (json.RawMessage, error) {
	if text == nil || strings.TrimSpace(*text) == "" {
		return nil, usage("the text of the structure is expected on standard input or in --file <path>", form)
	}
	raw := json.RawMessage(strings.TrimSpace(*text))
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		why := "the text is not one JSON object"
		var broken *json.SyntaxError
		if errors.As(err, &broken) {
			line := 1 + bytes.Count(raw[:min(int(broken.Offset), len(raw))], []byte("\n"))
			why += fmt.Sprintf(": line %d, %s", line, broken.Error())
		}
		return nil, usage(why, structureTextHelp)
	}
	return raw, nil
}

func (g *Operations) shownForShell(raw json.RawMessage) json.RawMessage {
	if !g.asciiJSON {
		return raw
	}
	shown := make(json.RawMessage, 0, len(raw))
	for _, char := range string(raw) {
		if char < 0x80 {
			shown = append(shown, byte(char))
			continue
		}
		for _, unit := range utf16.Encode([]rune{char}) {
			shown = fmt.Appendf(shown, `\u%04x`, unit)
		}
	}
	return shown
}
