package testhttp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

type TestClient struct {
	T       *testing.T
	BaseURL string
	HTTP    *http.Client
}

func (c *TestClient) DoJSON(method, path string, headers map[string]string, body any) (int, map[string]any) {
	c.T.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.T.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, reader)
	if err != nil {
		c.T.Fatalf("new request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.T.Fatalf("do %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	rawResp, err := io.ReadAll(resp.Body)
	if err != nil {
		c.T.Fatalf("read response %s %s: %v", method, path, err)
	}
	var out map[string]any
	if len(bytes.TrimSpace(rawResp)) > 0 {
		if err := json.Unmarshal(rawResp, &out); err != nil {
			c.T.Fatalf("unmarshal %s %s (%d): %v\nbody=%s", method, path, resp.StatusCode, err, string(rawResp))
		}
	}
	return resp.StatusCode, out
}

func (c *TestClient) MustJSON(method, path string, headers map[string]string, body any, wantStatus int) map[string]any {
	c.T.Helper()
	code, out := c.DoJSON(method, path, headers, body)
	if code != wantStatus {
		b, _ := json.Marshal(out)
		c.T.Fatalf("%s %s: status=%d want=%d body=%s", method, path, code, wantStatus, string(b))
	}
	return out
}

type MutableClock struct {
	mu      sync.Mutex
	Current time.Time
}

func (c *MutableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Current
}

func (c *MutableClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Current = c.Current.Add(d)
}

func StartConnectorTestPG(t *testing.T) (*pgxpool.Pool, *postgres.EventBus) {
	t.Helper()
	pool := testpg.NewDatabase(t)
	bus := postgres.NewEventBus(pool)
	t.Cleanup(func() { _ = bus.Close() })
	return pool, bus
}

func RtJSON(t *testing.T, srv *httptest.Server, method, path string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	rawResp, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return resp, rawResp
}
