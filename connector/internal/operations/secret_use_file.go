package operations

import (
	"errors"
	"fmt"
	"io"
	"os"

	"odea/connector/internal/local"
)

func (g *Operations) secretUseFile(args A, path string) (Output, error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return Output{}, &local.LocalRefusal{
			Code:     "exists",
			Why:      path + " already exists: nothing was claimed, the secret is still available",
			WhatToDo: "choose a new file with --to-file",
		}
	}
	if err != nil {
		return Output{}, &local.LocalRefusal{
			Code:     "write",
			Why:      "cannot create " + path + " (" + errText(err) + "): nothing was claimed, the secret is still available",
			WhatToDo: "choose another path with --to-file",
		}
	}
	secret, err := g.claimSecret(args)
	if err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return Output{}, err
	}
	_, writeErr := io.WriteString(file, secret.Secret)
	closeErr := file.Close()
	if failure := errors.Join(writeErr, closeErr); failure != nil {
		_ = os.Remove(path)
		return Output{}, &local.LocalRefusal{
			Code:     "write",
			Why:      "the secret was claimed but could not be written (" + errText(failure) + "): it is consumed and was not kept",
			WhatToDo: "ask the sender to entrust it again",
		}
	}
	return Output{Text: fmt.Sprintf("ok secret #%d written to %s (readable by you only) · consumed, one-time", secret.ID, path)}, nil
}
