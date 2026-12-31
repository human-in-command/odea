package zcode

// The 0.17.0 vault holds an OAuth access_token; the engine wants a project token
// exchanged from it (four calls, never the access_token itself), kept in memory only.
// No OAuth reconnection (V1): a stale token fails until the ZCode app renews it.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/zcodevault"
)

const (
	zaiOrigin      = "https://api.z.ai"
	projectKeyName = "zcode-api-key"
	// The engine renews 120 s before expiry; the cache hands the token out only up to
	// that margin.
	tokenMargin = 120 * time.Second
	// Per HTTP call; the engine grants 180 s to the whole callback.
	exchangeTimeout = 20 * time.Second
)

// Sent as clientVersion on call 4 (informational for the server). May be aligned
// with the detected CLI version.
var exchangeClientVersion = "0.17.0"

// Memorized to skip calls 2 and 3 on each turn. In memory only, like the engine's
// own project-key-location cache.
type projectLocation struct{ Organization, Project, APIKey string }

type projectToken struct {
	Token    string
	ApiKeyId string
	Finish   time.Time
}

// In memory only: the project token is never written to disk nor logged.
var accountCache struct {
	mu    sync.Mutex
	token projectToken
	loc   projectLocation
}

var (
	errAuthRefused = errors.New("authentication refused by API")
	errRefusalCode = errors.New("refusal code")
)

// sha256 hex, the form the engine sends as rejectedProjectTokenFingerprint.
func tokenFingerprint(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// sha256 hex of JSON([providerId, accountType, identity, access_token]), as the
// engine's JSON.stringify writes it: compact, without HTML escaping.
func accountScope(pid, accountType, identity, access string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.Encode([]string{pid, accountType, identity, access})
	sum := sha256.Sum256(bytes.TrimRight(buf.Bytes(), "\n"))
	return hex.EncodeToString(sum[:])
}

// The desktop app stores a loginToken in the vault, the CLI a raw token.
// So A is tried first; on refusal (401/403 or refusal code), login then A again.
// No response body goes up in an error: the token lives there.
func exchangeProjectToken(origin, access, rejection string) (projectToken, error) {
	accountCache.mu.Lock()
	defer accountCache.mu.Unlock()
	now := time.Now()
	if accountCache.token.Token != "" && now.Before(accountCache.token.Finish) &&
		(rejection == "" || rejection != tokenFingerprint(accountCache.token.Token)) {
		return accountCache.token, nil
	}
	login := access
	loc, err := locateProject(origin, login)
	if errors.Is(err, errAuthRefused) {
		login, err = zaiLogin(origin, access)
		if err != nil {
			return projectToken{}, err
		}
		loc, err = locateProject(origin, login)
	}
	if err != nil {
		return projectToken{}, err
	}
	if accountCache.loc.APIKey == "" {
		key, err := projectAPIKey(origin, login, loc)
		if err != nil {
			return projectToken{}, err
		}
		accountCache.loc.Organization, accountCache.loc.Project, accountCache.loc.APIKey =
			loc.Organization, loc.Project, key
		loc.APIKey = key
	}
	jp, err := projectAccessToken(origin, login, accountCache.loc)
	if err != nil {
		return projectToken{}, err
	}
	jp.ApiKeyId = accountCache.loc.APIKey
	accountCache.token = jp
	clearZaiRefusal() // a successful exchange disproves an outage
	return jp, nil
}

// The loginToken is data.access_token in the envelope (measured; not `token`).
func zaiLogin(origin, access string) (string, error) {
	status, raw, err := api.Request("POST", origin+"/api/auth/z/login",
		jsonBody(map[string]string{"token": access}),
		map[string]string{"Content-Type": "application/json"}, exchangeTimeout, nil)
	if err != nil {
		return "", errors.New("project_token_login_failed (API unreachable)")
	}
	if status == 401 || status == 403 {
		noteZaiRefusal(access)
		return "", tokenRefusal(fmt.Sprintf("project_token_login_failed (HTTP %d)", status))
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("project_token_login_failed (HTTP %d)", status)
	}
	var resp struct {
		Code json.RawMessage `json:"code"`
		Data struct {
			AccessToken    string `json:"access_token"`
			AccessTokenCam string `json:"accessToken"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return "", errors.New("project_token_login_failed (unreadable response)")
	}
	if !acceptedCode(resp.Code) {
		noteZaiRefusal(access)
		return "", tokenRefusal(fmt.Sprintf("project_token_login_failed (refusal code %s)", envelopeDetail(raw)))
	}
	if login := strings.TrimSpace(resp.Data.AccessToken); login != "" {
		return login, nil
	}
	if login := strings.TrimSpace(resp.Data.AccessTokenCam); login != "" {
		return login, nil
	}
	return "", errors.New("project_token_login_failed (missing loginToken)")
}

func acceptedCode(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return true
	}
	var number float64
	if err := json.Unmarshal(raw, &number); err == nil {
		return number == 0 || number == 200
	}
	code := strings.Trim(string(raw), `"`)
	return code == "0" || code == "200"
}

// Logs the code and msg of a refusal, never data: the token lives there.
func envelopeDetail(raw []byte) string {
	var resp struct {
		Code json.RawMessage `json:"code"`
		Msg  string          `json:"msg"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return "unreadable response"
	}
	detail := strings.TrimSpace(string(resp.Code))
	if detail == "" {
		detail = "no code"
	}
	if m := contract.Truncate(strings.TrimSpace(resp.Msg), 120); m != "" {
		detail += " : " + m
	}
	return detail
}

// Org and project: the engine's default ones, else the first listed. The loginToken
// goes WITHOUT Bearer here only (measured). An auth refusal returns errAuthRefused,
// the signal of the CLI-vault fallback.
func locateProject(origin, login string) (projectLocation, error) {
	status, raw, err := api.Request("GET", origin+"/api/biz/customer/getCustomerInfo", nil,
		map[string]string{"Authorization": login, "Content-Type": "application/json"},
		exchangeTimeout, nil)
	if err != nil {
		return projectLocation{}, errors.New("getCustomerInfo exchange: API unreachable")
	}
	if status == 401 || status == 403 {
		return projectLocation{}, fmt.Errorf("%w (getCustomerInfo : HTTP %d — %s)",
			errAuthRefused, status, envelopeDetail(raw))
	}
	data, err := bizEnvelope(status, raw, "getCustomerInfo")
	if err != nil {
		if errors.Is(err, errRefusalCode) {
			return projectLocation{}, fmt.Errorf("%w : %v", errAuthRefused, err)
		}
		return projectLocation{}, err
	}
	return parseCustomerInfo(data)
}

func jsonString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

func parseCustomerInfo(data json.RawMessage) (projectLocation, error) {
	var info struct {
		Organizations []json.RawMessage `json:"organizations"`
	}
	if json.Unmarshal(data, &info) != nil || info.Organizations == nil {
		return projectLocation{}, errors.New("getCustomerInfo exchange: unexpected data")
	}
	type orgEntry struct {
		OrganizationID   json.RawMessage   `json:"organizationId"`
		OrganizationName json.RawMessage   `json:"organizationName"`
		Projects         []json.RawMessage `json:"projects"`
	}
	type projectEntry struct {
		ProjectID   json.RawMessage `json:"projectId"`
		ProjectName json.RawMessage `json:"projectName"`
	}
	var chosenOrg *orgEntry
	for _, rawOrg := range info.Organizations {
		var o *orgEntry
		if json.Unmarshal(rawOrg, &o) != nil || o == nil {
			continue
		}
		if chosenOrg == nil || strings.Contains(jsonString(o.OrganizationName), "默认机构") {
			chosenOrg = o
		}
	}
	if chosenOrg == nil {
		return projectLocation{}, errors.New("project_token_project_unavailable (no organization)")
	}
	var chosenProj *projectEntry
	for _, rawProj := range chosenOrg.Projects {
		var p *projectEntry
		if json.Unmarshal(rawProj, &p) != nil || p == nil {
			continue
		}
		if chosenProj == nil || strings.Contains(jsonString(p.ProjectName), "默认项目") {
			chosenProj = p
		}
	}
	if chosenProj == nil {
		return projectLocation{}, errors.New("project_token_project_unavailable (no project)")
	}
	loc := projectLocation{
		Organization: jsonString(chosenOrg.OrganizationID),
		Project:      jsonString(chosenProj.ProjectID),
	}
	if loc.Organization == "" || loc.Project == "" {
		return projectLocation{}, errors.New("project_token_project_unavailable (identifiants absents)")
	}
	return loc, nil
}

// The apiKeyId routes the engine's endpoints: it must go into requestAuth.
func projectAPIKey(origin, login string, loc projectLocation) (string, error) {
	path := apiKeysPath(origin, loc)
	headers := map[string]string{
		"Authorization": "Bearer " + login, "Content-Type": "application/json"}
	status, raw, err := api.Request("GET", path, nil, headers, exchangeTimeout, nil)
	if err != nil {
		return "", errors.New("api_keys exchange: API unreachable")
	}
	data, err := bizEnvelope(status, raw, "api_keys")
	if err != nil {
		return "", err
	}
	if id, found, err := findProjectAPIKey(data); err != nil {
		return "", err
	} else if found {
		return id, nil
	}
	status, raw, err = api.Request("POST", path,
		jsonBody(struct {
			Name       string `json:"name"`
			UsageScene int    `json:"usageScene"`
		}{Name: projectKeyName, UsageScene: 1}),
		headers, exchangeTimeout, nil)
	if err != nil {
		return "", errors.New("api_keys (create) exchange: API unreachable")
	}
	data, err = bizEnvelope(status, raw, "api_keys (create)")
	if err != nil {
		return "", err
	}
	var created struct {
		APIKey json.RawMessage `json:"apiKey"`
	}
	if json.Unmarshal(data, &created) != nil {
		return "", errors.New("api_keys (create) exchange: unexpected data")
	}
	if id := jsonString(created.APIKey); id != "" {
		return id, nil
	}
	return "", errors.New("api_keys exchange: key without identifier")
}

func findProjectAPIKey(data json.RawMessage) (string, bool, error) {
	var list []json.RawMessage
	if json.Unmarshal(data, &list) != nil {
		return "", false, errors.New("api_keys exchange: unexpected data")
	}
	for _, rawItem := range list {
		var item struct {
			Name   json.RawMessage `json:"name"`
			APIKey json.RawMessage `json:"apiKey"`
		}
		if json.Unmarshal(rawItem, &item) != nil {
			continue
		}
		if jsonString(item.Name) == projectKeyName {
			if id := jsonString(item.APIKey); id != "" {
				return id, true, nil
			}
		}
	}
	return "", false, nil
}

func projectAccessToken(origin, login string, loc projectLocation) (projectToken, error) {
	address := apiKeysPath(origin, loc) + "/" + url.PathEscape(loc.APIKey) + "/access_tokens"
	status, raw, err := api.Request("POST", address,
		jsonBody(map[string]string{"clientType": "zcode", "clientVersion": exchangeClientVersion}),
		map[string]string{"Authorization": "Bearer " + login, "Content-Type": "application/json"},
		exchangeTimeout, nil)
	if err != nil {
		return projectToken{}, errors.New("access_tokens exchange: API unreachable")
	}
	data, err := bizEnvelope(status, raw, "access_tokens")
	if err != nil {
		return projectToken{}, err
	}
	return parseAccessToken(data)
}

func parseAccessToken(data json.RawMessage) (projectToken, error) {
	var obj struct {
		Enable      json.RawMessage `json:"enable"`
		AccessToken json.RawMessage `json:"accessToken"`
		ExpiresIn   json.RawMessage `json:"expiresIn"`
		ExpiresAt   json.RawMessage `json:"expiresAt"`
	}
	if json.Unmarshal(data, &obj) != nil {
		return projectToken{}, errors.New("access_tokens exchange: unexpected data")
	}
	var active *bool
	if json.Unmarshal(obj.Enable, &active) == nil && active != nil && !*active {
		return projectToken{}, errors.New("project_token_disabled")
	}
	token := jsonString(obj.AccessToken)
	if token == "" {
		return projectToken{}, errors.New("access_tokens exchange: missing token")
	}
	// Nothing known: the margin alone; a token left with no life is not cached.
	bound := time.Time{}
	var expiresIn float64
	if json.Unmarshal(obj.ExpiresIn, &expiresIn) == nil && expiresIn > 0 {
		bound = time.Now().Add(time.Duration(expiresIn * float64(time.Second)))
	}
	var expiresAt float64
	if json.Unmarshal(obj.ExpiresAt, &expiresAt) == nil && expiresAt > 0 {
		if f := time.Unix(int64(expiresAt), 0); bound.IsZero() || f.Before(bound) {
			bound = f
		}
	}
	if bound.IsZero() {
		bound = time.Now().Add(tokenMargin)
	}
	return projectToken{Token: token, Finish: bound.Add(-tokenMargin)}, nil
}

func apiKeysPath(origin string, loc projectLocation) string {
	return origin + "/api/biz/v1/organization/" + url.PathEscape(loc.Organization) +
		"/projects/" + url.PathEscape(loc.Project) + "/api_keys"
}

// Biz APIs answer {code, data} with code 200 or 0, as number or text (measured).
// Errors never carry the body: it may hold a secret.
func bizEnvelope(status int, raw []byte, step string) (json.RawMessage, error) {
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("%s exchange: HTTP %d", step, status)
	}
	var resp struct {
		Code json.RawMessage `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return nil, fmt.Errorf("%s exchange: unreadable response", step)
	}
	if !acceptedCode(resp.Code) {
		return nil, fmt.Errorf("%s exchange: %w (%s)", step, errRefusalCode, envelopeDetail(raw))
	}
	if len(resp.Data) == 0 || string(resp.Data) == "null" {
		return nil, fmt.Errorf("%s exchange: missing data", step)
	}
	return resp.Data, nil
}

// A map of texts cannot fail to marshal: the error is ignored on purpose.
func jsonBody(v any) io.Reader {
	b, err := json.Marshal(v)
	if err != nil {
		return bytes.NewReader(nil)
	}
	return bytes.NewReader(b)
}

type authRequestParams struct {
	ProviderID                      string `json:"providerId"`
	ExpectedAccountScope            string `json:"expectedAccountScope"`
	RejectedProjectTokenFingerprint string `json:"rejectedProjectTokenFingerprint"`
	AccountAccess                   *struct {
		AccountType string `json:"accountType"`
	} `json:"accountAccess"`
}

type authResponse struct {
	APIKey       string `json:"apiKey,omitempty"`
	APIKeyID     string `json:"apiKeyId,omitempty"`
	AccountScope string `json:"accountScope,omitempty"`
}

// Re-read on EACH callback: the vault's plan key if present (0.16.x, accepted 0.17.0),
// else the OAuth exchange. No secret goes up in an error.
func accountAuthentication(params authRequestParams) (authResponse, error) {
	return vaultAccountAuthentication(defaultVault(), zaiOrigin, params)
}

func vaultAccountAuthentication(path, origin string, params authRequestParams) (authResponse, error) {
	key, errKey := zcodevault.AccountKey(path)
	if errKey == nil && key != "" {
		return authResponse{APIKey: key}, nil
	}
	auth, errOAuth := oauthAuthentication(path, origin, params)
	if errOAuth == nil {
		return auth, nil
	}
	// An absent vault (normal when empty) is told apart from a read failure;
	// both typed errors stay recognizable with errors.Is.
	switch {
	case errors.Is(errKey, zcodevault.ErrNoPlanKey) && errors.Is(errOAuth, zcodevault.ErrNoEntry):
		return authResponse{}, fmt.Errorf("no Z.ai plan key or OAuth entry in vault (%w; %w)", errKey, errOAuth)
	case errors.Is(errKey, zcodevault.ErrNoPlanKey):
		return authResponse{}, errOAuth
	default:
		return authResponse{}, fmt.Errorf("unreadable plan key (%w); OAuth: %w", errKey, errOAuth)
	}
}

// accountScope is required for the engine's resume after a 401. The engine refuses a
// callback whose expectedAccountScope differs, or a rejected fingerprint without one.
func oauthAuthentication(path, origin string, params authRequestParams) (authResponse, error) {
	pid := strings.TrimSpace(params.ProviderID)
	if pid == "" {
		return authResponse{}, errors.New("callback without providerId")
	}
	accountType := string(familyOf(pid))
	if params.AccountAccess != nil {
		if t := strings.TrimSpace(params.AccountAccess.AccountType); t != "" {
			accountType = t
		}
	}
	access, err := zcodevault.Entry(path, familyOf(pid).accessTokenEntry())
	if err != nil {
		return authResponse{}, err
	}
	identity, err := zcodevault.OAuthIdentity(path, pid)
	if err != nil {
		return authResponse{}, err
	}
	if access = strings.TrimSpace(access); access == "" {
		return authResponse{}, errors.New("empty access_token in vault")
	}
	if identity = strings.TrimSpace(identity); identity == "" {
		return authResponse{}, errors.New("empty account identity in vault")
	}
	scope := accountScope(pid, accountType, identity, access)
	esp := params.ExpectedAccountScope
	rejection := params.RejectedProjectTokenFingerprint
	if (esp != "" && esp != scope) || (rejection != "" && esp == "") {
		return authResponse{}, errors.New("project_token_scope_invalidated")
	}
	jp, err := exchangeProjectToken(origin, access, rejection)
	if err != nil {
		return authResponse{}, err
	}
	return authResponse{APIKey: jp.Token, APIKeyID: jp.ApiKeyId, AccountScope: scope}, nil
}
