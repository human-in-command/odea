package providers

// Personal Cursor quota. The endpoint is the internal, undocumented one of
// the Cursor dashboard: its shape may change. The CLI token is read at each
// call from its own authentication file, leaves this method only in the
// cookie sent to cursor.com, and never enters an error or what is pushed to
// Odea.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const (
	cursorUsageURL  = "https://cursor.com/api/usage-summary"
	cursorUsageName = "cycle"
	cursorPlanMax   = 40
	// cursorMembershipFree: the `membershipType` of a free account.
	cursorMembershipFree = "free"
)

// cursorAuthPathFor follows the storage of cursor-agent 2026.10.01. Linux
// is measured on a Linux server. The macOS and Windows paths are read in the
// code of that version of the CLI; they will be proven on their machines.
func cursorAuthPathFor(goos, home, xdg, appdata string) string {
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

func cursorAuthPath() string {
	return cursorAuthPathFor(runtime.GOOS, machine.PersonalFolder(),
		os.Getenv("XDG_CONFIG_HOME"), os.Getenv("APPDATA"))
}

func accountAuthPath(c contract.LocalAccount) string {
	if p := c.Conf.CredentialsPath; p != "" {
		return p
	}
	return cursorAuthPath()
}

type cursorAuthDoc struct {
	AccessToken jsonString `json:"accessToken"`
}

// cursorToken only returns the access token. All errors are fixed: neither
// the content, nor a decoding error likely to quote it comes out.
func cursorToken(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("cursor-agent authentication missing or unreadable")
	}
	var doc cursorAuthDoc
	err = json.Unmarshal(b, &doc)
	b = nil
	if err != nil {
		return "", errors.New("cursor-agent authentication unreadable")
	}
	token := string(doc.AccessToken)
	if strings.TrimSpace(token) == "" {
		return "", errors.New("cursor-agent is not signed in")
	}
	return token, nil
}

func cursorUsageDestination(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), "cursor.com") &&
		(u.Port() == "" || u.Port() == "443") && u.User == nil
}

// cursorUsageClient: the machine's transport (api.Transport: HTTP/2 health
// check), with the redirect rule below.
func cursorUsageClient() *http.Client {
	return &http.Client{Transport: api.Transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !cursorUsageDestination(req.URL) {
			return errors.New("Cursor redirect refused")
		}
		return nil
	}}
}

// callCursorUsage makes a single GET. A redirect is only followed if it
// stays in HTTPS on the exact host cursor.com: the cookie never goes to
// another host.
func callCursorUsage(address, session string, client *http.Client) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || !cursorUsageDestination(u) {
		return nil, &contract.Failure{Reason: "Cursor quota unavailable (destination refused)", Code: apiv3.QuotaReadReadFailed}
	}
	status, raw, _, err := api.RequestHeaders("GET", address, nil, map[string]string{
		"Cookie":     "WorkosCursorSessionToken=" + session,
		"User-Agent": Agent,
	}, HTTPTimeout, client)
	session = ""
	if err != nil {
		if errors.Is(err, api.ErrTimeout) {
			return nil, &contract.Failure{Reason: "Cursor quota unavailable (timeout)", Code: apiv3.QuotaReadReadFailed}
		}
		return nil, &contract.Failure{Reason: "Cursor quota unavailable (network or redirect error)", Code: apiv3.QuotaReadReadFailed}
	}
	switch {
	case status == 401 || status == 403:
		return nil, &contract.Failure{Reason: "cursor-agent is not signed in or its token was refused", Code: apiv3.QuotaReadAuthFailed}
	case status == 429:
		return nil, &contract.Failure{Reason: fmt.Sprintf("quota Cursor non mesurable (HTTP %d)", status), Code: apiv3.QuotaReadRateLimited}
	case status >= 400:
		return nil, &contract.Failure{Reason: fmt.Sprintf("quota Cursor non mesurable (HTTP %d)", status), Code: apiv3.QuotaReadReadFailed}
	}
	if !json.Valid(raw) {
		raw = nil
		return nil, &contract.Failure{Reason: "Cursor quota unavailable (unreadable response)", Code: apiv3.QuotaReadReadFailed}
	}
	return raw, nil
}

type cursorJWTPayload struct {
	Sub jsonString `json:"sub"`
}

// cursorSession builds the encoded value of the dashboard cookie: `<JWT
// subject>::<JWT>`. The subject is read again from the token itself; no
// second identity file is needed.
func cursorSession(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("unreadable cursor-agent token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", errors.New("unreadable cursor-agent token")
	}
	var claims cursorJWTPayload
	err = json.Unmarshal(payload, &claims)
	payload = nil
	if err != nil {
		return "", errors.New("unreadable cursor-agent token")
	}
	topic := string(claims.Sub)
	if topic == "" || strings.ContainsAny(topic, "\";,\\\r\n") {
		return "", errors.New("unreadable cursor-agent token")
	}
	return url.QueryEscape(topic + "::" + token), nil
}

type cursorUsageResponse struct {
	IsUnlimited     jsonBool   `json:"isUnlimited"`
	MembershipType  jsonString `json:"membershipType"`
	BillingCycleEnd jsonString `json:"billingCycleEnd"`
	IndividualUsage *struct {
		Overall *struct {
			Enabled   jsonBool  `json:"enabled"`
			Used      jsonFloat `json:"used"`
			Limit     jsonFloat `json:"limit"`
			Remaining jsonFloat `json:"remaining"`
		} `json:"overall"`
	} `json:"individualUsage"`
}

// cursorPlan: the subscription, that of `cursor-agent about` first,
// otherwise the `membershipType` of the response; "" if it is unknown or
// longer than what Odea accepts (otherwise the whole push of accounts would
// be refused).
func cursorPlan(subscription string, resp *cursorUsageResponse) string {
	p := strings.TrimSpace(subscription)
	if p == "" && resp != nil {
		p = strings.TrimSpace(string(resp.MembershipType))
	}
	if utf8.RuneCountInString(p) > cursorPlanMax {
		return ""
	}
	return p
}

// cursorQuotas reads the shape measured on the owner's Enterprise account.
// Only the used/limit percentage is returned: the unit of the counters is
// not documented, they are neither stored nor displayed.
func cursorQuotas(raw []byte, subscription string) (*contract.Quotas, error) {
	var resp cursorUsageResponse
	if len(raw) == 0 || json.Unmarshal(raw, &resp) != nil {
		return nil, &contract.Failure{Reason: "Cursor quota unavailable (unexpected response)", Code: apiv3.QuotaReadReadFailed}
	}
	if resp.IsUnlimited {
		return nil, &contract.Failure{Reason: "Cursor quota unavailable (unlimited account)", Code: apiv3.QuotaReadReadFailed}
	}
	if resp.IndividualUsage == nil || resp.IndividualUsage.Overall == nil {
		return nil, &contract.Failure{Reason: "Cursor quota unavailable (unexpected response)", Code: apiv3.QuotaReadReadFailed}
	}
	overall := resp.IndividualUsage.Overall
	used, okUsed := overall.Used.nonNeg()
	limit, okLimit := overall.Limit.nonNeg()
	_, okRemaining := overall.Remaining.nonNeg()
	end := string(resp.BillingCycleEnd)
	if _, err := time.Parse(time.RFC3339Nano, end); !bool(overall.Enabled) || !okUsed || !okLimit ||
		!okRemaining || limit <= 0 || err != nil {
		return nil, &contract.Failure{Reason: "Cursor quota unavailable (unexpected response)", Code: apiv3.QuotaReadReadFailed}
	}
	return &contract.Quotas{
		Windows: []contract.Window{{
			Window: cursorUsageName, Utilization: used / limit * 100, ResetAt: end,
		}},
		Plan:     cursorPlan(subscription, &resp),
		FreeTier: string(resp.MembershipType) == cursorMembershipFree,
	}, nil
}

func (f *Cursor) fetchRealUsage(c contract.LocalAccount) (*contract.Quotas, error) {
	token, err := cursorToken(accountAuthPath(c))
	if err != nil {
		return nil, &contract.Failure{Reason: err.Error(), Code: apiv3.QuotaReadAuthFailed}
	}
	session, err := cursorSession(token)
	token = ""
	if err != nil {
		return nil, &contract.Failure{Reason: err.Error(), Code: apiv3.QuotaReadAuthFailed}
	}
	body, err := callCursorUsage(cursorUsageURL, session, cursorUsageClient())
	session = ""
	if err != nil {
		return nil, err
	}
	subscription := c.Conf.Subscription
	return cursorQuotas(body, subscription)
}

// ReadQuotas keeps only the figures and their fixed error for five minutes.
// The token, for its part, is read again at the next real call.
func (f *Cursor) ReadQuotas(c contract.LocalAccount) (*contract.Quotas, error) {
	f.quotaMu.Lock()
	defer f.quotaMu.Unlock()
	if !f.cachedQuota.IsZero() && time.Since(f.cachedQuota) < cursorCacheTTL {
		return f.quota, f.quotaErr
	}
	read := f.fetchUsage
	if read == nil {
		read = f.fetchRealUsage
	}
	f.quota, f.quotaErr = read(c)
	f.cachedQuota = time.Now()
	return f.quota, f.quotaErr
}

func (*Cursor) ReadQuotasCondition(c contract.LocalAccount) string {
	if !machine.IsRegularFile(accountAuthPath(c)) {
		return "cursor-agent is not signed in (auth.json missing)"
	}
	return ""
}

func (f *Cursor) ReadQuotasConditionCode(c contract.LocalAccount) apiv3.QuotaReadCode {
	if f.ReadQuotasCondition(c) != "" {
		return apiv3.QuotaReadAuthFailed
	}
	return ""
}
