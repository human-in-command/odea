package installation

// Enrollment: by the installation code (button "Connect a machine",
// `POST /api/v3/enroll/installation`), or by the old short code (`/api/v3/enroll`
// then `/api/v3/enroll/token`, approved by the user), like `agora-enroll`. The
// token is never displayed: it goes straight into ~/.odea/jeton (0600).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

// DefaultURL: empty by default (the address comes from --url,
// ~/.odea/config.json or ODEA_URL).
const DefaultURL = ""

type postReply struct {
	raw     []byte
	refusal *api.Refusal
}

// post: a JSON POST without a token (installation code, short code),
// through api.Request (a single point of HTTP execution, no more
// `http.Client` copied here).
func post(url, path string, body any) (int, postReply, error) {
	b, _ := json.Marshal(body)
	status, raw, err := api.Request("POST", strings.TrimRight(url, "/")+path, bytes.NewReader(b),
		map[string]string{"Content-Type": "application/json"}, 30*time.Second, nil)
	if err != nil {
		return 0, postReply{}, fmt.Errorf("odea unreachable at %s (%w)", url, err)
	}
	return status, decodePostReply(status, raw), nil
}

func decodePostReply(status int, raw []byte) postReply {
	var refusal *api.Refusal
	if status >= 400 {
		refusal = api.DecodeRefusal(status, raw)
		if len(refusal.Body) == 0 {
			refusal.ErrorName = "reponse_illisible"
		}
	}
	return postReply{raw: raw, refusal: refusal}
}

func rawIsNull(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
}

func decodeRawString(raw json.RawMessage) string {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '"' {
		return ""
	}
	var s string
	if json.Unmarshal(t, &s) != nil {
		return ""
	}
	return s
}

func decodeRawFloat(raw json.RawMessage) (float64, bool) {
	if rawIsNull(raw) {
		return 0, false
	}
	var f float64
	if json.Unmarshal(raw, &f) != nil {
		return 0, false
	}
	return f, true
}

// enrollmentRefusal: the old type `ErreurAgora` (which duplicated *api.Refusal)
// is merged into *api.Refusal; only the text displayed to the agent (`agora
// enroler : <err>`) is kept identical ("refus <code> (<status>) : <why> →
// <what to do>"), different from api.Refusal.Error() ("HTTP <status> <code> :
// <why>"). errors.As(&r) returns the *api.Refusal.
type enrollmentRefusal struct{ *api.Refusal }

func (r enrollmentRefusal) Error() string {
	s := fmt.Sprintf("refusal %s (%d)", r.ErrorName, r.Code)
	if w := r.Why(); w != "" {
		s += " : " + w
	}
	if q := r.WhatToDo(); q != "" {
		s += " → " + q
	}
	return s
}

func (r enrollmentRefusal) Unwrap() error { return r.Refusal }

func refusalOf(status int, rep postReply) error {
	if rep.refusal != nil {
		return enrollmentRefusal{rep.refusal}
	}
	r := api.DecodeRefusal(status, rep.raw)
	if len(r.Body) == 0 {
		r.ErrorName = "reponse_illisible"
	}
	return enrollmentRefusal{r}
}

func tokenResult(tok, machine, pubKey string) (string, string, string, error) {
	if !strings.HasPrefix(tok, "agora2-") {
		return "", "", "", errors.New("unexpected response: missing agora2- token in response")
	}
	return tok, machine, pubKey, nil
}

type enrollTokenRaw struct {
	Token          json.RawMessage `json:"token"`
	Machine        json.RawMessage `json:"machine"`
	PublicationKey json.RawMessage `json:"publication_key"`
}

func decodeInstallationEnroll(raw []byte) (string, string, string, error) {
	var resp apiv3.InstallationEnrollResponse
	if len(raw) > 0 && json.Unmarshal(raw, &resp) == nil {
		return tokenResult(resp.Token, resp.Machine, resp.PublicationKey)
	}
	var fallback enrollTokenRaw
	_ = json.Unmarshal(raw, &fallback)
	return tokenResult(decodeRawString(fallback.Token), decodeRawString(fallback.Machine), decodeRawString(fallback.PublicationKey))
}

// ExchangeCode: the installation code against the token (only once). Returns
// the token (to be written right away, never displayed), the name of the
// enrolled machine and the announced Ed25519 public key ("" if missing).
func ExchangeCode(url, code, name string) (string, string, string, error) {
	body := struct {
		Code    string `json:"code"`
		Machine string `json:"machine,omitempty"`
	}{Code: code, Machine: name}
	st, rep, err := post(url, "/api/v3/enroll/installation", body)
	if err != nil {
		return "", "", "", err
	}
	if st != http.StatusOK {
		return "", "", "", refusalOf(st, rep)
	}
	return decodeInstallationEnroll(rep.raw)
}

// ErrNoAccount: the short code only enrolls for a named account (the one
// that will approve it), and nothing gives it.
var ErrNoAccount = errors.New("short code enrollment requires a named account: " +
	"--account <your Odea handle> (who will approve the code), or an install " +
	"code created in the web UI (--code)")

func decodeTokenAccount(raw []byte) string {
	if len(raw) > 0 {
		var resp apiv3.ConnectorConfigResponse
		if json.Unmarshal(raw, &resp) == nil {
			return resp.Account
		}
		var fallback struct {
			Account json.RawMessage `json:"account"`
		}
		_ = json.Unmarshal(raw, &fallback)
		return decodeRawString(fallback.Account)
	}
	return ""
}

// TokenAccount: the owner account of a machine token (`GET
// /api/v3/connector/config`, field `account`); "" if the token is empty,
// refused or if Odea is unreachable.
func TokenAccount(url, token string) string {
	if token == "" {
		return ""
	}
	raw, _, err := configurationRaw(url, token)
	if err != nil {
		return ""
	}
	return decodeTokenAccount(raw)
}

func decodeEnrollStart(raw []byte) (device, userCode string, interval time.Duration, expired float64) {
	var r struct {
		DeviceCode json.RawMessage `json:"device_code"`
		UserCode   json.RawMessage `json:"user_code"`
		Interval   json.RawMessage `json:"interval"`
		ExpiresIn  json.RawMessage `json:"expires_in"`
	}
	_ = json.Unmarshal(raw, &r)
	device = decodeRawString(r.DeviceCode)
	userCode = decodeRawString(r.UserCode)
	interval = 5 * time.Second
	if f, ok := decodeRawFloat(r.Interval); ok && f >= 1 {
		interval = time.Duration(f) * time.Second
	}
	expired = 600.0
	if f, ok := decodeRawFloat(r.ExpiresIn); ok {
		expired = f
	}
	return device, userCode, interval, expired
}

func decodeEnrollToken(raw []byte) (string, string, string, error) {
	var fallback enrollTokenRaw
	_ = json.Unmarshal(raw, &fallback)
	pubKey := decodeRawString(fallback.PublicationKey)
	var resp apiv3.EnrollTokenResponse
	if len(raw) > 0 && json.Unmarshal(raw, &resp) == nil {
		return tokenResult(resp.Token, resp.Machine, pubKey)
	}
	return tokenResult(decodeRawString(fallback.Token), decodeRawString(fallback.Machine), pubKey)
}

// EnrollShortCode: enrollment by short code; `dire` receives the lines to
// show (the code to tell the user, the wait). `compte`, the account the
// machine will belong to — Odea refuses the approval of someone else (409
// `account_mismatch`).
func EnrollShortCode(url, name, account string, say func(string)) (string, string, string, error) {
	if account == "" {
		return "", "", "", ErrNoAccount
	}
	st, rep, err := post(url, "/api/v3/enroll", struct {
		Machine string               `json:"machine"`
		Kind    apiv3.EnrollmentKind `json:"kind"`
		Account string               `json:"account"`
	}{Machine: name, Kind: apiv3.EnrollmentKindMachine, Account: account})
	if err != nil {
		return "", "", "", err
	}
	if st != http.StatusCreated {
		return "", "", "", refusalOf(st, rep)
	}
	device, userCode, interval, expired := decodeEnrollStart(rep.raw)
	say(fmt.Sprintf("Odea code: %s. Approve it as %s in the Enrollments view (machine %s, valid %d min; waiting for approval…)",
		userCode, account, name, int(expired)/60))
	limit := time.Now().Add(time.Duration(expired+60) * time.Second)
	for time.Now().Before(limit) {
		time.Sleep(interval)
		st, rep, err := post(url, "/api/v3/enroll/token", struct {
			DeviceCode string `json:"device_code"`
		}{DeviceCode: device})
		if err != nil {
			say(fmt.Sprintf("(%v; retrying in %s)", err, interval))
			continue
		}
		if st == http.StatusOK {
			return decodeEnrollToken(rep.raw)
		}
		var code string
		if rep.refusal != nil {
			code = rep.refusal.ErrorName
		}
		switch code {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5 * time.Second
			continue
		}
		return "", "", "", refusalOf(st, rep)
	}
	return "", "", "", errors.New("expired_token: timed out waiting for approval")
}

// WriteToken: the token as 0600 (folder as 0700); a present file is only
// replaced if `remplacer`.
func WriteToken(path, token string, replace bool) error {
	if machine.Exists(path) && !replace {
		return fmt.Errorf("%s already exists: not overwritten", path)
	}
	return machine.WriteAtomic(path, []byte(token+"\n"), 0o600)
}

// ReadToken: the token of a file ("" if missing).
func ReadToken(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ConfigView is the typed configuration returned by GET /api/v3/connector/config.
type ConfigView struct {
	apiv3.ConnectorConfigResponse
}

// Get preserves legacy field lookup for callers outside this package.
func (c *ConfigView) Get(key string) any {
	if c == nil {
		return nil
	}
	if key == "machine" {
		return c.Machine
	}
	return nil
}

func configurationRaw(url, token string) ([]byte, *ConfigView, error) {
	cl := api.New(url, token)
	raw, _, err := cl.DoRaw("GET", "/api/v3/connector/config", nil, "")
	if err != nil {
		return nil, nil, err
	}
	cfg := &ConfigView{}
	_ = json.Unmarshal(raw, &cfg.ConnectorConfigResponse)
	return raw, cfg, nil
}

// Configuration: `GET /api/v3/connector/config` with this token. Returns the
// configuration (choices, machine name), or an *api.Refusal (401: token
// refused), or an *api.Unreachable.
func Configuration(url, token string) (*ConfigView, error) {
	_, cfg, err := configurationRaw(url, token)
	return cfg, err
}

// TokenRefused: does the error say that the token is not (or no longer)
// valid?
func TokenRefused(err error) bool {
	var r *api.Refusal
	return errors.As(err, &r) && (r.Code == 401 || r.Code == 403)
}
