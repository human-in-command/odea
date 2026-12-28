package content

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// The tests of this file prove that the typed responses of the remark and block
// routes write the same bytes as the maps they replaced. Each "before" value is
// the map literal the handler built, copied as it was; both go through WriteJSON.

func wireBytes(t *testing.T, v any) string {
	t.Helper()
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, 200, v)
	return rec.Body.String()
}

func assertSameWire(t *testing.T, name string, before, after any) {
	t.Helper()
	if b, a := wireBytes(t, before), wireBytes(t, after); b != a {
		t.Errorf("%s: JSON changed\nbefore: %s\n after: %s", name, b, a)
	}
}

// formerParseRawJSONOrNil is the decoder the anchor went through before storedJSON.
func formerParseRawJSONOrNil(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// formerDeckRemarkAnchor is deckRemarkAnchor before it was typed.
func formerDeckRemarkAnchor(anchorRaw []byte, anchorVer, blockVersion *int) (any, any) {
	if len(anchorRaw) == 0 {
		return nil, nil
	}
	var parsed map[string]any
	if json.Unmarshal(anchorRaw, &parsed) != nil || len(parsed) == 0 {
		return nil, nil
	}
	if anchorVer != nil && blockVersion != nil && *anchorVer != *blockVersion {
		return parsed, "modified"
	}
	return parsed, "intact"
}

// storedAnchors are stored anchor values: unsorted keys, spacing, HTML and
// non-ASCII text, numbers, and the null, empty and invalid edge cases.
var storedAnchors = []string{
	"", "null", "{}", "[]", `"text"`, "42", "not json", `{"quote":`,
	`{ "quote" : "a <b>&</b> é", "before": "x", "after":"y", "offset": 12.50, "n": null }`,
	`{"z":{"b":[1,2,{"y":true,"x":false}],"a":"\u003c"},"a":1e3}`,
}

func TestStoredJSONMatchesFormerDecodedValue(t *testing.T) {
	t.Parallel()
	for _, raw := range storedAnchors {
		assertSameWire(t, "anchor "+strconv.Quote(raw),
			map[string]any{"anchor": formerParseRawJSONOrNil([]byte(raw))},
			struct {
				Anchor json.RawMessage `json:"anchor"`
			}{httpx.StoredJSON([]byte(raw))})
	}
}

func TestDeckRemarkAnchorMatchesFormer(t *testing.T) {
	t.Parallel()
	one, two := 1, 2
	versions := [][2]*int{{nil, nil}, {&one, nil}, {&one, &one}, {&one, &two}}
	for _, raw := range storedAnchors {
		for _, v := range versions {
			bAnchor, bState := formerDeckRemarkAnchor([]byte(raw), v[0], v[1])
			aAnchor, aState := deckRemarkAnchor([]byte(raw), v[0], v[1])
			assertSameWire(t, "deck anchor "+strconv.Quote(raw),
				map[string]any{"anchor": bAnchor, "anchor_state": bState},
				struct {
					Anchor      json.RawMessage           `json:"anchor"`
					AnchorState *domain.RemarkAnchorState `json:"anchor_state"`
				}{aAnchor, aState})
		}
	}
}

func goldenAuthor() domain.ActorIdentity {
	return domain.ActorIdentity{AgentID: 1, Name: "agent-a", Machine: "m1", AgentType: "claude", SessionCode: "s1"}
}

func TestDeckRemarkListWireUnchanged(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 10, 0, 0, 123, time.UTC)
	resolvedAt := at.Add(time.Hour)
	ver := 2
	raw := []byte(`{"quote":"x <y>","before":"a"}`)
	anchorObj, anchorState := formerDeckRemarkAnchor(raw, &ver, goldenI64Int(3))
	anchor, state := deckRemarkAnchor(raw, &ver, goldenI64Int(3))
	beforeItems := []map[string]any{
		{"id": int64(7), "block": goldenI64(30), "block_id": goldenI64(30), "thread_id": int64(20), "body": "Fix [[thread:5|x]]",
			"author": httpx.ActorIdentityToJSON(goldenAuthor()), "created_at": at.UTC().Format(time.RFC3339Nano),
			"anchor": anchorObj, "anchor_version": &ver, "anchor_state": anchorState,
			"resolved_at": httpx.TimeTextOrNil(&resolvedAt), "resolved_by": "louis"},
		{"id": int64(8), "block": (*int64)(nil), "block_id": (*int64)(nil), "thread_id": int64(21), "body": "",
			"author": httpx.ActorIdentityToJSON(goldenAuthor()), "created_at": at.UTC().Format(time.RFC3339Nano),
			"anchor": nil, "anchor_version": (*int)(nil), "anchor_state": nil,
			"resolved_at": httpx.TimeTextOrNil(nil), "resolved_by": httpx.DerefStrPtr(nil)},
	}
	afterItems := []deckRemarkItem{
		{ID: 7, Block: goldenI64(30), BlockID: goldenI64(30), ThreadID: 20, Body: "Fix [[thread:5|x]]",
			Author: httpx.ActorIdentityToJSON(goldenAuthor()), CreatedAt: at.UTC().Format(time.RFC3339Nano),
			Anchor: anchor, AnchorVersion: &ver, AnchorState: state,
			ResolvedAt: httpx.TimeTextOrNil(&resolvedAt), ResolvedBy: "louis"},
		{ID: 8, ThreadID: 21, Author: httpx.ActorIdentityToJSON(goldenAuthor()), CreatedAt: at.UTC().Format(time.RFC3339Nano),
			ResolvedAt: httpx.TimeTextOrNil(nil), ResolvedBy: httpx.DerefStrPtr(nil)},
	}
	beforeRefs, afterRefs := goldenRefs()
	assertSameWire(t, "page with more and refs",
		map[string]any{"items": beforeItems, "total": 5, "has_more": true, "next_cursor": "8", "refs": beforeRefs},
		deckRemarkListResponse{Items: afterItems, Total: 5, HasMore: true, NextCursor: httpx.PtrOf("8"), Refs: afterRefs})
	assertSameWire(t, "empty page",
		map[string]any{"items": make([]map[string]any, 0), "total": 0, "has_more": false, "next_cursor": nil},
		deckRemarkListResponse{Items: make([]deckRemarkItem, 0)})
}

func goldenI64Int(v int) *int { return &v }

func TestRemarkWritesWireUnchanged(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 10, 0, 0, 5, time.UTC)
	author := goldenAuthor()
	author.SessionID = goldenI64(9)
	for _, woken := range [][]string{{}, {"agent-a"}} {
		assertSameWire(t, "global remark",
			map[string]any{
				"remark": map[string]any{
					"id": int64(11), "block": nil, "block_id": nil, "round": 3, "body": "Hello",
					"by": httpx.ActorIdentityToJSON(author), "author": httpx.ActorIdentityToJSON(author),
					"at": now.Format(time.RFC3339Nano), "created_at": now.Format(time.RFC3339Nano),
					"anchor": nil, "anchor_version": nil, "anchor_state": nil, "resolved_at": nil, "resolved_by": nil,
				},
				"document_id": int64(4),
				"woken":       woken,
			},
			globalRemarkCreatedResponse{DocumentID: 4, Woken: woken, Remark: globalRemarkResponse{
				ID: 11, Round: 3, Body: "Hello", By: httpx.ActorIdentityToJSON(author), Author: httpx.ActorIdentityToJSON(author),
				At: now.Format(time.RFC3339Nano), CreatedAt: now.Format(time.RFC3339Nano),
			}})
	}

	rm := domain.BlockRemark{ID: 12, BlockID: goldenI64(30), Round: 1, Body: "B", Author: author, At: now,
		Anchor: []byte(`{"quote":"q"}`), AnchorVersion: goldenI64Int(1), ReplyTo: goldenI64(10)}
	plain := map[string]any{"block_id": int64(30), "remark": remarkToJSON(rm), "woken": []string{}}
	assertSameWire(t, "block remark", plain,
		blockRemarkCreatedResponse{BlockID: 30, Remark: remarkToJSON(rm), Woken: []string{}})
	for _, resumed := range []bool{false, true} {
		reply := map[string]any{"block_id": int64(30), "remark": remarkToJSON(rm), "woken": []string{"x"},
			"replies_to": int64(10), "anchor_resumed": resumed}
		assertSameWire(t, "block remark reply", reply,
			blockRemarkCreatedResponse{BlockID: 30, Remark: remarkToJSON(rm), Woken: []string{"x"}, RepliesTo: goldenI64(10), AnchorResumed: &resumed})
	}
	for _, already := range []bool{false, true} {
		assertSameWire(t, "resolution",
			map[string]any{"remark": remarkToJSON(rm), "already": already},
			remarkResolutionResponse{Remark: remarkToJSON(rm), Already: already})
	}
}

func TestBlockResponsesWireUnchanged(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	blk := goldenBlock()
	blkJSON := BlockToJSON(blk)
	before := []map[string]any{
		{"version": 2, "operation": "edit", "content": strPtr("Hi"), "attachment": (*int64)(nil), "piece_id": (*int64)(nil),
			"caption": (*string)(nil), "position": 3, "archived": false, "status": strPtr("kept"), "proposal": goldenI64(6),
			"by": httpx.ActorIdentityToJSON(goldenAuthor()), "at": at.Format(time.RFC3339Nano)},
		{"version": 1, "operation": "add", "content": (*string)(nil), "attachment": goldenI64(5), "piece_id": goldenI64(5),
			"caption": strPtr("c"), "position": 1, "archived": true, "status": (*string)(nil), "proposal": (*int64)(nil),
			"by": httpx.ActorIdentityToJSON(goldenAuthor()), "at": at.Format(time.RFC3339Nano)},
	}
	after := []blockVersionItem{
		{Version: 2, Operation: domain.BlockVersionEdit, Content: strPtr("Hi"), Position: 3, Status: strPtr("kept"), Proposal: goldenI64(6),
			By: httpx.ActorIdentityToJSON(goldenAuthor()), At: at.Format(time.RFC3339Nano)},
		{Version: 1, Operation: domain.BlockVersionAdd, Attachment: goldenI64(5), PieceID: goldenI64(5), Caption: strPtr("c"), Position: 1, Archived: true,
			By: httpx.ActorIdentityToJSON(goldenAuthor()), At: at.Format(time.RFC3339Nano)},
	}
	assertSameWire(t, "versions",
		map[string]any{"block": blkJSON, "versions": before, "items": before, "total": len(before)},
		blockVersionsResponse{Block: blkJSON, Versions: after, Items: after, Total: len(after)})
	emptyBefore, emptyAfter := make([]map[string]any, 0), make([]blockVersionItem, 0)
	assertSameWire(t, "no versions",
		map[string]any{"block": blkJSON, "versions": emptyBefore, "items": emptyBefore, "total": 0},
		blockVersionsResponse{Block: blkJSON, Versions: emptyAfter, Items: emptyAfter})

	assertSameWire(t, "block created",
		map[string]any{"id": blk.ID, "document_id": blk.DeckID, "type": blk.Type, "position": blk.Position,
			"round": blk.Round, "version": blk.Version, "block": blkJSON, "human_sees_change_now": false, "warnings": []domain.DeckWarning{}},
		blockCreatedResponse{ID: blk.ID, DocumentID: blk.DeckID, Type: domain.BlockType(blk.Type), Position: blk.Position,
			Round: blk.Round, Version: blk.Version, Block: blkJSON, Warnings: []domain.DeckWarning{}})
	for _, woken := range [][]string{{}, {"agent-a"}} {
		assertSameWire(t, "block status",
			map[string]any{"block": blkJSON, "woken": woken},
			blockChangedResponse{Block: blkJSON, Woken: woken})
		prop := proposalDetailResponse{ID: 6, Operation: "edit"}
		assertSameWire(t, "block corrected",
			map[string]any{"proposal": prop, "block": blkJSON, "woken": woken},
			blockCorrectedResponse{Proposal: prop, Block: blkJSON, Woken: woken})
	}
}

// goldenRefs builds the refs object the former maps made, and its typed twin,
// for every kind: a thread, two messages (with and without a date), a document,
// a deck under its id and its thread-scoped key.
func goldenRefs() (map[string]any, *httpx.TextRefsResponse) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 7, time.UTC)
	msgWithDate := map[string]any{"thread_id": int64(5), "thread_title": "T <5>", "author": "agent-a"}
	msgWithDate["created_at"] = created.UTC().Format(time.RFC3339Nano)
	doc := map[string]any{"thread_id": int64(5), "thread_title": "T <5>", "title": "Plan & co"}
	before := map[string]any{
		"threads":   map[string]map[string]any{"5": {"title": "T <5>"}},
		"messages":  map[string]map[string]any{"9": msgWithDate, "10": {"thread_id": int64(5), "thread_title": "T <5>", "author": "b"}},
		"documents": map[string]map[string]any{"3": doc},
		"decks":     map[string]map[string]any{"4": doc, "5/4": doc},
	}
	tdoc := httpx.TextRefDocument{ThreadID: 5, ThreadTitle: "T <5>", Title: "Plan & co"}
	after := &httpx.TextRefsResponse{
		Threads: map[string]httpx.TextRefThread{"5": {Title: "T <5>"}},
		Messages: map[string]httpx.TextRefMessage{
			"9":  {ThreadID: 5, ThreadTitle: "T <5>", Author: "agent-a", CreatedAt: httpx.TimeTextOrNil(&created)},
			"10": {ThreadID: 5, ThreadTitle: "T <5>", Author: "b", CreatedAt: httpx.TimeTextOrNil(nil)},
		},
		Documents: map[string]httpx.TextRefDocument{"3": tdoc},
		Decks:     map[string]httpx.TextRefDocument{"4": tdoc, "5/4": tdoc},
	}
	return before, after
}

func TestTextRefsWireUnchanged(t *testing.T) {
	t.Parallel()
	before, after := goldenRefs()
	assertSameWire(t, "all kinds", before, after)
	// A kind without a target is absent, not an empty object.
	assertSameWire(t, "threads only",
		map[string]any{"threads": map[string]map[string]any{"1": {"title": ""}}},
		&httpx.TextRefsResponse{Threads: map[string]httpx.TextRefThread{"1": {}}, Messages: map[string]httpx.TextRefMessage{},
			Documents: map[string]httpx.TextRefDocument{}, Decks: map[string]httpx.TextRefDocument{}})
}

// TestTextRefsAddKeysDecks pins how a deck is filed: under "thread/id" for each
// thread, and under its id, which the origin thread wins whatever the row order.
func TestTextRefsAddKeysDecks(t *testing.T) {
	t.Parallel()
	refs := httpx.NewTextRefs()
	if !refs.Empty() {
		t.Fatal("new refs must be empty")
	}
	httpx.AddTextRef(refs, 1, httpx.TextRefRow{Kind: "deck", Id: 4, ThreadID: 8, Title: "Shared", ThreadTitle: "Other"})
	httpx.AddTextRef(refs, 1, httpx.TextRefRow{Kind: "deck_origin", Id: 4, ThreadID: 5, Title: "Shared", ThreadTitle: "Origin"})
	httpx.AddTextRef(refs, 1, httpx.TextRefRow{Kind: "deck", Id: 4, ThreadID: 9, Title: "Shared", ThreadTitle: "Third"})
	if got := refs.Decks["4"].ThreadID; got != 5 {
		t.Fatalf("deck 4 under its id = thread %d, want the origin thread 5", got)
	}
	for _, k := range []string{"8/4", "5/4", "9/4"} {
		if _, ok := refs.Decks[k]; !ok {
			t.Fatalf("missing scoped deck key %s", k)
		}
	}
	httpx.AddTextRef(refs, 1, httpx.TextRefRow{Kind: "unknown", Id: 1})
	if len(refs.Threads)+len(refs.Messages)+len(refs.Documents) != 0 {
		t.Fatal("an unknown kind must be ignored")
	}
}
