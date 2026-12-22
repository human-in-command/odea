package operations

import (
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestLegacyRemarkCreationFallbacks(t *testing.T) {
	sv, _ := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		if rec.Method == "POST" && rec.Path == "/api/v3/threads/42/blocks/101/remarks" {
			return jsonResp(201, map[string]any{
				"block_id": 101,
				"remark":   map[string]any{"id": 55, "body": "Note"},
				"woken":    "emma",
				"reminder": map[string]any{"text": "Keep comments concise"},
				"already":  true,
			})
		}
		return jsonResp(404, map[string]any{"error": "not_found"})
	})
	body := "Note"
	res := runCLI(t, sv, []string{"block", "remark", "42", "101"}, &body)
	if code, _ := pyjson.Int(res.Get("code")); code != grammar.OK {
		t.Fatalf("block remark failed: %s", res.Get("output"))
	}
	out := s(res.Get("output"))
	for _, want := range []string{"ok remark #55 on block #101", "emma notified", "reminder: Keep comments concise"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestGatewayProposalDispatchAndToSendFallback(t *testing.T) {
	// to_send absent falls back to full doc via withDoc.
	gw := v3fake.Gateway(3, "Guest", apiv3.GatewayStateToActivate, "2026-11-21T10:00:00Z")
	gw.Code = apiv3.OptValue("agp-1")
	gw.Link = apiv3.OptValue("https://odea.example/guest#agp-1")
	gw.Doc = apiv3.OptValue("# Full Gateway Guide")
	g, _ := fakeOperations(gw, nil)
	out, err := g.gateway(A{"thread": grammar.Int64(12), "create": grammar.Str("Guest")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "# Full Gateway Guide") || strings.Contains(out.Text, "to send to the guest") {
		t.Errorf("expected fallback to full doc when to_send is absent, got:\n%s", out.Text)
	}

	// Gateway proposal dispatch by action without pending_approval state.
	prop := v3fake.GatewayProposal(9, apiv3.GatewayProposalActionRearm, "Guest", apiv3.GatewayProposalWireApproved, "Awaiting operator.")
	prop.DurationH = 24
	gProp, _ := fakeOperations(prop, nil)
	outProp, err := gProp.gateway(A{"thread": grammar.Int64(12), "rearm": grammar.Int64(3)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outProp.Text, "ok gateway rearm proposed") || !strings.Contains(outProp.Text, "#9 Guest (guest) · rearm · pending approval") {
		t.Errorf("expected proposal dispatch via action field, got:\n%s", outProp.Text)
	}
}

func TestAttachmentUploadTopLevelIDFallback(t *testing.T) {
	filePath := testFilePath(t, "note.txt", "hello")
	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "POST" && strings.HasPrefix(rec.Path, "/api/v3/threads/42/attachments"):
			return jsonResp(201, map[string]any{"id": 77})
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/messages":
			return jsonResp(201, map[string]any{"message": map[string]any{"id": 888}})
		case rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/7":
			return jsonResp(200, map[string]any{
				"id": 7, "title": "Deck", "state": "draft",
				"blocks": []any{map[string]any{"id": 71, "position": 1, "version": 1, "type": "attachment"}},
			})
		case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/71":
			return jsonResp(200, map[string]any{"id": 71, "version": 2})
		}
		return jsonResp(404, map[string]any{"error": "not_found"})
	})

	// attach / joinPath fallback
	resAttach := runCLI(t, sv, []string{"attach", "42", filePath}, nil)
	if code, _ := pyjson.Int(resAttach.Get("code")); code != grammar.OK {
		t.Fatalf("attach failed: %s", resAttach.Get("output"))
	}
	if !strings.Contains(s(resAttach.Get("output")), "ok attachment #77") {
		t.Errorf("expected top-level id #77 in attach output: %s", resAttach.Get("output"))
	}

	// doc edit --file fallback (uploadEditFile)
	resEdit := runCLI(t, sv, []string{"doc", "edit", "42", "7.1", "--file", filePath}, nil)
	if code, _ := pyjson.Int(resEdit.Get("code")); code != grammar.OK {
		t.Fatalf("doc edit --file failed: %s", resEdit.Get("output"))
	}
	if !strings.Contains(s(resEdit.Get("output")), "ok doc #7.1 v2") {
		t.Errorf("unexpected doc edit output: %s", resEdit.Get("output"))
	}

	// write --file fallback
	msg := "With file"
	resWrite := runCLI(t, sv, []string{"write", "42", "--file", filePath}, &msg)
	if code, _ := pyjson.Int(resWrite.Get("code")); code != grammar.OK {
		t.Fatalf("write --file failed: %s", resWrite.Get("output"))
	}
	if !strings.Contains(s(resWrite.Get("output")), "#888 · 1 file") {
		t.Errorf("unexpected write output: %s", resWrite.Get("output"))
	}
	var foundEditAtt, foundWriteAtt bool
	for _, rec := range *seen {
		if rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/71" && rec.Body["attachment"] == float64(77) {
			foundEditAtt = true
		}
		if rec.Method == "POST" && rec.Path == "/api/v3/threads/42/messages" {
			if files, ok := rec.Body["files"].([]any); ok && len(files) == 1 && files[0] == float64(77) {
				foundWriteAtt = true
			}
		}
	}
	if !foundEditAtt || !foundWriteAtt {
		t.Errorf("expected attachment 77 propagated (edit=%v write=%v), seen=%+v", foundEditAtt, foundWriteAtt, *seen)
	}
}

func TestBlockCreatedResponseFallbacks(t *testing.T) {
	// Nested block only (top-level id/type omitted) in blockAdd.
	// Only the nested block is set: the top-level id and type stay zero.
	section := v3fake.Block(510, 1)
	section.Type = apiv3.BlockTypeSection
	nested := apiv3.BlockCreatedResponse{Block: section}
	gNested, _ := fakeOperations(nested, nil)
	outNested, err := gNested.block(A{
		"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7),
		"section": grammar.Str("Overview"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if outNested.Text != "ok section #510 v1 · deck #7 · position 2 · thread 88" {
		t.Errorf("unexpected nested BlockCreatedResponse output: %q", outNested.Text)
	}

	// Bare top-level BlockResponse (no nested block object) in depositPanels preserves panel ID.
	// A bare BlockResponse at the BlockCreatedResponse route carries "panel",
	// which that type lacks: it stays a literal, with "panel" unserved.
	barePanel := pyjson.O("id", int64(511), "version", int64(1), "position", int64(3), "panel", int64(500), "round", int64(2))
	gBare, _ := fakeOperations(v3fake.Unserved(barePanel, "panel"), nil)
	dp, err := gBare.depositPanels("88", "7", panelDeposit{text: "Body"})
	if err != nil {
		t.Fatal(err)
	}
	if dp.round != 2 || dp.lastID != "511" || len(dp.labels) != 1 || dp.labels[0] != "7.3" {
		t.Errorf("unexpected depositPanels fallback result: %+v", dp)
	}
}

func TestLegacyAudienceDisplayAndIsOriginFallbacks(t *testing.T) {
	sv, _ := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		switch {
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/documents":
			return jsonResp(201, map[string]any{
				"id":              15,
				"title":           "Plan",
				"audience":        "human",
				"audience_human":  "Hugo",
				"audience_reason": "human_in_thread",
				"display":         "large",
			})
		case rec.Method == "GET" && strings.HasPrefix(rec.Path, "/api/v3/threads/42/decks"):
			if rec.Path == "/api/v3/threads/42/decks/20" {
				return jsonResp(200, map[string]any{
					"id":               20,
					"title":            "Origin Omitted",
					"state":            "ready",
					"origin_thread_id": 9,
					"attached_count":   1,
					"blocks":           []any{},
				})
			}
			return jsonResp(200, map[string]any{
				"items": []any{
					map[string]any{
						"id":               20,
						"title":            "Origin Omitted",
						"state":            "ready",
						"origin_thread_id": 9,
						"attached_count":   1,
					},
					map[string]any{
						"id":                    21,
						"title":                 "Origin False",
						"state":                 "ready",
						"is_origin":             false,
						"origin_thread_id":      9,
						"effective_access_mode": "read",
					},
				},
			})
		}
		return jsonResp(404, map[string]any{"error": "not_found"})
	})

	body := "Document body"
	resDep := runCLI(t, sv, []string{"deposit", "42", "--title", "Plan"}, &body)
	if code, _ := pyjson.Int(resDep.Get("code")); code != grammar.OK {
		t.Fatalf("deposit failed: %s", resDep.Get("output"))
	}
	depOut := s(resDep.Get("output"))
	for _, want := range []string{"· large", "for Hugo (they are in the thread; for an agent note: --note)"} {
		if !strings.Contains(depOut, want) {
			t.Errorf("expected %q in deposit output:\n%s", want, depOut)
		}
	}

	resList := runCLI(t, sv, []string{"doc", "42"}, nil)
	if code, _ := pyjson.Int(resList.Get("code")); code != grammar.OK {
		t.Fatalf("doc list failed: %s", resList.Get("output"))
	}
	listOut := s(resList.Get("output"))
	if !strings.Contains(listOut, `"Origin Omitted"`) || !strings.Contains(listOut, "+1 thread") || strings.Contains(listOut, `"Origin Omitted" · draft · to decide · round 1 · 0 blocks · Odea · from thread #9`) {
		t.Errorf("absent is_origin should not mark as attached-from-other-thread:\n%s", listOut)
	}
	if !strings.Contains(listOut, `"Origin False"`) || !strings.Contains(listOut, "from thread #9 · read-only") {
		t.Errorf("explicit is_origin:false should mark from thread #9 · read-only:\n%s", listOut)
	}

	resRead := runCLI(t, sv, []string{"doc", "42", "20"}, nil)
	if code, _ := pyjson.Int(resRead.Get("code")); code != grammar.OK {
		t.Fatalf("doc read failed: %s", resRead.Get("output"))
	}
	if strings.Contains(s(resRead.Get("output")), "attached from thread #9") {
		t.Errorf("absent is_origin must not emit attached-from line:\n%s", resRead.Get("output"))
	}
}

func TestBlockVersionsItemsAndPositionFallback(t *testing.T) {
	// The first version stays a literal: its position is absent, which the
	// test reads as absent (a typed version always carries "position").
	raw := v3fake.Reply(t, "GET /api/v3/threads/88/blocks/412/versions", pyjson.O(
		"block", v3fake.Block(412, 2),
		"items", []any{
			v3fake.BlockVersion(2, apiv3.BlockVersionEdit, "2026-12-01T10:00:00Z", "v2"),
			pyjson.O("version", int64(1), "operation", "add", "at", "2026-12-01T09:00:00Z", "content", "v1"),
		},
	))
	g, _ := fakeOperations(raw, nil)
	out, err := g.block(A{"operation": grammar.Str("read"), "thread": grammar.Int64(88), "n": grammar.Int64(412), "versions": grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "v2 · edit · Odea · ") || !strings.Contains(out.Text, "· position 0") {
		t.Errorf("expected explicit position 0 on items fallback:\n%s", out.Text)
	}
	if strings.Contains(out.Text, "v1 · add · Odea · 10:00 · position") {
		t.Errorf("absent position must not render position 0:\n%s", out.Text)
	}
}

func TestDecodeContentValueOptionalNullAndCoercion(t *testing.T) {
	var gw apiv3.GatewayResponse
	raw := `{"id":"bad","listening":"yes","name":123,"code":null,"link":"https://x"}`
	if err := decodeContentValue([]byte(raw), &gw); err != nil {
		t.Fatal(err)
	}
	if gw.ID != 0 {
		t.Errorf("expected strict int rejection for string id, got %d", gw.ID)
	}
	if gw.Listening {
		t.Errorf("expected bool false for non-true string, got true")
	}
	if gw.Name != "123" {
		t.Errorf("expected scalar int coerced to string \"123\", got %q", gw.Name)
	}
	if !gw.Code.IsSet() || gw.Code.Ptr() != nil {
		t.Errorf("expected explicit null OptionalNull, got %+v", gw.Code)
	}
	if gw.Doc.IsSet() {
		t.Errorf("expected absent OptionalNull for doc, got %+v", gw.Doc)
	}
	if p := gw.Link.Ptr(); p == nil || *p != "https://x" {
		t.Errorf("expected link value, got %+v", gw.Link)
	}
}
