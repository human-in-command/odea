package memory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
	"odea/shared/apiv3"
)

// memorySeed is a session and the threads around it: one it is in, one open to
// all, one on invitation.
type memorySeed struct {
	*testserver.W3Harness
	session                map[string]string
	agentID                int64
	mine, open, invitation int64
	at                     time.Time
}

func seedMemorySearch(t *testing.T) *memorySeed {
	t.Helper()
	h := testserver.SetupW3Harness(t)
	_, code, agentID := h.DeclareSession(t, "seeker")
	s := &memorySeed{
		W3Harness:  h,
		session:    h.SessionHeaders(code),
		agentID:    agentID,
		mine:       h.OpenThread(t, "Thread of the session", 0, "seeker@workstation"),
		open:       h.OpenThread(t, "Thread open to all", 0),
		invitation: h.OpenThread(t, "Thread on invitation", 0),
		at:         h.Clk.Now().Add(-24 * time.Hour),
	}
	// A personal thread opens free unless told otherwise.
	s.exec(t, `UPDATE threads SET access = 'free' WHERE id = $1`, s.open)
	s.exec(t, `UPDATE threads SET access = 'invitation' WHERE id = $1`, s.invitation)
	return s
}

func (s *memorySeed) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (s *memorySeed) insert(t *testing.T, sql string, args ...any) (id int64) {
	t.Helper()
	if err := s.Pool.QueryRow(context.Background(), sql+` RETURNING id`, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return id
}

// message writes a message one minute after the previous one.
func (s *memorySeed) message(t *testing.T, threadID int64, content string) int64 {
	t.Helper()
	s.at = s.at.Add(time.Minute)
	return s.insert(t, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, $5)`, threadID, s.OwnerUserID, s.agentID, content, s.at)
}

func (s *memorySeed) document(t *testing.T, threadID int64, title, state, content string) (deckID, blockID int64) {
	t.Helper()
	deckID = s.insert(t, `INSERT INTO decks (thread_id, title, owner_agent, state) VALUES ($1, $2, $3, $4)`,
		threadID, title, s.agentID, state)
	blockID = s.insert(t, `INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, 1, 'text', $3, 1, $4, $4, $4)`, deckID, threadID, content, s.agentID)
	return deckID, blockID
}

func (s *memorySeed) search(t *testing.T, headers map[string]string, params url.Values) (apiv3.MemorySearchResponse, string) {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, s.Srv, http.MethodGet, apiv3.MemorySearchPath+"?"+params.Encode(), nil, headers)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var out apiv3.MemorySearchResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return out, string(raw)
}

func foundIDs(out apiv3.MemorySearchResponse, kind apiv3.MemoryResultKind) []int64 {
	ids := []int64{}
	for _, r := range out.Results {
		if r.Kind == kind {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

func wantFound(t *testing.T, what string, out apiv3.MemorySearchResponse, kind apiv3.MemoryResultKind, want ...int64) {
	t.Helper()
	if got := foundIDs(out, kind); !slices.Equal(got, append([]int64{}, want...)) {
		t.Errorf("%s: %s found = %v, want %v", what, kind, got, want)
	}
}

func TestMemorySearchShowsMessagesAsReadWouldIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	before := s.message(t, s.mine, "zebra before the read point")
	visible := s.message(t, s.mine, "Le ZÈBRA est là")
	hidden := s.message(t, s.mine, "zebra hidden")
	deleted := s.message(t, s.mine, "zebra deleted")
	s.exec(t, `UPDATE messages SET archived_at = now() WHERE id = $1`, hidden)
	s.exec(t, `UPDATE messages SET deleted_at = now(), deleted_reason = 'test' WHERE id = $1`, deleted)
	s.insert(t, `INSERT INTO messages (thread_id, owner_user_id, kind, content) VALUES ($1, $2, 'system', 'zebra system line')`, s.mine, s.OwnerUserID)
	s.exec(t, `UPDATE thread_participants SET reads_from = $1 WHERE thread_id = $2 AND agent_id = $3`, visible, s.mine, s.agentID)
	first, second := s.message(t, s.open, "zebra one"), s.message(t, s.open, "zebra two")
	secret := s.message(t, s.invitation, "zebra invitation")

	out, raw := s.search(t, s.session, url.Values{"q": {"zebra"}})
	wantFound(t, "session", out, apiv3.MemoryResultKindMessage, visible)
	if len(out.Joinable) != 1 || out.Joinable[0].ThreadID != s.open || out.Joinable[0].Matches != 2 {
		t.Errorf("joinable = %+v, want the open thread with 2 matches", out.Joinable)
	}
	for _, leaked := range []string{"zebra one", "invitation", "before the read point"} {
		if strings.Contains(raw, leaked) {
			t.Errorf("the answer holds %q: %s", leaked, raw)
		}
	}
	// Naming the thread changes nothing: it must look like a search without result.
	out, _ = s.search(t, s.session, url.Values{"q": {"zebra"}, "thread": {fmt.Sprint(s.invitation)}})
	if len(out.Results) != 0 || len(out.Joinable) != 0 {
		t.Errorf("invitation thread named: %+v", out)
	}

	out, _ = s.search(t, s.OpHeaders, url.Values{"q": {"zebra"}})
	wantFound(t, "human", out, apiv3.MemoryResultKindMessage, secret, second, first, visible, before)
	if len(out.Joinable) != 0 {
		t.Errorf("human: joinable = %+v", out.Joinable)
	}
}

func TestMemorySearchDocumentsIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	shared, _ := s.document(t, s.invitation, "Shared plan", "ready", "zebra in a shared document")
	s.exec(t, `INSERT INTO deck_threads (deck_id, thread_id) VALUES ($1, $2)`, shared, s.mine)
	titled, _ := s.document(t, s.mine, "Zebra by title", "ready", "nothing here")
	draft, _ := s.document(t, s.mine, "Draft", "draft", "zebra in a draft")
	revised, _ := s.document(t, s.mine, "Revised", "draft", "zebra not delivered yet")
	s.exec(t, `UPDATE decks SET round = 2 WHERE id = $1`, revised)
	archived, _ := s.document(t, s.mine, "Archived", "ready", "zebra archived")
	s.exec(t, `UPDATE decks SET archived_at = now() WHERE id = $1`, archived)
	_, block := s.document(t, s.mine, "Archived block", "ready", "zebra in an archived block")
	s.exec(t, `UPDATE blocks SET archived_at = now() WHERE id = $1`, block)
	s.document(t, s.invitation, "Private", "ready", "zebra on invitation")

	out, raw := s.search(t, s.session, url.Values{"q": {"zebra"}, "in": {"documents"}})
	got := foundIDs(out, apiv3.MemoryResultKindDocument)
	slices.Sort(got)
	if want := []int64{shared, titled, draft, revised}; !slices.Equal(got, want) {
		t.Errorf("session: documents = %v, want %v", got, want)
	}
	for _, r := range out.Results {
		if r.ThreadID != s.mine {
			t.Errorf("document %d shown under thread %d", r.ID, r.ThreadID)
		}
	}
	if strings.Contains(raw, "on invitation") {
		t.Errorf("the answer cites the thread the session cannot read: %s", raw)
	}
	out, _ = s.search(t, s.OpHeaders, url.Values{"q": {"zebra"}, "in": {"documents"}, "thread": {fmt.Sprint(s.mine)}})
	if got := foundIDs(out, apiv3.MemoryResultKindDocument); slices.Contains(got, draft) || slices.Contains(got, revised) || len(got) != 2 {
		t.Errorf("human: documents = %v, want the shared and the titled ones, without the drafts %d and %d", got, draft, revised)
	}
}

func TestMemorySearchFindsPathsIdentifiersAndThreadsIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	path := s.message(t, s.mine, "Regarde a/b.go, puis `server/internal/app/memory/search.go`.")
	ident := s.message(t, s.mine, "La colonne session_id manque")
	s.exec(t, `UPDATE threads SET goal = 'Ship the giraffe', conclusion = 'The okapi was kept' WHERE id = $1`, s.mine)
	for query, want := range map[string]int64{
		"a/b.go":                               path,
		"server/internal/app/memory/search.go": path,
		"session_id":                           ident,
		"colonnes":                             0,
		"colon":                                ident,
		`"colonne session_id"`:                 ident,
		`"session colonne"`:                    0,
	} {
		out, _ := s.search(t, s.session, url.Values{"q": {query}, "in": {"messages"}})
		if want == 0 {
			wantFound(t, query, out, apiv3.MemoryResultKindMessage)
			continue
		}
		wantFound(t, query, out, apiv3.MemoryResultKindMessage, want)
	}
	for _, query := range []string{"giraffe", "okapi", "giraffe okapi", "session"} {
		out, _ := s.search(t, s.session, url.Values{"q": {query}, "in": {"threads"}})
		wantFound(t, query, out, apiv3.MemoryResultKindThread, s.mine)
	}
}

func TestMemorySearchDecisionsIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	decide := func(threadID int64, text string) int64 {
		s.at = s.at.Add(time.Minute)
		return s.insert(t, `INSERT INTO decisions (thread_id, kind, text, author_agent, created_at) VALUES ($1, 'decision', $2, $3, $4)`,
			threadID, text, s.agentID, s.at)
	}
	mine, other := decide(s.mine, "Keep the zebra"), decide(s.mine, "Keep the okapi")
	decide(s.open, "zebra of the open thread")
	decide(s.invitation, "zebra on invitation")
	message := s.message(t, s.mine, "zebra")

	out, raw := s.search(t, s.session, url.Values{"q": {"zebra"}})
	wantFound(t, "every kind", out, apiv3.MemoryResultKindDecision, mine)
	wantFound(t, "every kind", out, apiv3.MemoryResultKindMessage, message)
	if strings.Contains(raw, "zebra o") {
		t.Errorf("the answer holds a decision the session cannot read: %s", raw)
	}
	out, _ = s.search(t, s.session, url.Values{"in": {"decisions"}})
	wantFound(t, "no word", out, apiv3.MemoryResultKindDecision, other, mine)
}

func TestMemorySearchPagesLoseNothingIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	var want []int64
	for i := range 5 {
		id := s.message(t, s.mine, "zebra")
		// All within one millisecond: the cursor cannot tell their times apart.
		s.exec(t, `UPDATE messages SET created_at = $2::timestamptz + $3 * interval '100 microseconds' WHERE id = $1`, id, s.Clk.Now(), 5-i)
		want = append([]int64{id}, want...)
	}
	var got []int64
	params := url.Values{"q": {"zebra"}, "in": {"messages"}, "limit": {"2"}}
	for range want {
		out, _ := s.search(t, s.session, params)
		got = append(got, foundIDs(out, apiv3.MemoryResultKindMessage)...)
		if out.Next == "" {
			break
		}
		params.Set("before", out.Next)
	}
	if !slices.Equal(got, want) {
		t.Errorf("pages = %v, want %v", got, want)
	}
}

func TestMemorySearchMarksNothingAsReadIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	s.message(t, s.mine, "zebra")
	receipts := func() (out string) {
		if err := s.Pool.QueryRow(context.Background(),
			`SELECT COALESCE(string_agg(r::text, ';' ORDER BY r::text), '') FROM thread_receipts r`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := receipts()
	for _, headers := range []map[string]string{s.session, s.OpHeaders} {
		s.search(t, headers, url.Values{"q": {"zebra"}})
	}
	if after := receipts(); after != before {
		t.Errorf("receipts changed: %s, then %s", before, after)
	}
}

func TestMemorySearchRefusalsIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	for name, tc := range map[string]struct {
		headers map[string]string
		query   string
		status  int
		code    apiv3.RefusalCode
	}{
		"machine without a session": {s.MachHeaders, "q=zebra", http.StatusForbidden, apiv3.CodeSessionRequired},
		"no word":                   {s.session, "q=%20-%20", http.StatusUnprocessableEntity, apiv3.CodeSearchQueryRequired},
		"unknown scope":             {s.session, "q=zebra&in=files", http.StatusUnprocessableEntity, apiv3.CodeInvalidField},
		"unreadable cursor":         {s.session, "q=zebra&before=1", http.StatusUnprocessableEntity, apiv3.CodeInvalidField},
		"unreadable thread":         {s.session, "q=zebra&thread=x", http.StatusUnprocessableEntity, apiv3.CodeInvalidField},
		"NUL in the address":        {s.session, "q=zebra%00", http.StatusUnprocessableEntity, apiv3.CodeInvalidField},
	} {
		resp, raw := testhttp.RtJSON(t, s.Srv, http.MethodGet, apiv3.MemorySearchPath+"?"+tc.query, nil, tc.headers)
		if resp.StatusCode != tc.status || testhttp.ErrCode(raw) != string(tc.code) {
			t.Errorf("%s: status %d, body %s; want %d %s", name, resp.StatusCode, raw, tc.status, tc.code)
		}
	}
	if out, _ := s.search(t, s.session, url.Values{"in": {"decisions"}}); len(out.Results) != 0 {
		t.Errorf("decisions without a word: %+v", out)
	}
	// Whatever is typed is data for the search, never syntax.
	for _, hostile := range []string{`a' | b:* & !c`, `x/'); DROP TABLE messages;--`, `a/b@c.go`, `\\ <-> "`} {
		s.search(t, s.session, url.Values{"q": {"zebra " + hostile}})
	}
}

func (s *memorySeed) keyRingFor(t *testing.T, keyID string) domain.SecretKeyRing {
	t.Helper()
	raw, ok := s.SecretKeys.Keys[keyID]
	if !ok {
		t.Fatalf("unknown test key %q", keyID)
	}
	ring, err := domain.NewSecretKeyRing(keyID, raw)
	if err != nil {
		t.Fatalf("NewSecretKeyRing(%q): %v", keyID, err)
	}
	return ring
}

func (s *memorySeed) encMessage(t *testing.T, threadID int64, keyID, content string, extraMarks ...int64) int64 {
	t.Helper()
	ring := s.keyRingFor(t, keyID)
	scope := domain.OwnerSearchMarkScope(s.OwnerUserID)
	sealed, err := domain.SealContent(ring, domain.ThreadContentScope("messages", "content", threadID), content)
	if err != nil {
		t.Fatalf("SealContent: %v", err)
	}
	marks, err := domain.SearchMarks(ring, scope, content)
	if err != nil {
		t.Fatalf("SearchMarks: %v", err)
	}
	marks = append(marks, extraMarks...)
	s.at = s.at.Add(time.Minute)
	return s.insert(t, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, content_key_id, search_marks, created_at)
		VALUES ($1, $2, 'message', $3, $4, $5, $6, $7)`, threadID, s.OwnerUserID, s.agentID, sealed.Value, sealed.KeyID, marks, s.at)
}

func (s *memorySeed) encDocument(t *testing.T, threadID int64, keyID, title, state, content string) (deckID, blockID int64) {
	t.Helper()
	ring := s.keyRingFor(t, keyID)
	scope := domain.OwnerSearchMarkScope(s.OwnerUserID)
	sealed, err := domain.SealContent(ring, domain.ThreadContentScope("blocks", "content", threadID), content)
	if err != nil {
		t.Fatalf("SealContent(block): %v", err)
	}
	marks, err := domain.SearchMarks(ring, scope, content)
	if err != nil {
		t.Fatalf("SearchMarks(block): %v", err)
	}
	deckID = s.insert(t, `INSERT INTO decks (thread_id, title, owner_agent, state) VALUES ($1, $2, $3, $4)`,
		threadID, title, s.agentID, state)
	blockID = s.insert(t, `INSERT INTO blocks (deck_id, thread_id, position, type, content, content_key_id, search_marks, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, 1, 'text', $3, $4, $5, 1, $6, $6, $6)`, deckID, threadID, sealed.Value, sealed.KeyID, marks, s.agentID)
	return deckID, blockID
}

func (s *memorySeed) encDecision(t *testing.T, threadID int64, keyID, text string) int64 {
	t.Helper()
	ring := s.keyRingFor(t, keyID)
	scope := domain.OwnerSearchMarkScope(s.OwnerUserID)
	sealed, err := domain.SealContent(ring, domain.ThreadContentScope("decisions", "text", threadID), text)
	if err != nil {
		t.Fatalf("SealContent(decision): %v", err)
	}
	marks, err := domain.SearchMarks(ring, scope, text)
	if err != nil {
		t.Fatalf("SearchMarks(decision): %v", err)
	}
	s.at = s.at.Add(time.Minute)
	return s.insert(t, `INSERT INTO decisions (thread_id, kind, text, content_key_id, search_marks, author_agent, created_at)
		VALUES ($1, 'decision', $2, $3, $4, $5, $6)`, threadID, sealed.Value, sealed.KeyID, marks, s.agentID, s.at)
}

func TestMemorySearchEncryptedAndMixedIntegration(t *testing.T) {
	s := seedMemorySearch(t)
	ownerScope := domain.OwnerSearchMarkScope(s.OwnerUserID)
	activeRing := s.keyRingFor(t, "w3-test")
	zebraMarks, err := domain.SearchMarks(activeRing, ownerScope, "zebra")
	if err != nil {
		t.Fatalf("SearchMarks: %v", err)
	}

	before := s.encMessage(t, s.mine, "w3-former", "zebra before the read point")
	visiblePlain := s.message(t, s.mine, "zebra plain visible")
	visibleFormer := s.encMessage(t, s.mine, "w3-former", "Le ZÈBRA ancien en v1")
	visibleActive := s.encMessage(t, s.mine, "w3-test", "zebra actif en v2")
	s.encMessage(t, s.mine, "w3-test", "elephant collision candidate", zebraMarks...)
	hidden := s.encMessage(t, s.mine, "w3-test", "zebra hidden")
	deleted := s.encMessage(t, s.mine, "w3-test", "zebra deleted")
	s.exec(t, `UPDATE messages SET archived_at = now() WHERE id = $1`, hidden)
	s.exec(t, `UPDATE messages SET deleted_at = now(), deleted_reason = 'test' WHERE id = $1`, deleted)
	s.exec(t, `UPDATE thread_participants SET reads_from = $1 WHERE thread_id = $2 AND agent_id = $3`, visiblePlain, s.mine, s.agentID)
	openEnc := s.encMessage(t, s.open, "w3-test", "zebra open encrypted")
	s.encMessage(t, s.open, "w3-test", "elephant open collision", zebraMarks...)
	secretEnc := s.encMessage(t, s.invitation, "w3-former", "zebra invitation encrypted")

	out, raw := s.search(t, s.session, url.Values{"q": {"zebra"}})
	wantFound(t, "session mixed", out, apiv3.MemoryResultKindMessage, visibleActive, visibleFormer, visiblePlain)
	if len(out.Joinable) != 1 || out.Joinable[0].ThreadID != s.open || out.Joinable[0].Matches != 1 {
		t.Errorf("joinable = %+v, want open thread with 1 verified match", out.Joinable)
	}
	for _, leaked := range []string{"open encrypted", "invitation encrypted", "before the read point", "elephant"} {
		if strings.Contains(raw, leaked) {
			t.Errorf("answer leaked %q: %s", leaked, raw)
		}
	}

	out, _ = s.search(t, s.OpHeaders, url.Values{"q": {"zebra"}})
	wantFound(t, "human mixed", out, apiv3.MemoryResultKindMessage, secretEnc, openEnc, visibleActive, visibleFormer, visiblePlain, before)

	sharedDoc, _ := s.encDocument(t, s.invitation, "w3-former", "Shared encrypted", "ready", "zebra in shared encrypted doc")
	s.exec(t, `INSERT INTO deck_threads (deck_id, thread_id) VALUES ($1, $2)`, sharedDoc, s.mine)
	draftDoc, _ := s.encDocument(t, s.mine, "w3-test", "Encrypted draft", "draft", "zebra in encrypted draft")
	out, _ = s.search(t, s.session, url.Values{"q": {"zebra"}, "in": {"documents"}})
	gotDocs := foundIDs(out, apiv3.MemoryResultKindDocument)
	slices.Sort(gotDocs)
	if want := []int64{sharedDoc, draftDoc}; !slices.Equal(gotDocs, want) {
		t.Errorf("session encrypted docs = %v, want %v", gotDocs, want)
	}
	out, _ = s.search(t, s.OpHeaders, url.Values{"q": {"zebra"}, "in": {"documents"}, "thread": {fmt.Sprint(s.mine)}})
	if got := foundIDs(out, apiv3.MemoryResultKindDocument); !slices.Equal(got, []int64{sharedDoc}) {
		t.Errorf("human encrypted docs = %v, want [%d]", got, sharedDoc)
	}

	pathMsg := s.encMessage(t, s.mine, "w3-test", "Regarde a/b.go, puis `server/internal/app/memory/search.go`.")
	identMsg := s.encMessage(t, s.mine, "w3-former", "La colonne session_id manque")
	subjSealed, err := domain.SealContent(activeRing, domain.ThreadContentScope("threads", "subject", s.mine), "Encrypted thread subject")
	if err != nil {
		t.Fatalf("seal subject: %v", err)
	}
	goalSealed, err := domain.SealContent(activeRing, domain.ThreadContentScope("threads", "goal", s.mine), "Ship the giraffe")
	if err != nil {
		t.Fatalf("seal goal: %v", err)
	}
	concSealed, err := domain.SealContent(activeRing, domain.ThreadContentScope("threads", "conclusion", s.mine), "The okapi was kept")
	if err != nil {
		t.Fatalf("seal conclusion: %v", err)
	}
	threadMarks, err := domain.SearchMarks(activeRing, ownerScope, "Encrypted thread subject", "Ship the giraffe", "The okapi was kept")
	if err != nil {
		t.Fatalf("thread marks: %v", err)
	}
	s.exec(t, `UPDATE threads SET subject = $2, goal = $3, conclusion = $4, content_key_id = $5, search_marks = $6 WHERE id = $1`,
		s.mine, subjSealed.Value, goalSealed.Value, concSealed.Value, subjSealed.KeyID, threadMarks)

	for query, want := range map[string]int64{
		"a/b.go":                               pathMsg,
		"server/internal/app/memory/search.go": pathMsg,
		"session_id":                           identMsg,
		"colonnes":                             0,
		"colon":                                identMsg,
		`"colonne session_id"`:                 identMsg,
		`"session colonne"`:                    0,
	} {
		out, _ := s.search(t, s.session, url.Values{"q": {query}, "in": {"messages"}})
		if want == 0 {
			wantFound(t, query, out, apiv3.MemoryResultKindMessage)
			continue
		}
		wantFound(t, query, out, apiv3.MemoryResultKindMessage, want)
	}
	for _, query := range []string{"giraffe", "okapi", "giraffe okapi"} {
		out, _ := s.search(t, s.session, url.Values{"q": {query}, "in": {"threads"}})
		wantFound(t, query, out, apiv3.MemoryResultKindThread, s.mine)
	}

	decPlain := s.insert(t, `INSERT INTO decisions (thread_id, kind, text, author_agent, created_at) VALUES ($1, 'decision', 'Keep plain zebra', $2, $3)`,
		s.mine, s.agentID, s.at.Add(time.Minute))
	s.at = s.at.Add(time.Minute)
	decFormer := s.encDecision(t, s.mine, "w3-former", "Keep encrypted zebra v1")
	decActive := s.encDecision(t, s.mine, "w3-test", "Keep encrypted zebra v2")
	decSecret := s.encDecision(t, s.invitation, "w3-test", "zebra secret decision")
	out, _ = s.search(t, s.session, url.Values{"q": {"zebra"}, "in": {"decisions"}})
	wantFound(t, "decisions hidden while reads_from > 0", out, apiv3.MemoryResultKindDecision)
	out, _ = s.search(t, s.OpHeaders, url.Values{"q": {"zebra"}, "in": {"decisions"}})
	wantFound(t, "human decisions mixed", out, apiv3.MemoryResultKindDecision, decSecret, decActive, decFormer, decPlain)
	s.exec(t, `UPDATE thread_participants SET reads_from = 0 WHERE thread_id = $1 AND agent_id = $2`, s.mine, s.agentID)
	out, raw = s.search(t, s.session, url.Values{"q": {"zebra"}, "in": {"decisions"}})
	wantFound(t, "decisions mixed", out, apiv3.MemoryResultKindDecision, decActive, decFormer, decPlain)
	if strings.Contains(raw, "secret decision") {
		t.Errorf("decision leaked from invitation thread: %s", raw)
	}
}
