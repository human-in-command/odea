package providers

// The OpenAI (ChatGPT) account used by Codex (`codex`).
//
// An account is declared ONLY when Codex's `auth.json` (`$CODEX_HOME` or
// `~/.codex`) holds a ChatGPT login (an access or refresh token) AND yields a
// stable identifier. Secrets never leave this package: the identifier is the
// ChatGPT account ID (`openai:account:…`) or, failing that, a short SHA-256
// digest of the normalized email (`openai:user:…`). Never a token, a key, a
// token prefix or a raw email address. A file holding only a pay-as-you-go API
// key is not a ChatGPT plan and is not declared.
//
// The plan (`free`, `plus`, `pro`…) is read from the claims of the login's ID
// token when present; it is not a secret and is only an indication.
//
// Quotas are read from the latest recent `account/rateLimits/updated`
// notification reported by Codex in session, or else asked of its daemon
// (`account/rateLimits/read`), both wired by the connector through
// `SessionQuotas`. Without a recent measurement, the read reports that
// nothing was measured, and why when known, rather than stale figures.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

// OpenAI: the machine's ChatGPT account (Codex).
type OpenAI struct {
	conf          *config.AccountConfig
	home          string
	getenv        func(string) string
	SessionQuotas func() *contract.Quotas
}

func newOpenAI(conf *config.AccountConfig) *OpenAI {
	return &OpenAI{conf: conf, home: machine.PersonalFolder(), getenv: os.Getenv}
}

func (o *OpenAI) WireSessionQuotas(read func() *contract.Quotas) { o.SessionQuotas = read }

func (*OpenAI) Name() string  { return "openai" }
func (*OpenAI) Label() string { return "OpenAI" }

func (*OpenAI) WhyNot() map[string]string { return nil }

func (*OpenAI) AllMeans() map[string]contract.Means {
	return map[string]contract.Means{
		"odea/account.quota.read": {
			Via:         "Codex daemon (account/rateLimits/updated or read)",
			Reliability: contract.Observed,
		},
	}
}

// authPath: Codex's login file (the section's `credentials` / `identifiants`,
// `$CODEX_HOME/auth.json` or `~/.codex/auth.json`).
func (o *OpenAI) authPath() string {
	if o.conf != nil && !o.conf.Disabled && o.conf.Credentials != "" {
		return machine.Expand(o.conf.Credentials)
	}
	if o.getenv != nil {
		if ch := strings.TrimSpace(o.getenv("CODEX_HOME")); ch != "" {
			return filepath.Join(machine.Expand(ch), "auth.json")
		}
	}
	if o.home == "" {
		return ""
	}
	return filepath.Join(o.home, ".codex", "auth.json")
}

type openAIAuthDoc struct {
	Tokens json.RawMessage `json:"tokens"`
}

type openAIClaimsDoc struct {
	xaiRecord
	Auth json.RawMessage `json:"https://api.openai.com/auth"`
}

// OpenAIAuthInfo (pure): the secret-free identifier and the plan read from the
// contents of Codex's `auth.json` ("" and "" if there is no ChatGPT login or
// no stable identifier). Neither tokens nor keys nor raw email addresses are
// returned.
func OpenAIAuthInfo(raw []byte) (ident, plan string) {
	var doc openAIAuthDoc
	if json.Unmarshal(raw, &doc) != nil || len(doc.Tokens) == 0 {
		return "", ""
	}
	var tokens xaiRecord
	if json.Unmarshal(doc.Tokens, &tokens) != nil {
		return "", ""
	}
	if tokens.first(
		func(f *xaiRecordFields) jsonString { return f.AccessToken },
		func(f *xaiRecordFields) jsonString { return f.RefreshToken },
	) == "" {
		return "", ""
	}
	claims := openAIClaims(tokens.first(func(f *xaiRecordFields) jsonString { return f.IDToken }))
	var auth xaiRecord
	if claims != nil && len(claims.Auth) > 0 {
		_ = json.Unmarshal(claims.Auth, &auth)
	}

	plan = sanitizeSegment(auth.first(func(f *xaiRecordFields) jsonString { return f.ChatGPTPlanType }))
	account := sanitizeSegment(tokens.first(func(f *xaiRecordFields) jsonString { return f.AccountID }))
	if account == "" {
		account = sanitizeSegment(auth.first(func(f *xaiRecordFields) jsonString { return f.ChatGPTAccountID }))
	}
	if account != "" {
		return "openai:account:" + account, plan
	}
	if claims != nil {
		email := strings.ToLower(claims.first(func(f *xaiRecordFields) jsonString { return f.Email }))
		if email != "" && strings.Contains(email, "@") {
			sum := sha256.Sum256([]byte(email))
			return "openai:user:" + hex.EncodeToString(sum[:8]), plan
		}
	}
	return "", ""
}

// openAIClaims decodes a JWT payload without verifying it; nil if malformed.
func openAIClaims(tok string) *openAIClaimsDoc {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || parts[1] == "" {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims openAIClaimsDoc
	if json.Unmarshal(payload, &claims) != nil {
		return nil
	}
	return &claims
}

func (o *OpenAI) detect() (ident, plan string) {
	p := o.authPath()
	if p == "" || !machine.IsRegularFile(p) {
		return "", ""
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return "", ""
	}
	return OpenAIAuthInfo(raw)
}

// openAILabel: the account's label, with the plan when it is known.
func openAILabel(plan string) string {
	if plan == "" {
		return "OpenAI (ChatGPT)"
	}
	return "OpenAI (ChatGPT " + strings.ToUpper(plan[:1]) + plan[1:] + ")"
}

// MachineAccounts declares one OpenAI account only when Codex holds a ChatGPT
// login yielding a stable identifier (never the secret itself).
func (o *OpenAI) MachineAccounts() ([]contract.LocalAccount, error) {
	ident, plan := o.detect()
	if ident == "" {
		return nil, nil
	}
	label := openAILabel(plan)
	if o.conf != nil && !o.conf.Disabled && o.conf.Label != "" {
		label = contract.Truncate(o.conf.Label, 100)
	}
	var tools []string
	if o.conf != nil && !o.conf.Disabled && len(o.conf.Tools) > 0 {
		tools = append([]string(nil), o.conf.Tools...)
	}
	conf := contract.AccountConf{IdentityKey: ident}
	if plan != "" {
		conf.Plan = plan
	}
	tier := ""
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "free", "trial", "gratuit", "essai":
		tier = "free"
	}
	return []contract.LocalAccount{{
		Provider:        "openai",
		Label:           label,
		Type:            "subscription",
		BillingTier:     tier,
		AccessMode:      apiv3.AccessModeLogin,
		ConfiguredTools: tools,
		Conf:            conf,
	}}, nil
}

// Identifier returns the stable, secret-free identifier (`openai:account:…`
// or `openai:user:<digest>`).
func (*OpenAI) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}

// sessionReading: what the Codex adapter holds, and why it holds no window ("").
func (o *OpenAI) sessionReading() (*contract.Quotas, string) {
	if o.SessionQuotas == nil {
		return nil, "no Codex session quota source"
	}
	q := o.SessionQuotas()
	if q != nil && len(q.Windows) > 0 {
		return q, ""
	}
	why := "no recent Codex session rate limit reported"
	if q != nil && q.Unmeasured != "" {
		why += " (" + q.Unmeasured + ")"
	}
	return nil, why
}

// ReadQuotasCondition: contract.ReadsQuotas — ready only when the Codex
// adapter holds a recent rate limit measurement.
func (o *OpenAI) ReadQuotasCondition(contract.LocalAccount) string {
	_, why := o.sessionReading()
	return why
}

// ReadQuotasConditionCode returns the structured code when ReadQuotasCondition refuses.
func (o *OpenAI) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if o.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadNoRecentRateLimit
	}
	return ""
}

// ReadQuotas: contract.ReadsQuotas — returns the rolling windows from the
// latest recent Codex rate limit reading, or a Failure when nothing recent was
// measured.
func (o *OpenAI) ReadQuotas(c contract.LocalAccount) (*contract.Quotas, error) {
	q, why := o.sessionReading()
	if q == nil {
		return nil, &contract.Failure{Reason: why, Code: apiv3.QuotaReadNoRecentRateLimit}
	}
	out := *q
	if out.Plan == "" {
		out.Plan = c.Conf.Plan
	}
	if out.Reliability == "" {
		out.Reliability = contract.Observed
	}
	return &out, nil
}

var _ contract.Provider = (*OpenAI)(nil)
var _ contract.ReadsQuotas = (*OpenAI)(nil)
var _ contract.ReadsQuotasWithCode = (*OpenAI)(nil)
