package operations

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(b)),
	}
}

type recordedHTTP struct {
	Method  string
	Path    string
	Query   string
	Alias   string
	Session string
	Body    map[string]any
	RawBody []byte
}

// mockService builds a Service backed by real api.Client instances over an
// in-memory HTTP RoundTripper so headers, query params and JSON bodies are
// exercised end-to-end without opening a socket.
func mockService(t *testing.T, handler func(rec recordedHTTP, r *http.Request) *http.Response) (*Service, *[]recordedHTTP) {
	t.Helper()
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var seen []recordedHTTP
	transport := rtFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v3/connector/sessions" {
			return jsonResp(200, map[string]any{
				"sessions": []any{
					map[string]any{
						"session_id":  101,
						"code":        "sess-101",
						"session_key": "sess-101",
						"agent_type":  "claude-code",
						"handle":      "agent@host",
						"role":        "worker",
					},
				},
			}), nil
		}
		var rawBody []byte
		if r.Body != nil {
			rawBody, _ = io.ReadAll(r.Body)
		}
		var parsed map[string]any
		if len(rawBody) > 0 && strings.Contains(r.Header.Get("Content-Type"), "application/json") {
			_ = json.Unmarshal(rawBody, &parsed)
		}
		rec := recordedHTTP{
			Method:  r.Method,
			Path:    r.URL.Path,
			Query:   r.URL.RawQuery,
			Alias:   r.Header.Get("X-Odea-Alias"),
			Session: r.Header.Get("X-Odea-Session"),
			Body:    parsed,
			RawBody: rawBody,
		}
		seen = append(seen, rec)
		return handler(rec, r), nil
	})
	newClient := func(alias string) *api.Client {
		cl := api.New("https://odea.test", "tok")
		cl.Ordered = true
		cl.Alias = alias
		cl.Http = &http.Client{Transport: transport}
		return cl
	}
	sv := &Service{
		Grammar: g,
		API: func(m, path string, body any, session int64) (any, error) {
			sess := ""
			if session != 0 {
				sess = fmt.Sprint(session)
			}
			return newClient("").Do(m, path, body, sess)
		},
		APIWithAlias: func(alias, m, path string, body any, session int64) (any, error) {
			sess := ""
			if session != 0 {
				sess = fmt.Sprint(session)
			}
			return newClient(alias).Do(m, path, body, sess)
		},
		Deposit: func(path string, data []byte, session int64) (any, error) {
			return newClient("").Deposit(path, fmt.Sprint(session), data, RepositoryType)
		},
		DepositWithAlias: func(alias, path string, data []byte, session int64) (any, error) {
			return newClient(alias).Deposit(path, fmt.Sprint(session), data, RepositoryType)
		},
		Download: func(path string, session int64) (*api.File, error) {
			return newClient("").Download(path, fmt.Sprint(session), MaxAttachment)
		},
		DownloadWithAlias: func(alias, path string, session int64) (*api.File, error) {
			return newClient(alias).Download(path, fmt.Sprint(session), MaxAttachment)
		},
	}
	return sv, &seen
}

func runCLI(t *testing.T, sv *Service, argv []string, body *string) *pyjson.Object {
	t.Helper()
	req, err := sv.Grammar.Parse(argv)
	if err != nil {
		t.Fatalf("Parse(%v): %v", argv, err)
	}
	var b any
	if body != nil {
		b = *body
	}
	payload := map[string]any{
		"v":       int64(sv.Grammar.Protocol),
		"command": req.Command,
		"args":    req.Args,
		"body":    b,
		"json":    false,
		"session": "sess-101",
		"hints":   map[string]any{},
	}
	return callHandle(t, sv, payload, 0, false)
}

func TestDocLifecycleDraftAddFileReady(t *testing.T) {
	tmp := t.TempDir()
	imgPath := filepath.Join(tmp, "screen.png")
	if err := os.WriteFile(imgPath, []byte("PNGDATA"), 0o600); err != nil {
		t.Fatal(err)
	}

	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks":
			return jsonResp(201, map[string]any{
				"id":     7,
				"title":  rec.Body["title"],
				"nature": "read",
				"state":  rec.Body["state"],
				"round":  1,
			})
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/7":
			return jsonResp(200, map[string]any{"id": 7, "title": "Design review", "state": "draft", "blocks": []any{}})
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/7/files":
			return jsonResp(201, map[string]any{
				"round": 1,
				"block": map[string]any{
					"id":          71,
					"version":     1,
					"position":    1,
					"document_id": 7,
					"type":        "attachment",
				},
			})
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/7/ready":
			return jsonResp(200, map[string]any{
				"deck":  7,
				"round": 1,
			})
		default:
			t.Errorf("unexpected HTTP call: %s %s?%s", rec.Method, rec.Path, rec.Query)
			return jsonResp(404, map[string]any{"error": "not_found"})
		}
	})

	// 1. doc new (defaults to draft)
	r1 := runCLI(t, sv, []string{"doc", "new", "42", "Design review"}, nil)
	if code, _ := pyjson.Int(r1.Get("code")); code != grammar.OK {
		t.Fatalf("doc new failed: %s", r1.Get("output"))
	}
	if !strings.Contains(s(r1.Get("output")), "draft") {
		t.Errorf("expected draft in output: %s", r1.Get("output"))
	}
	if _, sent := (*seen)[0].Body["nature"]; sent || (*seen)[0].Body["state"] != "draft" {
		t.Errorf("unexpected POST /decks body: %+v", (*seen)[0].Body)
	}

	// 2. doc add --file
	r2 := runCLI(t, sv, []string{"doc", "add", "42", "7", "--file", imgPath, "--caption", "Before"}, nil)
	if code, _ := pyjson.Int(r2.Get("code")); code != grammar.OK {
		t.Fatalf("doc add failed: %s", r2.Get("output"))
	}
	// every write is followed by the reading that says what the human will see
	if (*seen)[2].Path != "/api/v3/threads/42/decks/7/files" || !strings.Contains((*seen)[2].Query, "caption=Before") {
		t.Errorf("unexpected file upload call: %+v", (*seen)[2])
	}

	// 3. doc ready
	r3 := runCLI(t, sv, []string{"doc", "ready", "42", "7"}, nil)
	if code, _ := pyjson.Int(r3.Get("code")); code != grammar.OK {
		t.Fatalf("doc ready failed: %s", r3.Get("output"))
	}
	if !strings.Contains(s(r3.Get("output")), "ready (round 1)") {
		t.Errorf("unexpected ready output: %s", r3.Get("output"))
	}
	if (*seen)[4].Path != "/api/v3/threads/42/decks/7/ready" || (*seen)[4].Body["withdraw"] != false {
		t.Errorf("unexpected ready call: %+v", (*seen)[4])
	}
}

func TestDocEditCachedVersionAndForceOnStale(t *testing.T) {
	blockVersion := 2
	blockContent := "line one\nline two\nline three"

	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/9":
			return jsonResp(200, map[string]any{
				"id":          9,
				"title":       "Spec",
				"state":       "draft",
				"nature":      "read",
				"round":       1,
				"block_count": 1,
				"owner":       map[string]any{"handle": "agent@host"},
				"blocks": []any{
					map[string]any{
						"id":          901,
						"position":    1,
						"version":     blockVersion,
						"type":        "text",
						"content":     blockContent,
						"owner":       map[string]any{"handle": "agent@host"},
						"modified_by": map[string]any{"handle": "peer@host"},
						"modified_at": "2026-12-03T11:04:00Z",
					},
				},
			})
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/blocks/901":
			return jsonResp(200, map[string]any{
				"id":          901,
				"version":     blockVersion,
				"content":     blockContent,
				"modified_by": map[string]any{"handle": "peer@host"},
				"modified_at": "2026-12-03T11:05:00Z",
			})
		case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/901":
			sentVer := int(rec.Body["version"].(float64))
			if sentVer != blockVersion {
				return jsonResp(409, map[string]any{
					"error":           "stale_version",
					"why":             "block changed",
					"current_version": blockVersion,
				})
			}
			blockVersion++
			blockContent = rec.Body["content"].(string)
			return jsonResp(200, map[string]any{
				"id":      901,
				"version": blockVersion,
				"content": blockContent,
				"round":   1,
			})
		default:
			t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
			return jsonResp(404, map[string]any{"error": "not_found"})
		}
	})

	// 1. Read document -> caches block 901 at v2
	rRead := runCLI(t, sv, []string{"doc", "42", "9"}, nil)
	if code, _ := pyjson.Int(rRead.Get("code")); code != grammar.OK {
		t.Fatalf("doc read failed: %s", rRead.Get("output"))
	}
	if !strings.Contains(s(rRead.Get("output")), "9.1") {
		t.Errorf("expected block numbered 9.1, got:\n%s", rRead.Get("output"))
	}

	// 2. Edit using cached version (no extra GET before PATCH!)
	beforeCount := len(*seen)
	updated := "line one\nline two updated\nline three"
	rEdit := runCLI(t, sv, []string{"doc", "edit", "42", "9.1"}, &updated)
	if code, _ := pyjson.Int(rEdit.Get("code")); code != grammar.OK {
		t.Fatalf("doc edit failed: %s", rEdit.Get("output"))
	}
	if len(*seen) != beforeCount+2 || (*seen)[beforeCount].Method != "PATCH" {
		t.Fatalf("expected direct PATCH using cached version, got %+v", (*seen)[beforeCount:])
	}
	if int((*seen)[beforeCount].Body["version"].(float64)) != 2 {
		t.Errorf("expected cached version 2, got %v", (*seen)[beforeCount].Body["version"])
	}

	// 3. Simulate concurrent edit on server (now v4)
	blockVersion = 4
	blockContent = "server line one\nline two updated\nline three"

	// Edit without --force -> 409 stale_version, shows first 2 diff lines & suggests --force
	mine := "my line one\nline two updated\nline three"
	rConflict := runCLI(t, sv, []string{"doc", "edit", "42", "9.1"}, &mine)
	if code, _ := pyjson.Int(rConflict.Get("code")); code != grammar.REFUSAL {
		t.Fatalf("expected refusal on stale_version, got code=%d out=%s", code, rConflict.Get("output"))
	}
	out := s(rConflict.Get("output"))
	if !strings.Contains(out, "- server line one") || !strings.Contains(out, "+ my line one") || !strings.Contains(out, "--force") {
		t.Errorf("expected 2 diff lines and --force hint, got:\n%s", out)
	}

	// 4. Retry with --force -> re-reads v4 and retries PATCH -> v5
	rForce := runCLI(t, sv, []string{"doc", "edit", "42", "9.1", "--force"}, &mine)
	if code, _ := pyjson.Int(rForce.Get("code")); code != grammar.OK {
		t.Fatalf("doc edit --force failed: %s", rForce.Get("output"))
	}
	if !strings.Contains(s(rForce.Get("output")), "v5") {
		t.Errorf("expected v5 after forced edit, got: %s", rForce.Get("output"))
	}
}

func TestWriteMultipleFilesCarrierFalse(t *testing.T) {
	tmp := t.TempDir()
	f1 := filepath.Join(tmp, "a.png")
	f2 := filepath.Join(tmp, "b.png")
	_ = os.WriteFile(f1, []byte("A"), 0o600)
	_ = os.WriteFile(f2, []byte("B"), 0o600)

	nextAttID := 10
	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/attachments":
			id := nextAttID
			nextAttID++
			return jsonResp(201, map[string]any{
				"attachment": map[string]any{"id": id, "name": "f"},
			})
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/messages":
			return jsonResp(201, map[string]any{
				"message": map[string]any{"id": 500},
			})
		default:
			t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
			return jsonResp(404, map[string]any{"error": "not_found"})
		}
	})

	// --file attaches: without a text, nothing is sent.
	if code, _ := pyjson.Int(runCLI(t, sv, []string{"write", "42", "--file", f1}, nil).Get("code")); code != grammar.USAGE || len(*seen) != 0 {
		t.Fatalf("write --file without text: code %d, %d calls", code, len(*seen))
	}
	text := "two files"
	r := runCLI(t, sv, []string{"write", "42", "--file", f1, "--file", f2}, &text)
	if code, _ := pyjson.Int(r.Get("code")); code != grammar.OK {
		t.Fatalf("write --file failed: %s", r.Get("output"))
	}
	if len(*seen) != 3 {
		t.Fatalf("expected 2 attachment uploads + 1 message POST, got %d calls: %+v", len(*seen), *seen)
	}
	for i := 0; i < 2; i++ {
		if !strings.Contains((*seen)[i].Query, "carrier=false") {
			t.Errorf("upload #%d missing carrier=false: %s", i, (*seen)[i].Query)
		}
	}
	msgBody := (*seen)[2].Body
	files, _ := msgBody["files"].([]any)
	if len(files) != 2 || int(files[0].(float64)) != 10 || int(files[1].(float64)) != 11 {
		t.Errorf("expected files:[10,11] in message POST, got %+v", msgBody)
	}
}

func TestParseDocChoices(t *testing.T) {
	choices, err := parseDocChoices("Keep|Redo*|Discard")
	if err != nil {
		t.Fatalf("parseDocChoices: %v", err)
	}
	if len(choices) != 3 {
		t.Fatalf("expected 3 choices, got %d", len(choices))
	}
	c0, c1, c2 := choices[0], choices[1], choices[2]
	if c0.Key != "keep" || c0.Label != "Keep" || c0.Resume != false {
		t.Errorf("c0: %+v", c0)
	}
	if c1.Key != "redo" || c1.Label != "Redo" || c1.Resume != true {
		t.Errorf("c1: %+v", c1)
	}
	if c2.Key != "discard" || c2.Label != "Discard" || c2.Resume != false {
		t.Errorf("c2: %+v", c2)
	}
	if _, err := parseDocChoices("OnlyOne"); err == nil {
		t.Error("expected error for <2 choices")
	}
	if _, err := parseDocChoices("A|B|C|D|E"); err == nil {
		t.Error("expected error for >4 choices")
	}
}

func TestLegacyAliasHintAndHeader(t *testing.T) {
	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		if rec.Method == "GET" && rec.Path == "/api/v3/threads/42/documents" {
			return jsonResp(200, map[string]any{"items": []any{}})
		}
		return jsonResp(404, map[string]any{"error": "not_found"})
	})

	r := runCLI(t, sv, []string{"documents", "42"}, nil)
	if code, _ := pyjson.Int(r.Get("code")); code != grammar.OK {
		t.Fatalf("documents failed: %s", r.Get("output"))
	}
	notes := pyjson.List(r.Get("notes"))
	foundHint := false
	for _, n := range notes {
		if strings.Contains(s(n), "→ new name: odea doc") {
			foundHint = true
		}
	}
	if !foundHint {
		t.Errorf("expected stderr alias hint in notes, got: %v", notes)
	}
	if len(*seen) == 0 || (*seen)[0].Alias != "documents" {
		t.Errorf("expected X-Odea-Alias: documents, got %+v", *seen)
	}
}

func TestLegacyDocumentIDFallback(t *testing.T) {
	sv, _ := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/documents/99":
			return jsonResp(404, map[string]any{"error": "not_found"})
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks":
			return jsonResp(200, map[string]any{
				"items": []any{
					map[string]any{"id": 15, "legacy_document_id": 99, "title": "Migrated"},
				},
			})
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/15":
			return jsonResp(200, map[string]any{
				"id":          15,
				"title":       "Migrated",
				"state":       "ready",
				"nature":      "read",
				"round":       1,
				"block_count": 1,
				"owner":       map[string]any{"handle": "agent@host"},
				"blocks": []any{
					map[string]any{"id": 151, "position": 1, "version": 1, "type": "text", "content": "Hello", "owner": map[string]any{"handle": "agent@host"}},
				},
			})
		default:
			return jsonResp(404, map[string]any{"error": "not_found"})
		}
	})

	r := runCLI(t, sv, []string{"document", "42", "99"}, nil)
	if code, _ := pyjson.Int(r.Get("code")); code != grammar.OK {
		t.Fatalf("legacy document fallback failed: %s", r.Get("output"))
	}
	if !strings.Contains(s(r.Get("output")), "Migrated") || !strings.Contains(s(r.Get("output")), "Hello") {
		t.Errorf("unexpected fallback output: %s", r.Get("output"))
	}
}

func TestPropositionSoftRetiredThroughHandle(t *testing.T) {
	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		t.Errorf("unexpected HTTP call for retired command: %+v", rec)
		return jsonResp(500, nil)
	})
	r := runCLI(t, sv, []string{"proposal", "read", "42", "15"}, nil)
	if code, _ := pyjson.Int(r.Get("code")); code != grammar.REFUSAL {
		t.Fatalf("expected refusal, got code=%d out=%s", code, r.Get("output"))
	}
	out := s(r.Get("output"))
	if !strings.Contains(out, "retired") || !strings.Contains(out, "odea doc reply 42") {
		t.Errorf("unexpected retired output: %s", out)
	}
	if len(*seen) != 0 {
		t.Errorf("expected zero HTTP calls, got %d", len(*seen))
	}
}

func TestStrictIntRejectsCoercion(t *testing.T) {
	cases := []struct {
		raw    string
		wantOK bool
		want   int64
	}{
		{raw: `42`, wantOK: true, want: 42},
		{raw: `-7`, wantOK: true, want: -7},
		{raw: `null`, wantOK: false},
		{raw: `true`, wantOK: false},
		{raw: `false`, wantOK: false},
		{raw: `"42"`, wantOK: false},
		{raw: `3.5`, wantOK: false},
		{raw: `1e2`, wantOK: false},
		{raw: `{}`, wantOK: false},
	}
	for _, tc := range cases {
		var n strictInt
		if err := json.Unmarshal([]byte(tc.raw), &n); err != nil {
			t.Fatalf("unmarshal %s: %v", tc.raw, err)
		}
		got, ok := n.Int64()
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("strictInt(%s) = (%d, %v), want (%d, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestTolerantDocAndDeckDecode(t *testing.T) {
	sv, _ := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks":
			return jsonResp(200, map[string]any{
				"items": []any{
					"not-an-object",
					nil,
					map[string]any{
						"id":          10,
						"title":       "Valid deck",
						"state":       "ready",
						"round":       true,
						"block_count": "3",
						"owner":       123,
						"archived_at": nil,
					},
				},
			})
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/10":
			return jsonResp(200, map[string]any{
				"id":               10,
				"title":            "Valid deck",
				"state":            "ready",
				"is_origin":        false,
				"origin_thread_id": 9,
				"blocks": []any{
					"bad-sibling",
					map[string]any{
						"id":          101,
						"position":    1,
						"version":     2,
						"type":        "text",
						"content":     "Body text",
						"archived":    "not-a-bool",
						"modified_at": 999,
						"remarks": []any{
							"bad-remark",
							map[string]any{"id": 5, "body": "Keep going", "by": nil},
						},
					},
				},
			})
		}
		return jsonResp(404, map[string]any{"error": "not_found"})
	})

	rList := runCLI(t, sv, []string{"doc", "42"}, nil)
	if code, _ := pyjson.Int(rList.Get("code")); code != grammar.OK {
		t.Fatalf("doc list failed: %s", rList.Get("output"))
	}
	listOut := s(rList.Get("output"))
	if !strings.Contains(listOut, `#10 "Valid deck"`) || !strings.Contains(listOut, "round 1") || !strings.Contains(listOut, "0 blocks") {
		t.Errorf("unexpected doc list output: %s", listOut)
	}

	rRead := runCLI(t, sv, []string{"doc", "42", "10"}, nil)
	if code, _ := pyjson.Int(rRead.Get("code")); code != grammar.OK {
		t.Fatalf("doc read failed: %s", rRead.Get("output"))
	}
	readOut := s(rRead.Get("output"))
	if !strings.Contains(readOut, "attached from thread #9") || !strings.Contains(readOut, "Body text") || !strings.Contains(readOut, "Keep going") {
		t.Errorf("unexpected doc read output: %s", readOut)
	}
	if !strings.Contains(readOut, "· 1 remark") || strings.Contains(readOut, "2 remarks") {
		t.Errorf("expected junk remark skipped in count, got:\n%s", readOut)
	}
	if strings.Count(readOut, "── 10.") != 1 || strings.Count(readOut, "── remark #") != 1 {
		t.Errorf("expected junk block and remark skipped without phantoms, got:\n%s", readOut)
	}
}

func TestTypedRequestBodyPresence(t *testing.T) {
	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/documents":
			return jsonResp(201, map[string]any{"id": 7, "title": "Note"})
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/7":
			return jsonResp(200, map[string]any{
				"id": 7, "title": "Deck", "state": "draft",
				"blocks": []any{
					map[string]any{"id": 71, "position": 1, "version": 1, "type": "text", "content": "Old"},
				},
			})
		case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/71":
			return jsonResp(200, map[string]any{"id": 71, "version": 2, "content": "Old"})
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/7/ready":
			return jsonResp(200, map[string]any{"round": 1})
		}
		return jsonResp(404, map[string]any{"error": "not_found"})
	})

	gDirect := NewOnes(func(method, path string, body any) (any, error) {
		raw, _ := json.Marshal(body)
		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		*seen = append(*seen, recordedHTTP{Method: method, Path: path, Body: parsed})
		switch {
		case method == "GET" && path == "/api/v3/threads/42/decks/7":
			return pyjson.O("id", int64(7), "title", "Deck", "state", "draft",
				"blocks", []any{pyjson.O("id", int64(71), "position", int64(1), "version", int64(1), "type", "text", "content", "Old")}), nil
		case method == "PATCH" && path == "/api/v3/threads/42/blocks/71":
			return pyjson.O("id", int64(71), "version", int64(2), "content", "Old"), nil
		default:
			return pyjson.O("id", int64(7), "title", "Note"), nil
		}
	}, &local.Identification{SessionID: 42}, nil)
	if _, err := gDirect.deposit(A{"thread": grammar.Str("42"), "title": grammar.Str("Note")}, nil); err != nil {
		t.Fatalf("deposit failed: %v", err)
	}
	depBody := (*seen)[0].Body
	if v, present := depBody["content"]; !present || v != nil {
		t.Errorf("expected explicit content:null in deposit body, got %+v", depBody)
	}
	if _, present := depBody["display"]; present {
		t.Errorf("expected display omitted when unset, got %+v", depBody)
	}

	if _, err := gDirect.docEdit(A{"choices": grammar.Str("none"), "caption": grammar.StrList("")}, []string{"42", "7"}, nil); err != nil {
		t.Fatalf("doc edit failed: %v", err)
	}
	var patchBody map[string]any
	for _, rec := range *seen {
		if rec.Method == "PATCH" {
			patchBody = rec.Body
		}
	}
	choicesVal, hasChoices := patchBody["choices"]
	if !hasChoices {
		t.Fatalf("expected explicit empty choices array, got %+v", patchBody)
	}
	if sliceVal, ok := choicesVal.([]any); !ok || len(sliceVal) != 0 {
		t.Errorf("expected choices:[], got %#v", choicesVal)
	}
	if capVal, hasCap := patchBody["caption"]; !hasCap || capVal != "" {
		t.Errorf("expected explicit caption:\"\", got %+v", patchBody)
	}

	rReady := runCLI(t, sv, []string{"doc", "ready", "42", "7"}, nil)
	if code, _ := pyjson.Int(rReady.Get("code")); code != grammar.OK {
		t.Fatalf("doc ready failed: %s", rReady.Get("output"))
	}
	var readyBody map[string]any
	for _, rec := range *seen {
		if rec.Method == "POST" && strings.HasSuffix(rec.Path, "/ready") {
			readyBody = rec.Body
		}
	}
	if w, hasW := readyBody["withdraw"]; !hasW || w != false {
		t.Errorf("expected explicit withdraw:false, got %+v", readyBody)
	}
}

func TestTolerantWrongTypedNestedObjects(t *testing.T) {
	sv, _ := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/10":
			return jsonResp(200, map[string]any{
				"id": 10, "title": "Deck", "state": "ready",
				"blocks": []any{
					map[string]any{
						"id":         101,
						"position":   1,
						"version":    1,
						"type":       "attachment",
						"attachment": "x",
					},
					map[string]any{
						"id":         102,
						"position":   2,
						"version":    1,
						"type":       "section",
						"heading":    "Sec",
						"attachment": []any{1, 2},
					},
				},
			})
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/blocks/101/remarks":
			return jsonResp(201, map[string]any{
				"remark":   "bad-remark",
				"block_id": 101,
				"reminder": 123,
			})
		}
		return jsonResp(404, map[string]any{"error": "not_found"})
	})

	rRead := runCLI(t, sv, []string{"doc", "42", "10"}, nil)
	if code, _ := pyjson.Int(rRead.Get("code")); code != grammar.OK {
		t.Fatalf("doc read failed with wrong-typed attachment: %s", rRead.Get("output"))
	}
	readOut := s(rRead.Get("output"))
	if !strings.Contains(readOut, "[attachment]") || !strings.Contains(readOut, "Sec") {
		t.Errorf("expected both blocks preserved on wrong-typed attachment, got:\n%s", readOut)
	}

	remarkText := "Looks good"
	rRem := runCLI(t, sv, []string{"block", "remark", "42", "101"}, &remarkText)
	if code, _ := pyjson.Int(rRem.Get("code")); code != grammar.OK {
		t.Fatalf("block remark failed with wrong-typed remark/reminder: %s", rRem.Get("output"))
	}
	if !strings.Contains(s(rRem.Get("output")), "on block #101") {
		t.Errorf("unexpected remark output: %s", rRem.Get("output"))
	}
}
