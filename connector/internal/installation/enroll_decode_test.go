package installation

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
)

func TestEnrollStartDecodeTolerance(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantDevice  string
		wantUser    string
		wantInt     time.Duration
		wantExpired float64
	}{
		{
			name:        "full canonical with unknown field and unknown kind",
			raw:         `{"user_code":"ABC-123","device_code":"dev-1","machine":"box","account":"alice","kind":"future_kind","interval":10,"expires_in":900,"verification":"/v","extra":"ignored"}`,
			wantDevice:  "dev-1",
			wantUser:    "ABC-123",
			wantInt:     10 * time.Second,
			wantExpired: 900,
		},
		{
			name:        "absent optional fields",
			raw:         `{}`,
			wantDevice:  "",
			wantUser:    "",
			wantInt:     5 * time.Second,
			wantExpired: 600,
		},
		{
			name:        "null fields",
			raw:         `{"user_code":null,"device_code":null,"interval":null,"expires_in":null,"kind":null}`,
			wantDevice:  "",
			wantUser:    "",
			wantInt:     5 * time.Second,
			wantExpired: 600,
		},
		{
			name:        "explicit zero expires_in and sub-1 interval",
			raw:         `{"device_code":"d","user_code":"u","interval":0,"expires_in":0}`,
			wantDevice:  "d",
			wantUser:    "u",
			wantInt:     5 * time.Second,
			wantExpired: 0,
		},
		{
			name:        "wrong types on unrelated and numeric fields",
			raw:         `{"device_code":"d2","user_code":"u2","kind":42,"interval":"5","expires_in":"600"}`,
			wantDevice:  "d2",
			wantUser:    "u2",
			wantInt:     5 * time.Second,
			wantExpired: 600,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dev, usr, iv, exp := decodeEnrollStart([]byte(tc.raw))
			if dev != tc.wantDevice || usr != tc.wantUser || iv != tc.wantInt || exp != tc.wantExpired {
				t.Fatalf("got (%q, %q, %v, %v), want (%q, %q, %v, %v)",
					dev, usr, iv, exp, tc.wantDevice, tc.wantUser, tc.wantInt, tc.wantExpired)
			}
		})
	}
}

func TestEnrollTokenAndInstallationDecodeTolerance(t *testing.T) {
	decoders := []struct {
		name string
		fn   func([]byte) (string, string, string, error)
	}{
		{"enroll/token", decodeEnrollToken},
		{"enroll/installation", decodeInstallationEnroll},
	}
	for _, d := range decoders {
		t.Run(d.name, func(t *testing.T) {
			cases := []struct {
				name    string
				raw     string
				wantTok string
				wantM   string
				wantKey string
				wantErr bool
			}{
				{
					name:    "full with unknown field and unknown kind",
					raw:     `{"token":"agora2-tok","machine":"pc","kind":"legacy_kind","replaced":true,"publication_key":"pk1","extra":123}`,
					wantTok: "agora2-tok",
					wantM:   "pc",
					wantKey: "pk1",
				},
				{
					name:    "absent machine and publication_key",
					raw:     `{"token":"agora2-tok"}`,
					wantTok: "agora2-tok",
				},
				{
					name:    "null machine and publication_key",
					raw:     `{"token":"agora2-tok","machine":null,"publication_key":null,"kind":null}`,
					wantTok: "agora2-tok",
				},
				{
					name:    "wrong type on kind and replaced does not break token read",
					raw:     `{"token":"agora2-tok","machine":"pc","kind":99,"replaced":"yes","publication_key":"pk2"}`,
					wantTok: "agora2-tok",
					wantM:   "pc",
					wantKey: "pk2",
				},
				{
					name:    "missing token prefix rejected",
					raw:     `{"token":"bad-tok","machine":"pc"}`,
					wantErr: true,
				},
				{
					name:    "null token rejected",
					raw:     `{"token":null}`,
					wantErr: true,
				},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					tok, m, pk, err := d.fn([]byte(tc.raw))
					if tc.wantErr {
						if err == nil {
							t.Fatalf("expected error, got (%q, %q, %q)", tok, m, pk)
						}
						return
					}
					if err != nil || tok != tc.wantTok || m != tc.wantM || pk != tc.wantKey {
						t.Fatalf("got (%q, %q, %q, %v), want (%q, %q, %q, nil)",
							tok, m, pk, err, tc.wantTok, tc.wantM, tc.wantKey)
					}
				})
			}
		})
	}
}

func TestVerificationRawDecodeTolerance(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		raw         string
		wantState   string
		wantMachine string
		wantBound   string
		wantMerged  string
		wantSubstr  string
	}{
		{
			name:        "free",
			status:      200,
			raw:         `{"state":"free","extra":1}`,
			wantState:   NameFree,
			wantMachine: "nomade",
			wantSubstr:  "available",
		},
		{
			name:        "exists",
			status:      200,
			raw:         `{"state":"exists","machine":"p52"}`,
			wantState:   NameExists,
			wantMachine: "p52",
			wantSubstr:  "already exists",
		},
		{
			name:        "retired without merged_into (null)",
			status:      200,
			raw:         `{"state":"retired","merged_into":null,"linked":null}`,
			wantState:   NameRetired,
			wantMachine: "nomade",
			wantSubstr:  "Reconnect",
		},
		{
			name:        "retired with merged_into",
			status:      200,
			raw:         `{"state":"retired","merged_into":"desk"}`,
			wantState:   NameRetired,
			wantMachine: "nomade",
			wantMerged:  "desk",
			wantSubstr:  "merged into desk",
		},
		{
			name:        "linked",
			status:      200,
			raw:         `{"state":"linked","linked":"box1"}`,
			wantState:   NameBound,
			wantMachine: "box1",
			wantBound:   "box1",
			wantSubstr:  "reinstalls box1",
		},
		{
			name:        "unknown state read as-is without failing",
			status:      200,
			raw:         `{"state":"future_state","machine":"pc"}`,
			wantState:   NameUnverifiable,
			wantMachine: "pc",
			wantSubstr:  "cannot be checked",
		},
		{
			name:        "absent and null state",
			status:      200,
			raw:         `{"state":null,"machine":null}`,
			wantState:   NameUnverifiable,
			wantMachine: "nomade",
			wantSubstr:  "cannot be checked",
		},
		{
			name:        "wrong type on linked falls back to map",
			status:      200,
			raw:         `{"state":"free","linked":123}`,
			wantState:   NameFree,
			wantMachine: "nomade",
			wantSubstr:  "available",
		},
		{
			name:        "400 refusal with why and what_to_do",
			status:      400,
			raw:         `{"error":"code_expired","why":"expired","what_to_do":"retry"}`,
			wantState:   NameUnverifiable,
			wantMachine: "nomade",
			wantSubstr:  "expired → retry",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := readVerification("nomade", tc.status, []byte(tc.raw))
			if v.State != tc.wantState || v.Machine != tc.wantMachine || v.Bound != tc.wantBound || v.Merged != tc.wantMerged || !strings.Contains(v.Message, tc.wantSubstr) {
				t.Fatalf("got %+v, want state=%q machine=%q bound=%q merged=%q substr=%q",
					v, tc.wantState, tc.wantMachine, tc.wantBound, tc.wantMerged, tc.wantSubstr)
			}
		})
	}
}

type configRoundTripFunc func(*http.Request) (*http.Response, error)

func (f configRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTokenAccountDecodeTolerance(t *testing.T) {
	cases := []struct {
		name   string
		status int
		raw    string
		want   string
	}{
		{
			name:   "canonical_with_extra_fields",
			status: http.StatusOK,
			raw:    `{"machine":"sentinel","account":"alice","version":"3","extra":true}`,
			want:   "alice",
		},
		{
			name:   "absent_account",
			status: http.StatusOK,
			raw:    `{"machine":"sentinel"}`,
			want:   "",
		},
		{
			name:   "null_account",
			status: http.StatusOK,
			raw:    `{"machine":"sentinel","account":null}`,
			want:   "",
		},
		{
			name:   "wrong_type_account_falls_back",
			status: http.StatusOK,
			raw:    `{"machine":"sentinel","account":123}`,
			want:   "",
		},
		{
			name:   "http_error_returns_empty",
			status: http.StatusUnauthorized,
			raw:    `{"error":"unauthorized","why":"bad token","what_to_do":"re-enroll"}`,
			want:   "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.status == http.StatusOK {
				got := decodeTokenAccount([]byte(tc.raw))
				if got != tc.want {
					t.Fatalf("decodeTokenAccount = %q, want %q", got, tc.want)
				}
			}

			before := api.Transport
			tr := &http.Transport{}
			tr.RegisterProtocol("memory", configRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v3/connector/config" {
					t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
				}
				return &http.Response{
					StatusCode: tc.status,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(tc.raw)),
				}, nil
			}))
			api.Transport = tr
			got := TokenAccount("memory://odea.invalid", "tok")
			api.Transport = before
			if got != tc.want {
				t.Fatalf("TokenAccount = %q, want %q", got, tc.want)
			}
		})
	}
}
