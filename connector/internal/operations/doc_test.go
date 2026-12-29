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
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// jsonOf renders a value of a request as JSON, for a fixture answer built at
// run time.
func jsonOf(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func jsonResp(status int, v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(b)),
	}
}

// wireBody is a JSON object that the fake server reads from a request or
// answers with. It stays free JSON by nature: each command sends its own keys,
// and each test reads only the keys it checks.
type wireBody map[string]any

type recordedHTTP struct {
	Method  string
	Path    string
	Query   string
	Alias   string
	Session string
	Body    wireBody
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
			return jsonResp(200, json.RawMessage(`{"sessions":[{"session_id":101,"code":"sess-101","session_key":"sess-101","agent_type":"claude-code","handle":"agent@host","role":"worker"}]}`)), nil
		}
		var rawBody []byte
		if r.Body != nil {
			rawBody, _ = io.ReadAll(r.Body)
		}
		var parsed wireBody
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
		APIRaw: func(alias, m, path string, body any, session int64) (json.RawMessage, error) {
			sess := ""
			if session != 0 {
				sess = fmt.Sprint(session)
			}
			return newClient(alias).Raw(m, path, body, sess)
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
			return newClient("").Download(path, fmt.Sprint(session), apiv3.AttachmentMaxBytes)
		},
		DownloadWithAlias: func(alias, path string, session int64) (*api.File, error) {
			return newClient(alias).Download(path, fmt.Sprint(session), apiv3.AttachmentMaxBytes)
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
	payload := wireBody{
		"v":       int64(sv.Grammar.Protocol),
		"command": req.Command,
		"args":    req.Args,
		"body":    b,
		"json":    false,
		"session": "sess-101",
		"hints":   wireBody{},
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
			return jsonResp(201, json.RawMessage(fmt.Sprintf(`{"id":7,"title":%s,"nature":"read","state":%s,"round":1}`,
				jsonOf(rec.Body["title"]), jsonOf(rec.Body["state"]))))
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/7":
			return jsonResp(200, json.RawMessage(`{"id":7,"title":"Design review","state":"draft","blocks":[]}`))
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/7/files":
			return jsonResp(201, json.RawMessage(`{"round":1,"block":{"id":71,"version":1,"position":1,"document_id":7,"type":"attachment"}}`))
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/7/ready":
			return jsonResp(200, json.RawMessage(`{"deck":7,"round":1}`))
		default:
			t.Errorf("unexpected HTTP call: %s %s?%s", rec.Method, rec.Path, rec.Query)
			return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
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
			return jsonResp(200, json.RawMessage(fmt.Sprintf(`{"id":9,"title":"Spec","state":"draft","nature":"read","round":1,"block_count":1,"owner":{"handle":"agent@host"},"blocks":[{"id":901,"position":1,"version":%d,"type":"text","content":%s,"owner":{"handle":"agent@host"},"modified_by":{"handle":"peer@host"},"modified_at":"2026-12-03T11:04:00Z"}]}`,
				blockVersion, jsonOf(blockContent))))
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/blocks/901":
			return jsonResp(200, json.RawMessage(fmt.Sprintf(`{"id":901,"version":%d,"content":%s,"modified_by":{"handle":"peer@host"},"modified_at":"2026-12-03T11:05:00Z"}`,
				blockVersion, jsonOf(blockContent))))
		case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/901":
			sentVer := int(rec.Body["version"].(float64))
			if sentVer != blockVersion {
				return jsonResp(409, json.RawMessage(fmt.Sprintf(`{"error":"stale_version","why":"block changed","current_version":%d}`, blockVersion)))
			}
			blockVersion++
			blockContent = rec.Body["content"].(string)
			return jsonResp(200, json.RawMessage(fmt.Sprintf(`{"id":901,"version":%d,"content":%s,"round":1}`, blockVersion, jsonOf(blockContent))))
		default:
			t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
			return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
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

	// 2. Edit resolves panel number on server, then uses cached version
	beforeCount := len(*seen)
	updated := "line one\nline two updated\nline three"
	rEdit := runCLI(t, sv, []string{"doc", "edit", "42", "9.1"}, &updated)
	if code, _ := pyjson.Int(rEdit.Get("code")); code != grammar.OK {
		t.Fatalf("doc edit failed: %s", rEdit.Get("output"))
	}
	if len(*seen) != beforeCount+3 ||
		(*seen)[beforeCount].Method != "GET" ||
		(*seen)[beforeCount+1].Method != "PATCH" {
		t.Fatalf("expected GET then PATCH using cached version, got %+v", (*seen)[beforeCount:])
	}
	if int((*seen)[beforeCount+1].Body["version"].(float64)) != 2 {
		t.Errorf("expected cached version 2, got %v", (*seen)[beforeCount+1].Body["version"])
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

func TestDocEditResolvesPanelOnCurrentServerDocAfterArchive(t *testing.T) {
	t.Run("edits panel now numbered 2 instead of previously cached panel 2", func(t *testing.T) {
		archivedFirst := false
		content902 := "second"
		content903 := "third"
		v903 := 1

		svc, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
			switch {
			case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/9":
				if !archivedFirst {
					return jsonResp(200, json.RawMessage(fmt.Sprintf(
						`{"id":9,"title":"Spec","state":"draft","nature":"read","round":1,"block_count":3,"owner":{"handle":"agent@host"},"blocks":[{"id":901,"position":1,"version":1,"type":"text","content":"first","owner":{"handle":"agent@host"}},{"id":902,"position":2,"version":2,"type":"text","content":%s,"owner":{"handle":"agent@host"}},{"id":903,"position":3,"version":%d,"type":"text","content":%s,"owner":{"handle":"agent@host"}}]}`,
						jsonOf(content902), v903, jsonOf(content903))))
				}
				return jsonResp(200, json.RawMessage(fmt.Sprintf(
					`{"id":9,"title":"Spec","state":"draft","nature":"read","round":1,"block_count":2,"owner":{"handle":"agent@host"},"blocks":[{"id":902,"position":1,"version":2,"type":"text","content":%s,"owner":{"handle":"agent@host"}},{"id":903,"position":2,"version":%d,"type":"text","content":%s,"owner":{"handle":"agent@host"}}]}`,
					jsonOf(content902), v903, jsonOf(content903))))
			case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/903":
				sentVer := int(rec.Body["version"].(float64))
				if sentVer != v903 {
					return jsonResp(409, json.RawMessage(fmt.Sprintf(`{"error":"stale_version","why":"block changed","current_version":%d}`, v903)))
				}
				v903++
				content903 = rec.Body["content"].(string)
				return jsonResp(200, json.RawMessage(fmt.Sprintf(`{"id":903,"version":%d,"content":%s,"round":1}`, v903, jsonOf(content903))))
			default:
				t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
				return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
			}
		})

		if r := runCLI(t, svc, []string{"doc", "42", "9"}, nil); func() bool { c, _ := pyjson.Int(r.Get("code")); return c != grammar.OK }() {
			t.Fatalf("doc read failed: %s", r.Get("output"))
		}

		// Someone else archives panel 1 (901), so 902 becomes #1 and 903 becomes #2.
		archivedFirst = true
		*seen = nil

		updated := "updated third"
		rEdit := runCLI(t, svc, []string{"doc", "edit", "42", "9.2"}, &updated)
		if code, _ := pyjson.Int(rEdit.Get("code")); code != grammar.OK {
			t.Fatalf("doc edit failed: %s", rEdit.Get("output"))
		}
		var patchedPaths []string
		for _, rec := range *seen {
			if rec.Method == "PATCH" {
				patchedPaths = append(patchedPaths, rec.Path)
			}
		}
		if len(patchedPaths) != 1 || patchedPaths[0] != "/api/v3/threads/42/blocks/903" {
			t.Fatalf("expected PATCH on block 903 only, got %v", patchedPaths)
		}
		if content902 != "second" || content903 != "updated third" {
			t.Fatalf("unexpected contents: 902=%q 903=%q", content902, content903)
		}
	})

	t.Run("refuses with what_to_do when panel 1 archived and number 2 no longer exists", func(t *testing.T) {
		archivedFirst := false
		svc, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
			if rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/9" {
				if !archivedFirst {
					return jsonResp(200, json.RawMessage(`{"id":9,"title":"Spec","state":"draft","nature":"read","round":1,"block_count":2,"owner":{"handle":"agent@host"},"blocks":[{"id":901,"position":1,"version":1,"type":"text","content":"first","owner":{"handle":"agent@host"}},{"id":902,"position":2,"version":2,"type":"text","content":"second","owner":{"handle":"agent@host"}}]}`))
				}
				return jsonResp(200, json.RawMessage(`{"id":9,"title":"Spec","state":"draft","nature":"read","round":1,"block_count":1,"owner":{"handle":"agent@host"},"blocks":[{"id":902,"position":1,"version":2,"type":"text","content":"second","owner":{"handle":"agent@host"}}]}`))
			}
			t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
			return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
		})

		if r := runCLI(t, svc, []string{"doc", "42", "9"}, nil); func() bool { c, _ := pyjson.Int(r.Get("code")); return c != grammar.OK }() {
			t.Fatalf("doc read failed: %s", r.Get("output"))
		}

		archivedFirst = true
		*seen = nil

		updated := "should not apply"
		rEdit := runCLI(t, svc, []string{"doc", "edit", "42", "9.2"}, &updated)
		if code, _ := pyjson.Int(rEdit.Get("code")); code != grammar.REFUSAL {
			t.Fatalf("expected refusal when panel 2 no longer exists, got code=%d out=%s", code, rEdit.Get("output"))
		}
		if !strings.Contains(s(rEdit.Get("output")), "odea doc 42 9") {
			t.Errorf("expected clear what_to_do in refusal, got:\n%s", rEdit.Get("output"))
		}
		for _, rec := range *seen {
			if rec.Method == "PATCH" {
				t.Fatalf("expected no PATCH call, got %+v", rec)
			}
		}
	})
}

func TestBlockVersionCachePersistsOnlyVersionAndContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "block_versions.json")
	cache := NewBlockVersionCache(path)
	cache.RememberBlock(101, "901", 3, "hello")

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cache file: %v", err)
	}
	if strings.Contains(string(raw), "targets") {
		t.Fatalf("cache file should not persist targets, got: %s", raw)
	}

	reloaded := NewBlockVersionCache(path)
	entry, ok := reloaded.LookupBlock(101, "901")
	if !ok || entry.Version != 3 || entry.Content != "hello" {
		t.Fatalf("unexpected reloaded entry: ok=%v entry=%+v", ok, entry)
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
			return jsonResp(201, json.RawMessage(fmt.Sprintf(`{"attachment":{"id":%d,"name":"f"}}`, id)))
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/messages":
			return jsonResp(201, json.RawMessage(`{"message":{"id":500}}`))
		default:
			t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
			return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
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
	if c0.Label != "Keep" || c0.Resume != false {
		t.Errorf("c0: %+v", c0)
	}
	if c1.Label != "Redo" || c1.Resume != true {
		t.Errorf("c1: %+v", c1)
	}
	if c2.Label != "Discard" || c2.Resume != false {
		t.Errorf("c2: %+v", c2)
	}
	if _, err := parseDocChoices("OnlyOne"); err == nil {
		t.Error("expected error for <2 choices")
	}
	if _, err := parseDocChoices("A|B|C|D|E"); err == nil {
		t.Error("expected error for >4 choices")
	}
}

func TestMarshalChoicesWireCarriesLabelsOnly(t *testing.T) {
	choices, err := parseDocChoices("À refaire*|Garder")
	if err != nil {
		t.Fatalf("parseDocChoices: %v", err)
	}
	want := `[{"label": "À refaire", "resume": true}, {"label": "Garder", "resume": false}]`
	if got := marshalChoicesWire(choices); got != want {
		t.Fatalf("marshalChoicesWire:\n got %s\nwant %s", got, want)
	}
}

func TestLegacyAliasHintAndHeader(t *testing.T) {
	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		if rec.Method == "GET" && rec.Path == "/api/v3/threads/42/documents" {
			return jsonResp(200, json.RawMessage(`{"items":[]}`))
		}
		return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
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
			return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks":
			return jsonResp(200, json.RawMessage(`{"items":[{"id":15,"legacy_document_id":99,"title":"Migrated"}]}`))
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/15":
			return jsonResp(200, json.RawMessage(`{"id":15,"title":"Migrated","state":"ready","nature":"read","round":1,"block_count":1,"owner":{"handle":"agent@host"},"blocks":[{"id":151,"position":1,"version":1,"type":"text","content":"Hello","owner":{"handle":"agent@host"}}]}`))
		default:
			return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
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
			return jsonResp(200, json.RawMessage(`{"items":["not-an-object",null,{"id":10,"title":"Valid deck","state":"ready","round":true,"block_count":"3","owner":123,"archived_at":null}]}`))
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/10":
			return jsonResp(200, json.RawMessage(`{"id":10,"title":"Valid deck","state":"ready","is_origin":false,"origin_thread_id":9,"blocks":["bad-sibling",{"id":101,"position":1,"version":2,"type":"text","content":"Body text","archived":"not-a-bool","modified_at":999,"remarks":["bad-remark",{"id":5,"body":"Keep going","by":null}]}]}`))
		}
		return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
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
			return jsonResp(201, json.RawMessage(`{"id":7,"title":"Note"}`))
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/7":
			return jsonResp(200, json.RawMessage(`{"id":7,"title":"Deck","state":"draft","blocks":[{"id":71,"position":1,"version":1,"type":"text","content":"Old"}]}`))
		case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/71":
			return jsonResp(200, json.RawMessage(`{"id":71,"version":2,"content":"Old"}`))
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/7/ready":
			return jsonResp(200, json.RawMessage(`{"round":1}`))
		}
		return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
	})

	gDirect := NewOnes(func(method, path string, body any) (any, error) {
		raw, _ := json.Marshal(body)
		var parsed wireBody
		_ = json.Unmarshal(raw, &parsed)
		*seen = append(*seen, recordedHTTP{Method: method, Path: path, Body: parsed})
		switch {
		case method == "GET" && path == "/api/v3/threads/42/decks/7":
			blk := v3fake.Block(71, 1)
			blk.Position = 1
			blk.Content = txt("Old")
			return v3fake.DeckDetail(v3fake.Deck(7, "Deck"), blk), nil
		case method == "PATCH" && path == "/api/v3/threads/42/blocks/71":
			blk := v3fake.Block(71, 2)
			blk.Content = txt("Old")
			return blk, nil
		default:
			return apiv3.DocumentResponse{ID: 7, Title: "Note"}, nil
		}
	}, &local.Identification{SessionID: 42}, nil)
	gDirect.raw = rawOf(gDirect.call)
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
	var patchBody wireBody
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
	var readyBody wireBody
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
			return jsonResp(200, json.RawMessage(`{"id":10,"title":"Deck","state":"ready","blocks":[{"id":101,"position":1,"version":1,"type":"attachment","attachment":"x"},{"id":102,"position":2,"version":1,"type":"section","heading":"Sec","attachment":[1,2]}]}`))
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/blocks/101/remarks":
			return jsonResp(201, json.RawMessage(`{"remark":"bad-remark","block_id":101,"reminder":123}`))
		}
		return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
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
