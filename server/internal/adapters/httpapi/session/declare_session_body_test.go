package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

func testSecret(t *testing.T, fill byte) string {
	t.Helper()
	secret, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{fill}, apiv3.SessionSecretBytes)))
	if err != nil {
		t.Fatal(err)
	}
	return secret.Reveal()
}

func decodeDeclareBody(t *testing.T, secret, previous string) declareSessionBody {
	t.Helper()
	raw := fmt.Sprintf(`{"agent_type":"codex","session_key":"k1","session_secret":%q,"previous_session_secret":%q}`, secret, previous)
	r := httptest.NewRequest(http.MethodPost, "/api/v3/sessions", strings.NewReader(raw))
	var body declareSessionBody
	if err := httpx.DecodeJSON(httptest.NewRecorder(), r, &body, 0); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return body
}

// assertNoFragment fails when text holds any run of four characters of secret.
func assertNoFragment(t *testing.T, where, text string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		for i := 0; i+4 <= len(secret); i++ {
			if strings.Contains(text, secret[i:i+4]) {
				t.Fatalf("%s shows a part of a secret", where)
			}
		}
	}
}

// The whole decoded body goes through slog, in JSON and in text, at the top and
// nested. Bodies that differ only by their secrets give the same bytes: not one
// character depends on them.
func TestDeclareBodyLogsNoSecret(t *testing.T) {
	t.Parallel()
	type inner struct{ Body declareSessionBody }
	type outer struct {
		Inner  inner
		List   []declareSessionBody
		ByName map[string]declareSessionBody
		hidden declareSessionBody
	}
	secretA, previousA := testSecret(t, 0x11), testSecret(t, 0x22)
	secretB, previousB := testSecret(t, 0xEE), testSecret(t, 0xDD)

	logged := func(format string, body declareSessionBody, nested bool) string {
		var out bytes.Buffer
		opts := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		}}
		var handler slog.Handler = slog.NewJSONHandler(&out, opts)
		if format == "text" {
			handler = slog.NewTextHandler(&out, opts)
		}
		logger := slog.New(handler)
		if nested {
			logger.Info("body", "pointer", &body, slog.Group("group", "body", body),
				"nested", outer{Inner: inner{body}, List: []declareSessionBody{body}, ByName: map[string]declareSessionBody{"b": body}, hidden: body})
		} else {
			logger.Info("body", "body", body, "field", body.SessionSecret)
		}
		return out.String()
	}

	for _, format := range []string{"json", "text"} {
		bodyA, bodyB := decodeDeclareBody(t, secretA, previousA), decodeDeclareBody(t, secretB, previousB)
		gotA, gotB := logged(format, bodyA, false), logged(format, bodyB, false)
		if gotA != gotB {
			t.Errorf("%s: the log line depends on the secret:\n%s%s", format, gotA, gotB)
		}
		if !strings.Contains(gotA, "[redacted]") || !strings.Contains(gotA, "codex") {
			t.Errorf("%s: the body was not logged whole: %s", format, gotA)
		}
		assertNoFragment(t, format, gotA+logged(format, bodyA, true), secretA, previousA)
	}

	body := decodeDeclareBody(t, secretA, previousA)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		assertNoFragment(t, verb, fmt.Sprintf(verb+verb, body, body.SessionSecret), secretA, previousA)
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	assertNoFragment(t, "json.Marshal", string(encoded), secretA, previousA)
}

func TestDeclareBodyDecodesTheRealSecret(t *testing.T) {
	t.Parallel()
	current, previous := testSecret(t, 1), testSecret(t, 2)
	body := decodeDeclareBody(t, current, previous)

	gotCurrent, err := body.SessionSecret.secret()
	if err != nil || gotCurrent.Reveal() != current {
		t.Fatalf("session_secret does not decode to the value sent (err %v)", err)
	}
	gotPrevious, err := body.PreviousSessionSecret.secret()
	if err != nil || gotPrevious.Reveal() != previous {
		t.Fatalf("previous_session_secret does not decode to the value sent (err %v)", err)
	}
	in, err := body.input()
	if err != nil {
		t.Fatal(err)
	}
	if string(in.SecretHash) != apiv3.SessionSecret(current).Hash() || string(in.PreviousSecretHash) != apiv3.SessionSecret(previous).Hash() {
		t.Fatal("the hashes given to the application are not those of the values sent")
	}
}

func TestDeclareBodyWithoutSecret(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{`{}`, `{"session_secret":null,"previous_session_secret":null}`} {
		var body declareSessionBody
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatal(err)
		}
		in, err := body.input()
		if err != nil || in.SecretHash != "" || in.PreviousSecretHash != "" {
			t.Fatalf("%s: want no hash, got err %v", raw, err)
		}
	}
}

type declareHTTPStore struct {
	sessionports.Lifecycle
	sessionports.SessionBindings
	sessionports.Queries
	open *domain.SessionDetail
}

func (s *declareHTTPStore) FindActiveSessionByKey(context.Context, int64, string) (domain.SessionDetail, error) {
	if s.open == nil {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return *s.open, nil
}

func (s *declareHTTPStore) FindResumableSession(context.Context, int64, string) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (s *declareHTTPStore) GetOrCreateAgent(_ context.Context, machineID int64, agentType, name, repo string, _ time.Time) (domain.Agent, error) {
	return domain.Agent{ID: 1, MachineID: machineID, AgentType: agentType, Name: name, Repo: repo}, nil
}

func (s *declareHTTPStore) CreateSession(_ context.Context, in domain.Session) (domain.Session, error) {
	in.ID = 42
	return in, nil
}

func (s *declareHTTPStore) UpdateSessionAttachment(context.Context, int64, *int, string, string, string, *string, time.Time) (domain.SessionDetail, error) {
	return *s.open, nil
}

func (s *declareHTTPStore) AcceptPendingInvitations(context.Context, int64, int64, time.Time) (int, error) {
	return 0, nil
}

func (s *declareHTTPStore) ResolveAndLinkRepository(context.Context, int64, int64, string, string, string, string, domain.ArrivalFolder) (*int64, error) {
	return nil, nil
}

type declareTx struct{ ports.TxManager }

func (declareTx) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

// Every answer of the route, granted or refused, is given without the body
// reaching the log and without a secret in the response.
func TestDeclareSessionRouteLogsNoBody(t *testing.T) {
	t.Parallel()
	const marker = "body-marker"
	secret, other := testSecret(t, 0x11), testSecret(t, 0x22)
	body := func(current, previous string) string {
		return fmt.Sprintf(`{"agent_type":"codex","session_key":"%s","cwd":"/%s","session_secret":%q,"previous_session_secret":%q}`, marker, marker, current, previous)
	}
	open := &domain.SessionDetail{Session: domain.Session{ID: 7, SecretHash: domain.HashSessionSecret(apiv3.SessionSecret(secret))}}

	for name, tc := range map[string]struct {
		open   *domain.SessionDetail
		body   string
		status int
		want   string
	}{
		"created":       {nil, body(secret, other), http.StatusOK, `"session_secret_outcome":"adopted"`},
		"no secret":     {nil, `{"agent_type":"codex","session_key":"` + marker + `"}`, http.StatusOK, `"session_secret_outcome":"none"`},
		"kept":          {open, body(other, secret), http.StatusOK, `"session_secret_outcome":"kept"`},
		"not proven":    {open, body(other, other), http.StatusForbidden, "session_proof_required"},
		"malformed":     {nil, body(secret+"AA", other), http.StatusUnprocessableEntity, `"session_secret"`},
		"bad previous":  {nil, body(secret, other[1:]), http.StatusUnprocessableEntity, `"previous_session_secret"`},
		"empty":         {nil, body("", other), http.StatusUnprocessableEntity, `"session_secret"`},
		"not a string":  {nil, `{"cwd":"` + marker + `","session_secret":["` + secret + `"]}`, http.StatusUnprocessableEntity, "invalid_field"},
		"broken JSON":   {nil, body(secret, other) + `"` + secret, http.StatusUnprocessableEntity, "invalid_field"},
		"unended value": {nil, `{"cwd":"` + marker + `","session_secret":"` + secret, http.StatusUnprocessableEntity, "invalid_field"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			store := &declareHTTPStore{open: tc.open}
			mux := http.NewServeMux()
			Register(mux, Deps{Logger: logger, Sessions: sessionapp.NewService(declareTx{}, sessionapp.Stores{
				Lifecycle: store, Bindings: store, Queries: store,
			}, nil, ports.NewFakeClock(time.Unix(0, 0)), "test")})

			req := httptest.NewRequest(http.MethodPost, "/api/v3/sessions", strings.NewReader(tc.body))
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
				domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 3, MachineName: "box"}))
			rec := httptest.NewRecorder()
			httpx.ObservabilityMiddleware(logger, nil, nil, nil)(mux).ServeHTTP(rec, req)

			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("got %d %s, want %d with %s", rec.Code, rec.Body, tc.status, tc.want)
			}
			assertNoFragment(t, "the response", rec.Body.String(), secret, other)
			assertNoFragment(t, "the log", logs.String(), secret, other)
			if logs.Len() == 0 || strings.Contains(logs.String(), marker) {
				t.Fatalf("want a request line without the body, got %s", logs.String())
			}
		})
	}
}
