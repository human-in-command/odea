package main

// `odea connector`: the machine's service (formerly `odea-connector`),
// and `odea state --detect`: what it detects, read only, without Odea.
//
// What a command prints, and what the socket answers to another command
// (`odea update`, the deployment), is in English. The service's own log
// lines (`log`) are the daemon's journal: out of this scope, they stay.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/machine"
	"odea/connector/internal/reaper"
	"odea/connector/internal/sessionsecrets"
	"odea/connector/internal/state"
	"odea/connector/internal/version"
)

// lockPaths returns the single-instance lock path.
func lockPaths(ch state.Paths) []string {
	if ch.State != "" {
		if err := os.MkdirAll(ch.State, 0o700); err == nil {
			return []string{ch.Lock}
		}
	}
	return nil
}

// confPath: `--config`, otherwise ODEA_MACHINE_CONFIG, otherwise ~/.odea/config.json.
func confPath(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if v := config.Read().MachineConfig; v != "" {
		return v
	}
	if c, err := state.Here(); err == nil {
		return c.Config
	}
	return ""
}

// tokenPath: `token_file` of the configuration, otherwise
// ODEA_TOKEN_FILE, otherwise ~/.odea/token (with fallback to legacy ~/.odea/jeton).
func tokenPath(conf *config.MachineConfig) string {
	if conf.TokenFile != "" {
		return conf.TokenFile
	}
	if v := config.Read().TokenFile; v != "" {
		return v
	}
	if c, err := state.Here(); err == nil {
		return c.ExistingToken()
	}
	return ""
}

// serviceAddress: the socket of the Go service, ODEA_SOCKET otherwise
// ~/.odea/run/odea.sock.
func serviceAddress() string {
	if v := config.Read().Socket; v != "" {
		return v
	}
	c, err := state.Here()
	if err != nil {
		return ""
	}
	return c.Socket
}

type connectorOptions struct {
	config                    string
	detect, measureLocal, one bool
	withAgora                 bool
	unknownOne                string
}

func readOptions(argv []string) connectorOptions {
	var o connectorOptions
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "--detect":
			o.detect = true
		case a == "--measure-local":
			o.measureLocal = true
		case a == "--once":
			o.one = true
		case a == "--with-agora":
			o.withAgora = true
		case a == "--config" && i+1 < len(argv):
			o.config = argv[i+1]
			i++
		case strings.HasPrefix(a, "--config="):
			o.config = strings.TrimPrefix(a, "--config=")
		default:
			if o.unknownOne == "" {
				o.unknownOne = a
			}
		}
	}
	return o
}

func writeDetectJSON(output io.Writer, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", " ")
	enc.SetEscapeHTML(false)
	if enc.Encode(v) == nil {
		_, _ = output.Write(buf.Bytes())
	}
}

// runStateDetect: `odea state --detect [--measure-local]`, read only,
// without Odea: the JSON of `odea connector --detect`.
func runStateDetect(m contract.Machine, o connectorOptions, output io.Writer) int {
	conf, err := connector.ReadConf(confPath(o.config))
	if err != nil {
		conf = &config.MachineConfig{}
	}
	journal := func(m string) {
		_, _ = fmt.Fprintln(os.Stderr, "odea-connector: "+m)
	}
	if o.withAgora {
		raw, err := os.ReadFile(machine.Expand(tokenPath(conf)))
		if err != nil || strings.TrimSpace(string(raw)) == "" {
			fmt.Fprintln(output, "refusal token: no readable machine token → enroll the machine")
			return grammar.REFUSAL
		}
		c := connector.New(conf, strings.TrimSpace(string(raw)), m, journal)
		c.ScopeList = machine.ListScopes
		d, err := connector.DetectionWithAgora(c)
		if err != nil {
			_, _ = fmt.Fprintf(output, "refusal odea: %v\n", err)
			return grammar.UNREACHABLE
		}
		writeDetectJSON(output, d)
		return 0
	}
	c := connector.New(conf, "", m, journal)
	c.ScopeList = machine.ListScopes
	det := connector.LocalDetection(c)
	var d any = det
	if o.measureLocal {
		d = det.Sessions
	}
	writeDetectJSON(output, d)
	return 0
}

// runConnector: the service (the `main()` of odea-connector). Split by
// responsibility (it was a single function of 169 lines): primeConnector
// (configuration, token, lock, detection), runOnce (`--once`)
// and startConnectorService (the socket and the background loops).
func runConnector(m contract.Machine, argv []string, output io.Writer) int {
	o := readOptions(argv)
	if o.unknownOne != "" {
		_, _ = fmt.Fprintf(output, "usage: odea connector [--config <file>] [--once] [--detect] [--measure-local] (got %s)\n", o.unknownOne)
		return grammar.USAGE
	}
	if o.detect || o.measureLocal {
		return runStateDetect(m, o, output)
	}
	// Reap any children inherited across an exec restart.
	heirs := reaper.Collect()
	c, conf, locks, ch, log, code, ok, errConf := primeConnector(m, o)
	if !ok {
		return code
	}
	heirs.Reap(log)
	if o.one {
		return runOnce(c, log)
	}
	return startConnectorService(c, conf, locks, ch, errConf, log)
}

// primeConnector prepares config, token, lock and initial detection.
func primeConnector(m contract.Machine, o connectorOptions) (c *connector.Connector, conf *config.MachineConfig, locks []contract.Lock, ch state.Paths, log func(string), code int, ok bool, errConf error) {
	log = func(msg string) {
		_, _ = fmt.Fprintln(os.Stderr, time.Now().Format("2006-01-02T15:04:05")+" odea-connector: "+msg)
	}
	path := confPath(o.config)
	var err error
	conf, err = connector.ReadConf(path)
	if err != nil {
		log(fmt.Sprintf("unreadable configuration (%s): %T", path, err))
		return nil, nil, nil, state.Paths{}, log, grammar.USAGE, false, nil
	}
	raw, err := os.ReadFile(machine.Expand(tokenPath(conf)))
	token := ""
	if err == nil {
		token = strings.TrimSpace(string(raw))
	}
	if token == "" {
		log("no machine token (token_file): enroll the machine (odea install, or odea enroll)")
		return nil, nil, nil, state.Paths{}, log, grammar.USAGE, false, nil
	}
	// Repair tool binaries that moved (e.g. nvm) before reading tool configs.
	reparerBinaires(m, path, conf, log)
	c = connector.New(conf, token, m, log)
	c.ScopeList = machine.ListScopes
	if c.URL == "" {
		log("missing Odea address: set \"url\" in ~/.odea/config.json or ODEA_URL")
		return nil, nil, nil, state.Paths{}, log, grammar.USAGE, false, nil
	}
	c.TokenPath = tokenPath(conf)
	c.ConfigFile = path
	ch, _ = state.Here()
	if ch.State != "" {
		c.StarterState = filepath.Join(ch.State, "starter.json")
	}
	if ch.Secrets != "" {
		c.Secrets = sessionsecrets.Open(sessionsecrets.Config{Path: ch.Secrets})
	}
	c.HooksOnConfirm = installedBinary(ch)
	for _, path := range lockPaths(ch) {
		lock, err := c.Machine.Lock(path)
		switch {
		case contract.IsNotSupported(err):
			log(fmt.Sprintf("no single-instance lock: %v", err))
		case err != nil:
			log(fmt.Sprintf("single-instance lock failed (%v): stopping", err))
			return nil, nil, nil, state.Paths{}, log, grammar.USAGE, false, nil
		case lock == nil:
			if v := takeOver(c.Machine, path, ch, !o.one, log); v != nil {
				locks = append(locks, v)
				continue
			}
			return nil, nil, nil, state.Paths{}, log, grammar.USAGE, false, nil
		default:
			locks = append(locks, lock)
		}
	}
	// The startup guard (Windows) counts AFTER the lock.
	afterLock(c.Machine, ch, locks, !o.one, log)
	if ch.State != "" {
		c.SetActionsFile(filepath.Join(ch.State, "unfinished_actions.json"))
	}
	updateGuard(c.Machine, ch, log)
	for _, l := range connector.IgnoredSettings(conf) {
		log("local configuration: " + l)
	}
	_, errConf = c.ReadConfig()
	if errConf != nil {
		log(fmt.Sprintf("owner choices unreadable for now (%v): everything remains to be confirmed", errConf))
	}
	c.MaybeRefreshCatalog()
	c.Detect()
	if errConf == nil {
		reparerHooks(c, ch, log)
		c.PurgeSessionSecrets()
	}
	var tools []string
	for _, n := range c.ServedTools() {
		tools = append(tools, n+" ("+c.ToolState(n)+")")
	}
	o2 := "none"
	if len(tools) > 0 {
		o2 = strings.Join(tools, ", ")
	}
	my := "disabled"
	if c.Metrics != nil {
		my = fmt.Sprintf("every %.0f s", *c.Metrics)
	}
	log(fmt.Sprintf("ready (v%s, bundle %s): machine %s; tools %s; session metrics %s; accounts every %.0f s -> %s",
		version.Version, c.Fingerprint, c.Machine.Name(), o2, my, c.QuotasS, c.URL))
	return c, conf, locks, ch, log, grammar.OK, true, errConf
}

// runOnce: `odea connector --once`.
func runOnce(c *connector.Connector, log func(string)) int {
	err := func() error {
		c.MaybeRefreshCatalog()
		c.Reread(true)
		if err := c.Declare(); err != nil {
			return err
		}
		if c.Metrics != nil {
			s, err := c.ReadSessions()
			if err != nil {
				return err
			}
			if err := c.SessionsRound(s, connector.Sent{}); err != nil {
				return err
			}
		}
		return c.PushAccounts()
	}()
	if err != nil {
		log(fmt.Sprintf("Odea: %v", err))
		return grammar.REFUSAL
	}
	log("once: done")
	return grammar.OK
}
