// `odea installer` is an idempotent pass. An already installed machine gets a repair pass
// without a page: its choices are in Odea.
package installation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/connector/internal/tools"
	"odea/connector/internal/version"
)

// `Computer` is the machine, injected at the assembly point (cmd/odea); `Machine` is the name
// given by --machine. The two are different things.
type Options struct {
	URL, Code, Machine, Account string
	Text, Yes, Review           bool
	Input                       io.Reader
	Output                      io.Writer
	Computer                    contract.Machine
}

const (
	OK          = 0
	Refusal     = 1
	Usage       = 2
	Unreachable = 3
)

const ServiceWait = 15 * time.Second

func theTools(m contract.Machine) []contract.Tool { return tools.All(m, nil, nil) }

type installation struct {
	o              Options
	c              state.Paths
	url            string
	token          string
	name           string
	publicationKey string
	choices        connector.Choices
	legacy         *LegacyEnv
}

// Revoking an old token goes through that token itself (POST /api/v3/connector/revoke).
func (in *installation) legacyEnv() *LegacyEnv {
	env := &LegacyEnv{Home: home(), CurrentToken: in.token, CurrentMachine: in.name,
		Process: linuxProcesses, CommandOf: linuxCommand, Kill: killProcess, Systemctl: userSystemctl,
		Identifier: func(token string) (string, TokenState) {
			cfg, err := Configuration(in.url, token)
			switch {
			case err == nil:
				return cfg.Machine, TokenValid
			case TokenRefused(err):
				return "", TokenRejected
			}
			return "", TokenUnverifiable
		},
		Revoke: func(token string) error {
			_, err := api.New(in.url, token).Raw("POST", "/api/v3/connector/revoke",
				struct {
					Reason string `json:"reason"`
				}{Reason: "legacy installation removed by odea install"}, "")
			return err
		}}
	for _, o := range theTools(in.o.Computer) {
		if h, ok := o.(contract.OldHooksCleaner); ok {
			env.Hooks = append(env.Hooks, NamedHooks{Name: o.ShortName(), Hooks: h})
		}
	}
	env.Skills = toolSkills(theTools(in.o.Computer))
	env.Skills = append(env.Skills, LegacySkills(env.Home)...)
	return env
}

func (in *installation) say(format string, args ...any) {
	fmt.Fprintf(in.o.Output, format+"\n", args...)
}

func Install(o Options) int {
	if o.Output == nil {
		o.Output = os.Stdout
	}
	if o.Input == nil {
		o.Input = os.Stdin
	}
	c, err := state.Here()
	if err != nil {
		_, _ = fmt.Fprintf(o.Output, "odea install: home directory not found (%v)\n", err)
		return Refusal
	}
	if err := c.CheckSocket(o.Computer.Name()); err != nil {
		_, _ = fmt.Fprintf(o.Output, "odea install: %v (%s): machine not supported under this directory\n", err, c.Socket)
		return Refusal
	}
	if o.Code != "" {
		code, err := CleanCode(o.Code)
		if err != nil {
			_, _ = fmt.Fprintf(o.Output, "odea install: %v\n", err)
			return Usage
		}
		o.Code = code
	}
	in := &installation{o: o, c: c}
	in.url = in.address()
	if in.url == "" {
		in.say("odea install: missing Odea URL (--url https://odea.example.com, ODEA_URL, or ~/.odea/config.json)")
		return Usage
	}
	in.say("Odea — installing this machine (%s, %s)", version.Text(), in.url)

	token, cfg, err := in.findToken()
	if err != nil {
		in.say("odea install: %v", err)
		return Unreachable
	}
	in.token = token
	if cfg != nil {
		in.name = cfg.Machine
		in.choices = connector.ReadChoices(cfg.ConnectorConfigResponse)
		if key := strings.TrimSpace(cfg.PublicationKey); key != "" {
			in.publicationKey = key
		}
	}

	if in.token != "" && !o.Review && machine.IsRegularFile(c.Config) {
		return in.repair()
	}
	if in.name == "" {
		in.name = o.Machine
		if in.name == "" {
			in.name = DefaultName()
		}
	}
	if in.token == "" && !ValidMachineName(in.name) {
		in.say("odea install: invalid machine name %q (%s; use --machine to specify)", in.name, NameRule)
		return Usage
	}
	in.say("Detecting…")
	in.legacy = in.legacyEnv()
	d := Detect(Context{Conf: in.localConf(), MachineName: in.name, Enrolled: in.token != "", Choices: in.choices,
		LegacyInstall: in.legacy}, o.Computer)
	if in.token == "" && o.Code != "" {
		d.verify = func(name string) *NameCheck { return CheckName(in.url, in.o.Code, name) }
		d.Verification = d.verify(in.name)
	}

	av := &Progress{Output: o.Output}
	switch {
	case o.Yes:
		in.say("%s", List(d, DefaultDecisions(d)))
		in.apply(d, DefaultDecisions(d), av)
	case o.Text || !Display(o.Computer):
		k, ok := keyboard(o.Input)
		if !ok {
			return in.refuseOutsideTerminal(d, DefaultDecisions(d), func() {
				dc := DefaultDecisions(d)
				if in.token != "" {
					in.verify(dc.RetainedTools(d), av)
				}
				in.reportInstructions(dc.RetainedTools(d), func(r string) bool { return retainedRoot(d, dc, r) }, av)
			})
		}
		dc, ok := in.text(d, k)
		if !ok {
			in.say("Nothing was changed.")
			return Refusal
		}
		in.apply(d, dc, av)
	default:
		return in.page(d, av)
	}
	return av.View().Code
}

func silent(string) {}

func (in *installation) address() string {
	if in.o.URL != "" {
		return strings.TrimRight(in.o.URL, "/")
	}
	if conf, err := readConf(in.c.Config); err == nil {
		if u := strings.TrimSpace(conf.URL); u != "" {
			return strings.TrimRight(u, "/")
		}
	}
	if u := config.Read().URL; u != "" {
		return strings.TrimRight(u, "/")
	}
	return DefaultURL
}

func (in *installation) account() string {
	if in.o.Account != "" {
		return in.o.Account
	}
	return TokenAccount(in.url, ReadToken(in.c.ExistingToken()))
}

func (in *installation) findToken() (string, *ConfigView, error) {
	tokPath := in.c.ExistingToken()
	j := ReadToken(tokPath)
	if j == "" {
		return "", nil, nil
	}
	cfg, err := Configuration(in.url, j)
	if err == nil {
		return j, cfg, nil
	}
	if TokenRefused(err) {
		in.say("  token from %s refused by Odea: ignored", tokPath)
		return "", nil, nil
	}
	var inj *api.Unreachable
	if errors.As(err, &inj) {
		return "", nil, fmt.Errorf("odea unreachable at %s (%w)", in.url, err)
	}
	return "", nil, err
}

func (in *installation) localConf() *config.MachineConfig {
	if machine.IsRegularFile(in.c.Config) {
		if conf, err := readConf(in.c.Config); err == nil {
			return conf
		}
	}
	return &config.MachineConfig{}
}
