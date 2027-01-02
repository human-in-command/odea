package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"odea/server/internal/adapters/connectorpub"
)

const publishConnectorCommand = "publish-connector"

const (
	publishConnectorDone      = 0
	publishConnectorFailed    = 1
	publishConnectorBadConfig = 2
)

func runPublishConnector(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printPublishConnectorUsage(stderr)
		return publishConnectorBadConfig
	}
	switch args[0] {
	case "create-key":
		return runPublishCreateKey(args[1:], stdout, stderr)
	case "public-key":
		return runPublishPublicKey(args[1:], stdout, stderr)
	case "publish":
		return runPublishVersion(args[1:], getenv, stdout, stderr)
	case "verify":
		return runPublishVerify(args[1:], getenv, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "unknown publish-connector action %q\n", args[0])
		printPublishConnectorUsage(stderr)
		return publishConnectorBadConfig
	}
}

func printPublishConnectorUsage(stderr io.Writer) {
	_, _ = fmt.Fprintln(stderr, "usage: odea-server publish-connector <create-key|public-key|publish|verify> [flags]")
}

func runPublishCreateKey(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("odea-server publish-connector create-key", flag.ContinueOnError)
	flags.SetOutput(stderr)
	keyPath := flags.String("key", "", "path of the Ed25519 PKCS#8 PEM private key to create")
	if err := flags.Parse(args); err != nil {
		return publishConnectorBadConfig
	}
	if strings.TrimSpace(*keyPath) == "" || flags.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, "usage: odea-server publish-connector create-key --key <path>")
		return publishConnectorBadConfig
	}
	info, err := connectorpub.CreateKey(*keyPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "publish-connector:", err)
		return publishConnectorFailed
	}
	_, _ = fmt.Fprintf(stdout, "key created: %s\npublic key: %s\nkey id: %s\n", *keyPath, info.PublicKeyBase64, info.KeyID)
	return publishConnectorDone
}

func runPublishPublicKey(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("odea-server publish-connector public-key", flag.ContinueOnError)
	flags.SetOutput(stderr)
	keyPath := flags.String("key", "", "path of the Ed25519 PKCS#8 PEM private key")
	if err := flags.Parse(args); err != nil {
		return publishConnectorBadConfig
	}
	if strings.TrimSpace(*keyPath) == "" || flags.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, "usage: odea-server publish-connector public-key --key <path>")
		return publishConnectorBadConfig
	}
	info, err := connectorpub.PublicKeyFromFile(*keyPath)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "publish-connector:", err)
		return publishConnectorFailed
	}
	_, _ = fmt.Fprintf(stdout, "public key: %s\nkey id: %s\n", info.PublicKeyBase64, info.KeyID)
	return publishConnectorDone
}

func extractLeadingVersion(args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return "", args
}

func runPublishVersion(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	leadingVersion, rest := extractLeadingVersion(args)
	flags := flag.NewFlagSet("odea-server publish-connector publish", flag.ContinueOnError)
	flags.SetOutput(stderr)
	keyPath := flags.String("key", "", "path of the Ed25519 PKCS#8 PEM private key")
	destDir := flags.String("dest", strings.TrimSpace(getenv("ODEA_BINARIES_DIR")), "published binaries directory (defaults to ODEA_BINARIES_DIR)")
	fromDir := flags.String("from-dir", "", "directory containing built connector binaries")
	machinesRaw := flags.String("machines", "", "optional comma-separated machine allowlist")
	notCurrent := flags.Bool("not-current", false, "store version without updating served manifeste.json")
	partial := flags.Bool("partial", false, "allow publishing fewer targets than the currently served version")
	if err := flags.Parse(rest); err != nil {
		return publishConnectorBadConfig
	}
	version := leadingVersion
	if version == "" && flags.NArg() == 1 {
		version = flags.Arg(0)
	} else if (version != "" && flags.NArg() > 0) || flags.NArg() > 1 {
		version = ""
	}
	if strings.TrimSpace(version) == "" || strings.TrimSpace(*keyPath) == "" || strings.TrimSpace(*destDir) == "" || strings.TrimSpace(*fromDir) == "" {
		_, _ = fmt.Fprintln(stderr, "usage: odea-server publish-connector publish <version> --key <path> --dest <dir> --from-dir <dir> [--machines a,b] [--not-current] [--partial]")
		return publishConnectorBadConfig
	}

	var machines []string
	if strings.TrimSpace(*machinesRaw) != "" {
		machines = strings.Split(*machinesRaw, ",")
	}
	manifest, err := connectorpub.Publish(connectorpub.PublishOptions{
		Version:    version,
		KeyPath:    *keyPath,
		DestDir:    *destDir,
		FromDir:    *fromDir,
		Machines:   machines,
		NotCurrent: *notCurrent,
		Partial:    *partial,
	})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "publish-connector:", err)
		return publishConnectorFailed
	}
	_, _ = fmt.Fprintf(stdout, "published: %s (%d target(s), key %s)\n", manifest.Version, len(manifest.Targets), manifest.KeyID)
	return publishConnectorDone
}

func runPublishVerify(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	leadingVersion, rest := extractLeadingVersion(args)
	flags := flag.NewFlagSet("odea-server publish-connector verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	keyPath := flags.String("key", "", "path of the Ed25519 PKCS#8 PEM private key")
	publicKey := flags.String("public-key", "", "base64-encoded raw 32-byte Ed25519 public key")
	destDir := flags.String("dest", strings.TrimSpace(getenv("ODEA_BINARIES_DIR")), "published binaries directory (defaults to ODEA_BINARIES_DIR)")
	if err := flags.Parse(rest); err != nil {
		return publishConnectorBadConfig
	}
	version := leadingVersion
	if version == "" && flags.NArg() == 1 {
		version = flags.Arg(0)
	} else if (version != "" && flags.NArg() > 0) || flags.NArg() > 1 {
		version = ""
	}
	if strings.TrimSpace(version) == "" || strings.TrimSpace(*destDir) == "" || (strings.TrimSpace(*keyPath) == "" && strings.TrimSpace(*publicKey) == "") {
		_, _ = fmt.Fprintln(stderr, "usage: odea-server publish-connector verify <version> --dest <dir> (--key <path> | --public-key <b64>)")
		return publishConnectorBadConfig
	}
	if err := connectorpub.Verify(*destDir, version, *keyPath, *publicKey); err != nil {
		_, _ = fmt.Fprintln(stderr, "publish-connector:", err)
		return publishConnectorFailed
	}
	_, _ = fmt.Fprintf(stdout, "verified: %s\n", version)
	return publishConnectorDone
}
