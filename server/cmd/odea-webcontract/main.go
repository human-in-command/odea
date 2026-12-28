// Command odea-webcontract writes the TypeScript types of the web screens from
// the Go response types of the HTTP API, or checks that the committed file is
// up to date (-check, run by CI). With -openapi it checks (or with -write-openapi
// rewrites) the 2xx response schemas and missing routes of the OpenAPI file
// from the Go routes and response types.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	"odea/server/internal/webcontract"
)

func main() {
	pkgDir := flag.String("pkg", "internal/adapters/httpapi", "directory of the package that registers the routes")
	out := flag.String("out", "../tests/front/types/api.generated.d.ts", "generated TypeScript file")
	limits := flag.String("limits", "../web/js/core/limits-pure.ts", "generated limits module of the web screens")
	check := flag.Bool("check", false, "fail when the file differs from what the Go types produce, without writing")
	openapi := flag.String("openapi", "", "OpenAPI file: check 2xx response schemas and routes against the Go code, or rewrite with -write-openapi")
	writeOpenAPI := flag.Bool("write-openapi", false, "rewrite the OpenAPI file's 2xx response schemas and missing routes from Go types (with -openapi)")
	flag.Parse()
	if *openapi != "" {
		if err := syncOpenAPI(*pkgDir, *openapi, !*writeOpenAPI); err != nil {
			fmt.Fprintln(os.Stderr, "odea-webcontract:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(*pkgDir, *out, *limits, *check); err != nil {
		fmt.Fprintln(os.Stderr, "odea-webcontract:", err)
		os.Exit(1)
	}
}

func run(pkgDir, out, limitsOut string, check bool) error {
	pkg, err := webcontract.Load(pkgDir)
	if err != nil {
		return err
	}
	text, err := webcontract.Generate(pkg, "/api/v3")
	if err != nil {
		return err
	}
	limits, err := webcontract.GenerateLimits(pkg)
	if err != nil {
		return err
	}
	if !check {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			return err
		}
		return os.WriteFile(limitsOut, []byte(limits), 0o644)
	}
	if err := checkFile(out, text, "the Go response types"); err != nil {
		return err
	}
	return checkFile(limitsOut, limits, "the shared limits of shared/apiv3")
}

func checkFile(path, want, source string) error {
	current, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if !bytes.Equal(current, []byte(want)) {
		return fmt.Errorf("%s is out of date with %s: run `cd server && go run ./cmd/odea-webcontract` and commit the result", path, source)
	}
	return nil
}
