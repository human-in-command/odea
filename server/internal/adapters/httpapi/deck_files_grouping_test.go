package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testpg"
	"odea/server/internal/testui"
)

type controllableDeckClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *controllableDeckClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *controllableDeckClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func TestDeckFileDepositNoCarrierAndGrouping(t *testing.T) {
	ctx := context.Background()
	pool := testpg.NewDatabase(t)

	clk := &controllableDeckClock{now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
	txMgr := postgres.NewTxManager(pool)
	contentRepo := postgres.NewContentRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	authRepo := postgres.NewAuthRepo(pool)
	bus := &testhttp.RecordingEventBus{}
	objects := testhttp.NewMemObjectStore()
	contentSvc := testhttp.NewTestContentService(txMgr, contentRepo, objects, clk, domain.SecretKeyRing{})
	msgSvc := testmessaging.New(txMgr, msgRepo, authRepo, bus, clk)
	uiSvc := testui.New(postgres.NewUIRepo(pool), clk, "test-deck-files")

	var userID, machineID, agentID, sessionID, threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin)
		VALUES ('reviewer', 'Reviewer', 'reviewer@example.test', true)
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (name, kind, owner_user_id)
		VALUES ('worker-box', 'machine', $1)
		RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (name, machine_id, agent_type, repo)
		VALUES ('worker', $1, 'codex', 'agora')
		RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (code, agent_id, role, adapter, wake_mode)
		VALUES ('wrk01', $1, 'author', 'codex', 'push')
		RETURNING id
	`, agentID).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, scope, owner_user_id, created_by, state)
		VALUES ('Deck File Grouping Thread', 'personal', $1, $2, 'open')
		RETURNING id
	`, userID, agentID).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role)
		VALUES ($1, $2, $3, 'member')
	`, threadID, agentID, sessionID); err != nil {
		t.Fatalf("seed participant: %v", err)
	}

	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: userID, UserLogin: "reviewer", PlatformAdmin: true}
	agentActor := domain.Actor{Kind: domain.ActorSession, UserID: userID, AgentID: agentID, SessionID: sessionID, SessionCode: "wrk01", AgentName: "worker", MachineName: "testbox"}

	var logBuf bytes.Buffer
	rt := &Router{
		deps: Dependencies{
			DBReady:   true,
			UI:        uiSvc,
			Content:   contentSvc,
			Messaging: msgSvc,
			EventBus:  bus,
			Clock:     clk,
			Logger:    slog.New(slog.NewTextHandler(&logBuf, nil)),
		},
		mux: http.NewServeMux(),
	}
	rt.registerTestContentRoutes()
	rt.registerMessagingRoutes()
	t.Cleanup(func() {
		if t.Failed() && logBuf.Len() > 0 {
			t.Logf("server logs:\n%s", logBuf.String())
		}
	})

	callJSON := func(method, path string, actor domain.Actor, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		rt.mux.ServeHTTP(rec, req)
		return rec
	}

	postRawFile := func(path string, actor domain.Actor, content string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(content))
		req.Header.Set("Content-Type", "text/plain")
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		rt.mux.ServeHTTP(rec, req)
		return rec
	}

	recDeck := callJSON(http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decks", threadID), agentActor, map[string]any{
		"title": "Gallery",
	})
	if recDeck.Code != http.StatusCreated {
		t.Fatalf("create deck: status=%d body=%s", recDeck.Code, recDeck.Body.String())
	}
	var deckResp map[string]any
	_ = json.Unmarshal(recDeck.Body.Bytes(), &deckResp)
	deckID := int64(deckResp["id"].(float64))

	recFile1 := postRawFile(fmt.Sprintf("/api/v3/threads/%d/decks/%d/files?name=one.txt", threadID, deckID), agentActor, "file one")
	if recFile1.Code != http.StatusCreated {
		t.Fatalf("deposit file 1: status=%d body=%s", recFile1.Code, recFile1.Body.String())
	}
	var f1Resp map[string]any
	_ = json.Unmarshal(recFile1.Body.Bytes(), &f1Resp)
	line1 := f1Resp["line"].(map[string]any)
	msgID1 := int64(line1["id"].(float64))
	if line1["grouped"] != false {
		t.Fatalf("expected 1st file grouped=false, got %v", line1["grouped"])
	}

	var nullCarrierCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM message_files mf JOIN attachments a ON a.id = mf.attachment_id WHERE a.thread_id = $1 AND mf.upload`, threadID).Scan(&nullCarrierCount); err != nil {
		t.Fatalf("count carrier attachments: %v", err)
	}
	if nullCarrierCount != 0 {
		t.Fatalf("expected 0 upload links after deck deposit, got %d", nullCarrierCount)
	}
	var normalMsgCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM messages WHERE thread_id = $1 AND kind = 'message'`, threadID).Scan(&normalMsgCount); err != nil {
		t.Fatalf("count normal messages: %v", err)
	}
	if normalMsgCount != 0 {
		t.Fatalf("expected 0 normal carrier messages after deck deposit, got %d", normalMsgCount)
	}

	var evRaw []byte
	var content1 string
	if err := pool.QueryRow(ctx, `SELECT content, event_data FROM messages WHERE id = $1`, msgID1).Scan(&content1, &evRaw); err != nil {
		t.Fatalf("load pill 1: %v", err)
	}
	var ev1 map[string]any
	_ = json.Unmarshal(evRaw, &ev1)
	if actor, _ := ev1["actor"].(map[string]any); actor["kind"] != "agent" {
		t.Fatalf("expected an agent actor for session actor, got %v", ev1["actor"])
	}
	if actor, _ := ev1["actor"].(map[string]any); actor["name"] != "worker" {
		t.Fatalf("expected actor name 'worker', got %v", ev1["actor"])
	}
	if int(ev1["files"].(float64)) != 1 {
		t.Fatalf("expected files=1, got %v", ev1["files"])
	}

	clk.Advance(2 * time.Minute)
	recFile2 := postRawFile(fmt.Sprintf("/api/v3/threads/%d/decks/%d/files?name=two.txt", threadID, deckID), agentActor, "file two")
	if recFile2.Code != http.StatusCreated {
		t.Fatalf("deposit file 2: status=%d body=%s", recFile2.Code, recFile2.Body.String())
	}
	var f2Resp map[string]any
	_ = json.Unmarshal(recFile2.Body.Bytes(), &f2Resp)
	line2 := f2Resp["line"].(map[string]any)
	msgID2 := int64(line2["id"].(float64))
	if line2["grouped"] != true {
		t.Fatalf("expected 2nd file grouped=true, got %v", line2["grouped"])
	}
	if msgID2 != msgID1 {
		t.Fatalf("expected 2nd file to reuse message id %d, got %d", msgID1, msgID2)
	}

	var content2 string
	if err := pool.QueryRow(ctx, `SELECT content, event_data FROM messages WHERE id = $1`, msgID1).Scan(&content2, &evRaw); err != nil {
		t.Fatalf("load grouped pill: %v", err)
	}
	var ev2 map[string]any
	_ = json.Unmarshal(evRaw, &ev2)
	if int(ev2["files"].(float64)) != 2 {
		t.Fatalf("expected files=2 after grouping, got %v", ev2["files"])
	}
	if actor, _ := ev2["actor"].(map[string]any); actor["kind"] != "agent" {
		t.Fatalf("expected an agent actor after grouping, got %v", ev2["actor"])
	}
	if !strings.Contains(content2, "2 files") {
		t.Fatalf("expected updated content to mention '2 files', got %q", content2)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM message_files mf JOIN attachments a ON a.id = mf.attachment_id WHERE a.thread_id = $1 AND mf.upload`, threadID).Scan(&nullCarrierCount); err != nil {
		t.Fatalf("count carrier attachments after 2nd deposit: %v", err)
	}
	if nullCarrierCount != 0 {
		t.Fatalf("expected 0 carrier attachments after 2nd deposit, got %d", nullCarrierCount)
	}

	clk.Advance(30 * time.Second)
	recMsg := callJSON(http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", threadID), agentActor, map[string]any{
		"content": "Here is the first batch, uploading more next.",
	})
	if recMsg.Code != http.StatusCreated {
		t.Fatalf("send intervening message: status=%d body=%s", recMsg.Code, recMsg.Body.String())
	}

	clk.Advance(30 * time.Second)
	recFile3 := postRawFile(fmt.Sprintf("/api/v3/threads/%d/decks/%d/files?name=three.txt", threadID, deckID), agentActor, "file three")
	if recFile3.Code != http.StatusCreated {
		t.Fatalf("deposit file 3: status=%d body=%s", recFile3.Code, recFile3.Body.String())
	}
	var f3Resp map[string]any
	_ = json.Unmarshal(recFile3.Body.Bytes(), &f3Resp)
	line3 := f3Resp["line"].(map[string]any)
	msgID3 := int64(line3["id"].(float64))
	if line3["grouped"] != false {
		t.Fatalf("expected 3rd file after intervening message grouped=false, got %v", line3["grouped"])
	}
	if msgID3 == msgID1 {
		t.Fatalf("expected 3rd file to create a new message id, got same %d", msgID3)
	}

	clk.Advance(6 * time.Minute)
	recFile4 := postRawFile(fmt.Sprintf("/api/v3/threads/%d/decks/%d/files?name=four.txt", threadID, deckID), agentActor, "file four")
	if recFile4.Code != http.StatusCreated {
		t.Fatalf("deposit file 4: status=%d body=%s", recFile4.Code, recFile4.Body.String())
	}
	var f4Resp map[string]any
	_ = json.Unmarshal(recFile4.Body.Bytes(), &f4Resp)
	line4 := f4Resp["line"].(map[string]any)
	if line4["grouped"] != false {
		t.Fatalf("expected 4th file after 6 min grouped=false, got %v", line4["grouped"])
	}

	recOpFile := postRawFile(fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d/files?name=op.txt", threadID, deckID), opActor, "operator file")
	if recOpFile.Code != http.StatusCreated {
		t.Fatalf("operator deposit file: status=%d body=%s", recOpFile.Code, recOpFile.Body.String())
	}
	var opResp map[string]any
	_ = json.Unmarshal(recOpFile.Body.Bytes(), &opResp)
	opMsgID := int64(opResp["line"].(map[string]any)["id"].(float64))
	if err := pool.QueryRow(ctx, `SELECT event_data FROM messages WHERE id = $1`, opMsgID).Scan(&evRaw); err != nil {
		t.Fatalf("load operator pill: %v", err)
	}
	var opEv map[string]any
	_ = json.Unmarshal(evRaw, &opEv)
	if actor, _ := opEv["actor"].(map[string]any); actor["kind"] != "human" {
		t.Fatalf("expected a human actor for operator actor, got %v", opEv["actor"])
	}

	recStandalone := postRawFile(fmt.Sprintf("/api/v3/threads/%d/attachments?name=standalone.txt", threadID), agentActor, "standalone content")
	if recStandalone.Code != http.StatusCreated {
		t.Fatalf("upload standalone attachment: status=%d body=%s", recStandalone.Code, recStandalone.Body.String())
	}
	recLegacyDup := postRawFile(fmt.Sprintf("/api/v3/threads/%d/attachments?name=legacy_dup.txt", threadID), agentActor, "legacy dup content")
	if recLegacyDup.Code != http.StatusCreated {
		t.Fatalf("upload legacy dup attachment: status=%d body=%s", recLegacyDup.Code, recLegacyDup.Body.String())
	}
	var legacyAttResp map[string]any
	_ = json.Unmarshal(recLegacyDup.Body.Bytes(), &legacyAttResp)
	legacyAttID := int64(legacyAttResp["attachment"].(map[string]any)["id"].(float64))

	recBlk := callJSON(http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decks/%d/blocks", threadID, deckID), agentActor, map[string]any{
		"type":       "attachment",
		"attachment": legacyAttID,
	})
	if recBlk.Code != http.StatusCreated {
		t.Fatalf("attach legacy file to deck block: status=%d body=%s", recBlk.Code, recBlk.Body.String())
	}

	recList := callJSON(http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?limit=50", threadID), opActor, nil)
	if recList.Code != http.StatusOK {
		t.Fatalf("list messages: status=%d body=%s", recList.Code, recList.Body.String())
	}
	var listResp struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal messages: %v", err)
	}

	foundStandalone := false
	foundLegacyDup := false
	for _, it := range listResp.Items {
		att, ok := it["attachment"].(map[string]any)
		if !ok || att == nil {
			continue
		}
		switch att["name"] {
		case "standalone.txt":
			foundStandalone = true
			if att["in_deck"] != false {
				t.Fatalf("expected standalone.txt in_deck=false, got %v", att["in_deck"])
			}
			if _, hasDeckID := att["deck_id"]; hasDeckID {
				t.Fatalf("expected standalone.txt to omit deck_id, got %v", att["deck_id"])
			}
		case "legacy_dup.txt":
			foundLegacyDup = true
			if att["in_deck"] != true {
				t.Fatalf("expected legacy_dup.txt in_deck=true, got %v", att["in_deck"])
			}
			if int64(att["deck_id"].(float64)) != deckID {
				t.Fatalf("expected legacy_dup.txt deck_id=%d, got %v", deckID, att["deck_id"])
			}
		}
	}
	if !foundStandalone || !foundLegacyDup {
		t.Fatalf("expected both standalone.txt (%v) and legacy_dup.txt (%v) in message list", foundStandalone, foundLegacyDup)
	}

	const sentJSON = `{"name":"x","data_base64":"aGk="}`
	upload := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d/files?name=config.json", threadID, deckID), strings.NewReader(sentJSON))
	upload.Header.Set("Content-Type", "application/json")
	recJSON := httptest.NewRecorder()
	rt.mux.ServeHTTP(recJSON, upload.WithContext(context.WithValue(upload.Context(), httpx.ActorContextKey{}, opActor)))
	if recJSON.Code != http.StatusCreated {
		t.Fatalf("deposit a JSON file: status=%d body=%s", recJSON.Code, recJSON.Body.String())
	}
	var jsonAttID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM attachments WHERE thread_id = $1 AND name = 'config.json'`, threadID).Scan(&jsonAttID); err != nil {
		t.Fatalf("find the JSON file: %v", err)
	}
	recStored := callJSON(http.MethodGet, fmt.Sprintf("/api/v3/ui/threads/%d/attachments/%d", threadID, jsonAttID), opActor, nil)
	if recStored.Code != http.StatusOK || recStored.Body.String() != sentJSON {
		t.Fatalf("stored JSON file: status=%d body=%q", recStored.Code, recStored.Body.String())
	}
}
