package testhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Wave4cEnv struct {
	T           *testing.T
	Pool        *pgxpool.Pool
	Client      *TestClient
	SrvURL      string
	OpHeaders   map[string]string
	MachHeaders map[string]string
	OwnerID     int64
	TeamID      int64
}

func (e *Wave4cEnv) Declare(name string) (sessionID int64, agentID int64, code string) {
	e.T.Helper()
	decl := e.Client.MustJSON(http.MethodPost, "/api/v3/sessions", e.MachHeaders, map[string]any{
		"name": name, "agent_type": "claude-code", "repo": "demo",
	}, http.StatusOK)
	sessionID = int64(decl["session_id"].(float64))
	code, _ = decl["code"].(string)
	if err := e.Pool.QueryRow(context.Background(), `SELECT agent_id FROM sessions WHERE id = $1`, sessionID).Scan(&agentID); err != nil {
		e.T.Fatalf("query agent of %s: %v", name, err)
	}
	return sessionID, agentID, code
}

func (e *Wave4cEnv) RawRequest(method, path string, body any) (*http.Response, map[string]any) {
	e.T.Helper()
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(method, e.SrvURL+path, bytes.NewReader(raw))
	if err != nil {
		e.T.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.Client.HTTP.Do(req)
	if err != nil {
		e.T.Fatalf("do request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp, out
}
