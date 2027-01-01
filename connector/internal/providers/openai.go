package providers

// Declared only when Codex's auth.json holds a ChatGPT login with a stable id: a pay-as-you-go API key alone is not a plan.
// Secrets never leave this package: the id is the ChatGPT account ID or a SHA-256 digest of the email, never a token, key or raw email.
// Quotas come from Codex's own rate-limit reports: without a recent measurement, the read says so rather than showing stale figures.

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

func openAILabel(plan string) string {
	if plan == "" {
		return "OpenAI (ChatGPT)"
	}
	return "OpenAI (ChatGPT " + strings.ToUpper(plan[:1]) + plan[1:] + ")"
}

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

func (*OpenAI) Identifier(c contract.LocalAccount) string {
	s := c.Conf.IdentityKey
	return s
}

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

func (o *OpenAI) ReadQuotasCondition(contract.LocalAccount) string {
	_, why := o.sessionReading()
	return why
}

func (o *OpenAI) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if o.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadNoRecentRateLimit
	}
	return ""
}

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
