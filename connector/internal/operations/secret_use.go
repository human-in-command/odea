package operations

import (
	"os/exec"
	"path/filepath"

	"odea/connector/internal/local"
)

const cwdKey = "_cwd"

type claimedSecret struct {
	ID     int64  `json:"id"`
	Secret string `json:"secret"`
}

func (g *Operations) secretUse(args A, _ *string) (Output, error) {
	program := args.String("program")
	toFile := args.String("to_file")
	if (program == "") == (toFile == "") {
		return Output{}, usage(
			"secret-use takes exactly one of --program or --to-file",
			"--program <path> hands the secret to a program; --to-file <path> writes it to a new file",
		)
	}
	if toFile != "" && len(args.List("arg")) > 0 {
		return Output{}, usage(
			"--arg only goes with --program: nothing was claimed or written",
			"remove --arg, or use --program <path> instead of --to-file",
		)
	}
	if toFile != "" {
		return g.secretUseFile(args, toFile)
	}
	return g.secretUseProgram(args, program)
}

func (g *Operations) claimSecret(args A) (claimedSecret, error) {
	path := "/api/v3/threads/" + args.String("thread") + "/secrets/" + args.String("secret") + "/claim"
	res, _, err := answered[claimedSecret](g, "POST", path, struct{}{})
	if err != nil {
		return claimedSecret{}, err
	}
	if res.Secret == "" {
		return claimedSecret{}, &local.LocalRefusal{
			Code:     "secret_empty",
			Why:      "Odea returned no value for this secret: nothing was written or started",
			WhatToDo: "ask the sender to entrust it again",
		}
	}
	return res, nil
}

func PrepareSecretUse(args A, current string) error {
	program := args.String("program")
	toFile := args.String("to_file")
	if program == "" && toFile == "" {
		return nil
	}
	if current == "" {
		return &local.LocalRefusal{
			Code:     "folder",
			Why:      "the current folder is unknown: the secret is not consumed",
			WhatToDo: "run the command from a folder you can read",
		}
	}
	if toFile != "" {
		args.SetString("to_file", AbsolutePath(toFile, current))
		return nil
	}
	resolved, err := resolveProgram(program, current)
	if err != nil {
		return err
	}
	args.SetString("program", resolved)
	return nil
}

func resolveProgram(program, current string) (string, error) {
	if filepath.Base(program) != program {
		return AbsolutePath(program, current), nil
	}
	found, err := exec.LookPath(program)
	if err != nil {
		return "", &local.LocalRefusal{
			Code:     "program",
			Why:      program + " is not a program of your PATH: nothing was claimed, the secret is still available",
			WhatToDo: "give its path, for example ./" + program,
		}
	}
	return filepath.Abs(found)
}
