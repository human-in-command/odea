package cursor

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

var _ contract.CLIAccountReader = (*Agent)(nil)

// authPathFor: cursor-agent 2026.10.01; only the Linux path is measured.
func authPathFor(goos, home, xdg, appdata string) string {
	switch goos {
	case "windows":
		if appdata == "" {
			appdata = strings.TrimRight(home, `\/`) + `\AppData\Roaming`
		}
		return strings.TrimRight(appdata, `\/`) + `\Cursor\auth.json`
	case "darwin":
		return filepath.Join(home, ".cursor", "auth.json")
	default:
		if xdg == "" {
			xdg = filepath.Join(home, ".config")
		}
		return filepath.Join(xdg, "cursor", "auth.json")
	}
}

func authPath() string {
	return authPathFor(runtime.GOOS, machine.PersonalFolder(),
		os.Getenv("XDG_CONFIG_HOME"), os.Getenv("APPDATA"))
}

type authFile struct {
	AccessToken string `json:"accessToken"`
}

func readToken(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("cursor-agent authentication missing or unreadable")
	}
	var file authFile
	if json.Unmarshal(raw, &file) != nil {
		return "", errors.New("cursor-agent authentication unreadable")
	}
	if strings.TrimSpace(file.AccessToken) == "" {
		return "", ErrNotLoggedIn
	}
	return file.AccessToken, nil
}

func (*Agent) Providers() []string { return []string{"cursor"} }

func (*Agent) ReadCLIToken(credentialsPath string) (contract.AccountSecret, error) {
	if credentialsPath == "" {
		credentialsPath = authPath()
	}
	token, err := readToken(credentialsPath)
	return contract.NewAccountSecret(token), err
}

func (*Agent) ReadCLIAccount(binary string) (contract.CLIAccount, error) {
	var conf *config.ToolConfig
	if binary != "" {
		conf = &config.ToolConfig{Binary: binary}
	}
	found := AccountBinary(conf)
	if found == "" {
		return contract.CLIAccount{}, contract.ErrCLIMissing
	}
	account, err := Probe(found)
	switch {
	case errors.Is(err, ErrNotLoggedIn):
		return contract.CLIAccount{}, contract.ErrCLINotSignedIn
	case err != nil || account == nil:
		return contract.CLIAccount{}, err
	}
	return contract.CLIAccount{
		Label: account.Label(), Key: account.Key(), Subscription: account.Subscription,
		CredentialsPath: authPath(),
	}, nil
}
