package claude

import (
	"encoding/json"
	"os"
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

var _ contract.LoginReader = (*Claude)(nil)

type loginConfigFile struct {
	OAuthAccount *struct {
		OrganizationUUID string `json:"organizationUuid"`
		AccountUUID      string `json:"accountUuid"`
	} `json:"oauthAccount"`
}

type loginCredentialsFile struct {
	ClaudeAIOAuth *struct {
		AccessToken      string `json:"accessToken"`
		SubscriptionType string `json:"subscriptionType"`
	} `json:"claudeAiOauth"`
}

func (*Claude) LoginPaths() (string, string) { return Credentials, ConfigJSON }

func (*Claude) ReadLoginIdentity(configPath string) (contract.LoginIdentity, bool) {
	if configPath == "" {
		configPath = ConfigJSON
	}
	var file loginConfigFile
	raw, err := os.ReadFile(machine.Expand(configPath))
	if err != nil || json.Unmarshal(raw, &file) != nil || file.OAuthAccount == nil {
		return contract.LoginIdentity{}, false
	}
	return contract.LoginIdentity{
		Organization: file.OAuthAccount.OrganizationUUID,
		Account:      file.OAuthAccount.AccountUUID,
	}, true
}

func (*Claude) ReadStoredLogin(credentialsPath string) (contract.StoredLogin, bool) {
	if credentialsPath == "" {
		credentialsPath = Credentials
	}
	var file loginCredentialsFile
	raw, err := os.ReadFile(machine.Expand(credentialsPath))
	if err != nil || json.Unmarshal(raw, &file) != nil {
		return contract.StoredLogin{}, false
	}
	if file.ClaudeAIOAuth == nil {
		return contract.StoredLogin{}, true
	}
	return contract.StoredLogin{
		Token: contract.NewAccountSecret(file.ClaudeAIOAuth.AccessToken),
		Plan:  file.ClaudeAIOAuth.SubscriptionType,
	}, true
}

func (*Claude) LoginToRedoReason(credentialsPath string) string {
	if credentialsPath == "" {
		credentialsPath = Credentials
	}
	expanded := machine.Expand(credentialsPath)
	return LoginToRedo(expanded, filepath.Join(filepath.Dir(expanded), "daemon-auth-status.json"))
}
