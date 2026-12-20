package main

import (
	"bytes"
	"fmt"
	"os"

	"odea/server/internal/webcontract"
)

func syncOpenAPI(pkgDir, specPath string, check bool) error {
	pkg, err := webcontract.Load(pkgDir)
	if err != nil {
		return err
	}
	current, err := os.ReadFile(specPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", specPath, err)
	}
	updated, err := webcontract.RewriteOpenAPI(pkg, "/api/v3", current)
	if err != nil {
		return err
	}
	if !check {
		return os.WriteFile(specPath, updated, 0o644)
	}
	if !bytes.Equal(current, updated) {
		return fmt.Errorf("%s is out of date with the Go response types: run `cd server && go run ./cmd/odea-webcontract -openapi %s -write-openapi` and commit the result", specPath, specPath)
	}
	return nil
}
