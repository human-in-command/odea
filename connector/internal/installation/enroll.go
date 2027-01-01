package installation

// Enrollment by the installation code (`POST /api/v3/enroll/installation`) or by the old
// short code (`/api/v3/enroll`, then `/api/v3/enroll/token`, approved by the user). The
// token is never displayed: it goes straight to ~/.odea/jeton (0600).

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

const DefaultURL = ""

type postReply struct {
	raw     []byte
	refusal *api.Refusal
}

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

// The text shown to the agent keeps the old `agora enroler` wording, which differs from
// api.Refusal.Error(). errors.As still returns the *api.Refusal.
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

// The code is exchanged only once. The token is written right away, never displayed.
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

// `compte` is the account the machine will belong to: Odea refuses an approval by another
// account (409 `account_mismatch`).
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

// Written 0600 in a 0700 folder; an existing file is replaced only when asked to.
func WriteToken(path, token string, replace bool) error {
	if machine.Exists(path) && !replace {
		return fmt.Errorf("%s already exists: not overwritten", path)
	}
	return machine.WriteAtomic(path, []byte(token+"\n"), 0o600)
}

func ReadToken(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

type ConfigView struct {
	apiv3.ConnectorConfigResponse
}

func configurationRaw(url, token string) ([]byte, *ConfigView, error) {
	cl := api.New(url, token)
	raw, err := cl.Raw("GET", "/api/v3/connector/config", nil, "")
	if err != nil {
		return nil, nil, err
	}
	cfg := &ConfigView{}
	_ = json.Unmarshal(raw, &cfg.ConnectorConfigResponse)
	return raw, cfg, nil
}

func Configuration(url, token string) (*ConfigView, error) {
	_, cfg, err := configurationRaw(url, token)
	return cfg, err
}

func TokenRefused(err error) bool {
	var r *api.Refusal
	return errors.As(err, &r) && (r.Code == 401 || r.Code == 403)
}
