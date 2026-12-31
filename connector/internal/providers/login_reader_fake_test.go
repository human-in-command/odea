package providers

import (
	"encoding/json"
	"os"
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

type fakeLoginReader struct {
	redo func(credentialsPath string) string
}

func (fakeLoginReader) Providers() []string { return []string{"anthropic"} }

func (fakeLoginReader) LoginPaths() (string, string) {
	home := machine.PersonalFolder()
	return filepath.Join(home, ".claude", ".credentials.json"), filepath.Join(home, ".claude.json")
}

func (fakeLoginReader) ReadLoginIdentity(path string) (contract.LoginIdentity, bool) {
	var file struct {
		OAuthAccount struct{ OrganizationUUID, AccountUUID string } `json:"oauthAccount"`
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &file) != nil {
		return contract.LoginIdentity{}, false
	}
	return contract.LoginIdentity{Organization: file.OAuthAccount.OrganizationUUID, Account: file.OAuthAccount.AccountUUID}, true
}

func (fakeLoginReader) ReadStoredLogin(path string) (contract.StoredLogin, bool) {
	var file struct {
		ClaudeAIOAuth struct{ AccessToken, SubscriptionType string } `json:"claudeAiOauth"`
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &file) != nil {
		return contract.StoredLogin{}, false
	}
	return contract.StoredLogin{
		Token: contract.NewAccountSecret(file.ClaudeAIOAuth.AccessToken), Plan: file.ClaudeAIOAuth.SubscriptionType,
	}, true
}

func (f fakeLoginReader) LoginToRedoReason(path string) string {
	if f.redo == nil {
		return ""
	}
	return f.redo(path)
}
