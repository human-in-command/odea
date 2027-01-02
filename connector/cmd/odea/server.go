package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"odea/connector/internal/grammar"
	"odea/connector/internal/localserver"
)

type serverSubcommandSpec struct {
	Name   string
	Values []string
	Flags  []string
}

var serverSubcommands = []serverSubcommandSpec{
	{Name: "install", Values: []string{"port", "release-url", "version"}, Flags: []string{"no-service"}},
	{Name: "start"},
	{Name: "stop"},
	{Name: "status", Flags: []string{"json"}},
	{Name: "uninstall", Flags: []string{"purge"}},
	{Name: "run", Values: []string{"root"}},
}

const serverHelp = `odea server <install|start|stop|status|uninstall> [options]

Manages a local non-Docker Odea server and bundled PostgreSQL 17 instance
in ~/.odea-server (%USERPROFILE%\.odea-server on Windows), separate from
~/.odea and any installed connector.

Subcommands:
  install    [--port N] [--release-url URL] [--version TAG] [--no-service]
             Verify OS floor and port (default 127.0.0.1:7820), verify Ed25519
             signed manifests and archives, initialize PostgreSQL 17 with
             scram-sha-256 and a non-superuser role, register the user service
             (systemd --user, launchd, or Windows Task Scheduler), and start.
  start      Start the installed local Odea server and wait until ready.
  stop       Stop the local Odea server and PostgreSQL cleanly.
  status     [--json] Show installation, service, process, and health status.
  uninstall  [--purge] Stop and remove the user service and binaries.
             Preserves PostgreSQL data, attachments, and secrets unless
             --purge is passed.
  run        Internal service supervisor entrypoint started by the user service
             (not intended to be invoked manually, like odea connector).
`

func findServerSubcommandSpec(name string) (serverSubcommandSpec, bool) {
	for _, spec := range serverSubcommands {
		if spec.Name == name {
			return spec, true
		}
	}
	return serverSubcommandSpec{}, false
}

func runServer(argv []string, output io.Writer) int {
	return runServerWithManager(argv, output, func(rootDir string) localserver.Manager {
		return localserver.NewManager(localserver.Dependencies{RootDir: rootDir})
	})
}

func runServerWithManager(argv []string, output io.Writer, buildManager func(rootDir string) localserver.Manager) int {
	if len(argv) == 0 || helpRequested(argv[:1]) {
		_, _ = io.WriteString(output, serverHelp)
		return grammar.OK
	}
	action := argv[0]
	rest := argv[1:]
	if helpRequested(rest) {
		_, _ = io.WriteString(output, serverHelp)
		return grammar.OK
	}
	spec, ok := findServerSubcommandSpec(action)
	if !ok {
		_, _ = fmt.Fprintf(output, "usage: unknown server subcommand %q → odea server --help\n", action)
		return grammar.USAGE
	}
	values, flags, err := lineOptions(rest, spec.Values, spec.Flags)
	if err != nil {
		_, _ = fmt.Fprintf(output, "usage: %v → odea server --help\n", err)
		return grammar.USAGE
	}

	ctx := context.Background()
	switch action {
	case "install":
		return runServerInstall(ctx, buildManager(""), values, flags, output)
	case "start":
		if err := buildManager("").Start(ctx, output); err != nil {
			_, _ = fmt.Fprintf(output, "odea server start: %v\n", err)
			return grammar.REFUSAL
		}
		return grammar.OK
	case "stop":
		if err := buildManager("").Stop(ctx, output); err != nil {
			_, _ = fmt.Fprintf(output, "odea server stop: %v\n", err)
			return grammar.REFUSAL
		}
		return grammar.OK
	case "status":
		return runServerStatus(ctx, buildManager(""), flags["json"], output)
	case "uninstall":
		if err := buildManager("").Uninstall(ctx, localserver.UninstallOptions{Purge: flags["purge"], Output: output}); err != nil {
			_, _ = fmt.Fprintf(output, "odea server uninstall: %v\n", err)
			return grammar.REFUSAL
		}
		return grammar.OK
	case "run":
		if err := buildManager(values["root"]).Run(ctx); err != nil {
			_, _ = fmt.Fprintf(output, "odea server run: %v\n", err)
			return grammar.REFUSAL
		}
		return grammar.OK
	default:
		_, _ = fmt.Fprintf(output, "usage: unknown server subcommand %q → odea server --help\n", action)
		return grammar.USAGE
	}
}

func runServerInstall(ctx context.Context, mgr localserver.Manager, values map[string]string, flags map[string]bool, output io.Writer) int {
	port := localserver.DefaultPort
	if rawPort := values["port"]; rawPort != "" {
		parsed, err := strconv.Atoi(rawPort)
		if err != nil || parsed < 1 || parsed > 65535 {
			_, _ = fmt.Fprintf(output, "usage: invalid --port %q (expected 1..65535) → odea server --help\n", rawPort)
			return grammar.USAGE
		}
		port = parsed
	}
	err := mgr.Install(ctx, localserver.InstallOptions{
		Port:       port,
		ReleaseURL: values["release-url"],
		Version:    values["version"],
		NoService:  flags["no-service"],
		Output:     output,
	})
	if err != nil {
		_, _ = fmt.Fprintf(output, "odea server install: %v\n", err)
		return grammar.REFUSAL
	}
	return grammar.OK
}

func runServerStatus(ctx context.Context, mgr localserver.Manager, asJSON bool, output io.Writer) int {
	report := mgr.Status(ctx)
	if asJSON {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			_, _ = fmt.Fprintf(output, "odea server status: %v\n", err)
			return grammar.REFUSAL
		}
		_, _ = fmt.Fprintln(output, string(encoded))
	} else {
		_, _ = io.WriteString(output, localserver.FormatStatusReport(report))
	}
	if report.State != localserver.StateRunning {
		return grammar.UNREACHABLE
	}
	return grammar.OK
}
