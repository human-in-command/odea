package providers

// The xAI account used by Grok Build (`grok`).
//
// An account is declared ONLY when a readable credential source is present
// (Grok Build's `~/.grok/auth.json` with an active token/key, a configured key
// file `cle_fichier`, or `GROK_CODE_XAI_API_KEY` / `XAI_API_KEY` in the
// environment) AND yields a stable identifier. Secrets (API keys, OAuth access
// or refresh tokens, raw email addresses) never leave this package: the
// identifier is either an explicit account/team ID (`xai:account:…`), a short
// SHA-256 digest of the normalized email (`xai:user:…`), or a short SHA-256
// digest of an API key (`xai:key:…`), never the secret itself nor its prefix.
//
// No quota endpoint of its own: the plan period is asked to Grok Build
// itself (contract.PlanQuotas, wired by the connector), which gives no share
// used. A 429 / quota-exhausted refusal during a turn is reported at once by
// the `grok` tool adapter (`OnPlanExhausted`).

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const xaiMaxKeyLen = 256

var reXAISegment = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)

// XAI: the machine's xAI account (Grok Build).
type XAI struct {
	conf   *config.AccountConfig
	home   string
	getenv func(string) string
	// Plan reads the plan period; nil: no tool adapter offers it.
	Plan contract.PlanQuotas
}

func newXAI(conf *config.AccountConfig) *XAI {
	return &XAI{conf: conf, home: machine.PersonalFolder(), getenv: os.Getenv}
}

func (x *XAI) WirePlanQuotas(plan contract.PlanQuotas) { x.Plan = plan }

func (*XAI) Name() string  { return "xai" }
func (*XAI) Label() string { return "xAI" }

func (*XAI) WhyNot() map[string]string { return nil }

func (*XAI) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/account.quota.read": {Via: "grok agent stdio (_x.ai/billing)", Reliability: contract.Observed},
	}
}

// ReadQuotasCondition: contract.ReadsQuotas. The plan period is that of the
// login `grok` uses: no other account may receive it.
func (x *XAI) ReadQuotasCondition(c contract.LocalAccount) string {
	if x.Plan == nil {
		return "no Grok Build plan reader"
	}
	if why := x.Plan.PlanQuotasCondition(); why != "" {
		return why
	}
	switch login := x.planLogin(); {
	case login == "":
		return "the login Grok Build uses cannot be read"
	case login != c.Conf.IdentityKey:
		return "Grok Build is signed in with another account"
	}
	return ""
}

// planLogin identifies what the plan client signs in with: the login of its
// auth.json, else the API key of its environment. "" when it cannot be told:
// a login that exists but cannot be read is never replaced by the key.
func (x *XAI) planLogin() string {
	env := make(map[string]string)
	for _, kv := range x.Plan.PlanQuotasEnv() {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	// No configuration section: the client knows nothing of `credentials` or
	// `key_file`.
	client := &XAI{home: x.home, getenv: func(k string) string { return env[k] }}
	if p := client.authPath(); p != "" {
		raw, err := os.ReadFile(p)
		switch {
		case err == nil:
			if id := XAIAuthIdentifier(raw); id != "" {
				return id
			}
			var records map[string]json.RawMessage
			if json.Unmarshal(raw, &records) != nil || len(records) > 0 {
				return ""
			}
		case !errors.Is(err, fs.ErrNotExist):
			return ""
		}
	}
	if k := client.credential(); k.State == CredentialFound {
		return xaiKeyDigest(k.Value.Reveal())
	}
	return ""
}

// ReadQuotasConditionCode: contract.ReadsQuotasWithCode.
func (x *XAI) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if x.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadReadFailed
	}
	return ""
}

// ReadQuotas: contract.ReadsQuotas — the current plan period, share unknown.
func (x *XAI) ReadQuotas(c contract.LocalAccount) (*contract.Quotas, error) {
	if why := x.ReadQuotasCondition(c); why != "" {
		return nil, &contract.Failure{Reason: why, Code: apiv3.QuotaReadReadFailed}
	}
	return x.Plan.ReadPlanQuotas()
}

// authPath: where Grok Build stores its OAuth/login credentials (`~/.grok/auth.json`,
// `$GROK_HOME/auth.json`, or the section's `credentials` / `identifiants`).
func (x *XAI) authPath() string {
	if x.conf != nil && !x.conf.Disabled && x.conf.Credentials != "" {
		return machine.Expand(x.conf.Credentials)
	}
	if x.getenv != nil {
		if gh := strings.TrimSpace(x.getenv("GROK_HOME")); gh != "" {
			return filepath.Join(machine.Expand(gh), "auth.json")
		}
	}
	if x.home == "" {
		return ""
	}
	return filepath.Join(x.home, ".grok", "auth.json")
}

// keyFilePath: an optional file holding an xAI API key (`key_file` / `cle_fichier`).
func (x *XAI) keyFilePath() string {
	if x.conf != nil && !x.conf.Disabled && x.conf.KeyFile != "" {
		return machine.Expand(x.conf.KeyFile)
	}
	return ""
}

// credential reads an API key: the configured key file, then Grok Build's
// dedicated variable, then the standard `XAI_API_KEY`.
func (x *XAI) credential() CredentialResult {
	return FindCredential(keyFormat(xaiMaxKeyLen),
		fileSource("key_file", x.keyFilePath()),
		envSource("GROK_CODE_XAI_API_KEY", "GROK_CODE_XAI_API_KEY", x.getenv),
		envSource("XAI_API_KEY", "XAI_API_KEY", x.getenv))
}

type xaiRecordFields struct {
	AccessToken      jsonString `json:"access_token"`
	AccessTokenCC    jsonString `json:"accessToken"`
	RefreshToken     jsonString `json:"refresh_token"`
	RefreshTokenCC   jsonString `json:"refreshToken"`
	Token            jsonString `json:"token"`
	SessionToken     jsonString `json:"session_token"`
	SessionTokenCC   jsonString `json:"sessionToken"`
	APIKey           jsonString `json:"api_key"`
	APIKeyCC         jsonString `json:"apiKey"`
	IDToken          jsonString `json:"id_token"`
	IDTokenCC        jsonString `json:"idToken"`
	Key              jsonString `json:"key"`
	TeamID           jsonString `json:"team_id"`
	TeamIDCC         jsonString `json:"teamId"`
	OrgID            jsonString `json:"org_id"`
	OrgIDCC          jsonString `json:"orgId"`
	OrganizationID   jsonString `json:"organization_id"`
	OrganizationCC   jsonString `json:"organizationId"`
	Org              jsonString `json:"org"`
	UserID           jsonString `json:"user_id"`
	UserIDCC         jsonString `json:"userId"`
	AccountID        jsonString `json:"account_id"`
	AccountIDCC      jsonString `json:"accountId"`
	Email            jsonString `json:"email"`
	UserEmail        jsonString `json:"user_email"`
	UserEmailCC      jsonString `json:"userEmail"`
	Sub              jsonString `json:"sub"`
	ChatGPTPlanType  jsonString `json:"chatgpt_plan_type"`
	ChatGPTAccountID jsonString `json:"chatgpt_account_id"`
}

type xaiSubRecord struct {
	fields *xaiRecordFields
}

func (s *xaiSubRecord) UnmarshalJSON(data []byte) error {
	var f xaiRecordFields
	if json.Unmarshal(data, &f) == nil {
		s.fields = &f
	}
	return nil
}

type xaiRecord struct {
	xaiRecordFields
	User        xaiSubRecord `json:"user"`
	Account     xaiSubRecord `json:"account"`
	OAuth       xaiSubRecord `json:"oauth"`
	Auth        xaiSubRecord `json:"auth"`
	Credentials xaiSubRecord `json:"credentials"`
}

func (r *xaiRecord) first(getters ...func(*xaiRecordFields) jsonString) string {
	scopes := []*xaiRecordFields{
		&r.xaiRecordFields,
		r.User.fields,
		r.Account.fields,
		r.OAuth.fields,
		r.Auth.fields,
		r.Credentials.fields,
	}
	for _, get := range getters {
		for _, sc := range scopes {
			if sc == nil {
				continue
			}
			if s := strings.TrimSpace(string(get(sc))); s != "" {
				return s
			}
		}
	}
	return ""
}

// XAIAuthIdentifier (pure): derives a stable, secret-free account identifier
// from the contents of Grok Build's `auth.json` ("" if no active credential or
// no stable identifier is present). Neither tokens nor keys nor raw email
// addresses are returned.
//
// The document is read at its root first. When the root yields nothing, every
// nested object is read as a credential record of its own: recent Grok Build
// versions store the record under a dynamic key (`"<oidc_issuer>::<uuid>"`)
// that cannot be listed in advance. Records are visited in key order, so the
// result of a file never depends on the order its keys were written in.
func XAIAuthIdentifier(raw []byte) string {
	var root xaiRecord
	if json.Unmarshal(raw, &root) == nil {
		if id := xaiRecordIdentifier(&root); id != "" {
			return id
		}
	}
	var dynamic map[string]json.RawMessage
	if json.Unmarshal(raw, &dynamic) != nil || len(dynamic) == 0 {
		return ""
	}
	for _, k := range slices.Sorted(maps.Keys(dynamic)) {
		var record xaiRecord
		if json.Unmarshal(dynamic[k], &record) == nil {
			if id := xaiRecordIdentifier(&record); id != "" {
				return id
			}
		}
	}
	return ""
}

// xaiRecordIdentifier: the identifier of one credential record, read at its
// root and inside its common nested objects; "" without an active credential
// or without a stable identifier.
func xaiRecordIdentifier(doc *xaiRecord) string {
	credGetters := []func(*xaiRecordFields) jsonString{
		func(f *xaiRecordFields) jsonString { return f.AccessToken },
		func(f *xaiRecordFields) jsonString { return f.AccessTokenCC },
		func(f *xaiRecordFields) jsonString { return f.RefreshToken },
		func(f *xaiRecordFields) jsonString { return f.RefreshTokenCC },
		func(f *xaiRecordFields) jsonString { return f.Token },
		func(f *xaiRecordFields) jsonString { return f.SessionToken },
		func(f *xaiRecordFields) jsonString { return f.SessionTokenCC },
		func(f *xaiRecordFields) jsonString { return f.APIKey },
		func(f *xaiRecordFields) jsonString { return f.APIKeyCC },
		func(f *xaiRecordFields) jsonString { return f.IDToken },
		func(f *xaiRecordFields) jsonString { return f.IDTokenCC },
		func(f *xaiRecordFields) jsonString { return f.Key },
	}
	if doc.first(credGetters...) == "" {
		return ""
	}
	team := sanitizeSegment(doc.first(
		func(f *xaiRecordFields) jsonString { return f.TeamID },
		func(f *xaiRecordFields) jsonString { return f.TeamIDCC },
		func(f *xaiRecordFields) jsonString { return f.OrgID },
		func(f *xaiRecordFields) jsonString { return f.OrgIDCC },
		func(f *xaiRecordFields) jsonString { return f.OrganizationID },
		func(f *xaiRecordFields) jsonString { return f.OrganizationCC },
		func(f *xaiRecordFields) jsonString { return f.Org },
	))
	user := sanitizeSegment(doc.first(
		func(f *xaiRecordFields) jsonString { return f.UserID },
		func(f *xaiRecordFields) jsonString { return f.UserIDCC },
		func(f *xaiRecordFields) jsonString { return f.AccountID },
		func(f *xaiRecordFields) jsonString { return f.AccountIDCC },
	))
	if team != "" && user != "" {
		return "xai:account:" + team + ":" + user
	}
	if user != "" {
		return "xai:account:" + user
	}
	if team != "" {
		return "xai:account:" + team
	}
	// `key` is the JWT of a record stored under a dynamic key. It is never
	// digested as an API key: a JWT that yields no subject rotates at each
	// refresh, so the record is refused rather than declared unstable.
	for _, tkGet := range []func(*xaiRecordFields) jsonString{
		func(f *xaiRecordFields) jsonString { return f.IDToken },
		func(f *xaiRecordFields) jsonString { return f.IDTokenCC },
		func(f *xaiRecordFields) jsonString { return f.AccessToken },
		func(f *xaiRecordFields) jsonString { return f.AccessTokenCC },
		func(f *xaiRecordFields) jsonString { return f.Token },
		func(f *xaiRecordFields) jsonString { return f.Key },
	} {
		if sub, org := jwtSubject(doc.first(tkGet)); sub != "" {
			if org != "" {
				return "xai:account:" + org + ":" + sub
			}
			return "xai:account:" + sub
		}
	}
	email := strings.ToLower(doc.first(
		func(f *xaiRecordFields) jsonString { return f.Email },
		func(f *xaiRecordFields) jsonString { return f.UserEmail },
		func(f *xaiRecordFields) jsonString { return f.UserEmailCC },
	))
	if email != "" && strings.Contains(email, "@") {
		sum := sha256.Sum256([]byte(email))
		return "xai:user:" + hex.EncodeToString(sum[:8])
	}
	if apiKey := keyFormat(xaiMaxKeyLen)(doc.first(
		func(f *xaiRecordFields) jsonString { return f.APIKey },
		func(f *xaiRecordFields) jsonString { return f.APIKeyCC },
	)); apiKey != "" {
		return xaiKeyDigest(apiKey)
	}
	return ""
}

func xaiKeyDigest(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "xai:key:" + hex.EncodeToString(sum[:8])
}

func sanitizeSegment(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if !reXAISegment.MatchString(s) {
		return ""
	}
	return s
}

// jwtSubject extracts sanitized `sub` and optional `org_id`/`team_id` claims
// from a JWT payload without verifying or returning the token itself.
func jwtSubject(tok string) (sub, org string) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || parts[1] == "" {
		return "", ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", ""
	}
	var claims xaiRecord
	if json.Unmarshal(payload, &claims) != nil {
		return "", ""
	}
	sub = sanitizeSegment(claims.first(
		func(f *xaiRecordFields) jsonString { return f.Sub },
		func(f *xaiRecordFields) jsonString { return f.UserID },
		func(f *xaiRecordFields) jsonString { return f.AccountID },
	))
	org = sanitizeSegment(claims.first(
		func(f *xaiRecordFields) jsonString { return f.TeamID },
		func(f *xaiRecordFields) jsonString { return f.OrgID },
		func(f *xaiRecordFields) jsonString { return f.Org },
	))
	return sub, org
}

// detectIdentifier resolves a stable identifier from local xAI credentials
// (auth.json, configured key file, or environment key), returning "" if absent.
func (x *XAI) detectIdentifier() string {
	if p := x.authPath(); p != "" && machine.IsRegularFile(p) {
		if raw, err := os.ReadFile(p); err == nil {
			if id := XAIAuthIdentifier(raw); id != "" {
				return id
			}
		}
	}
	if k := x.credential(); k.State == CredentialFound {
		return xaiKeyDigest(k.Value.Reveal())
	}
	return ""
}

// MachineAccounts declares one xAI account only when a readable credential
// source yields a stable identifier (never the secret itself).
func (x *XAI) MachineAccounts() ([]contract.LocalAccount, error) {
	ident := x.detectIdentifier()
	if ident == "" {
		return nil, nil
	}
	label := "xAI (Grok Build)"
	if x.conf != nil && !x.conf.Disabled && x.conf.Label != "" {
		label = contract.Truncate(x.conf.Label, 100)
	}
	var tools []string
	if x.conf != nil && !x.conf.Disabled && len(x.conf.Tools) > 0 {
		tools = append([]string(nil), x.conf.Tools...)
	}
	mode := apiv3.AccessModeLogin
	if strings.HasPrefix(ident, "xai:key:") {
		mode = apiv3.AccessModeAPIKey
	}
	return []contract.LocalAccount{{
		Provider:        "xai",
		Label:           label,
		Type:            "subscription",
		AccessMode:      mode,
		ConfiguredTools: tools,
		Conf:            contract.AccountConf{IdentityKey: ident},
	}}, nil
}

// Identifier returns the stable, secret-free identifier (`xai:account:…`,
// `xai:user:…`, or `xai:key:<digest>`).
func (*XAI) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}

var _ contract.Provider = (*XAI)(nil)
var _ contract.ReadsQuotas = (*XAI)(nil)
var _ contract.ReadsQuotasWithCode = (*XAI)(nil)
