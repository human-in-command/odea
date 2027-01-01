package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	docBlock       = `{"id":501,"document_id":41,"type":"text","position":2,"version":3,"content":"keep \u003c or \u0026 drop 0.00001","status":"to_review","choices":[{"key":"k1","label":"Keep"},{"key":"k2","label":"Redo","resume":true}],"recommended":1,"owner":{"handle":"a@host","name":"a"},"modified_by":{"handle":"a@host","name":"a"},"modified_at":"2001-02-03T10:00:00Z","remarks":[{"id":7,"body":"why \u003e here","author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T11:00:00Z"}],"weight":0.00001}`
	docDeck        = `{"id":41,"title":"A \u003c plan","state":"ready","nature":"decide","round":2,"block_count":2,"owner":{"handle":"a@host","name":"a"},"audience":"human","audience_human":"Pal","pinned_at":"2001-02-03T10:00:00Z","is_origin":true,"attached_count":1,"attached_threads":[{"thread_id":90,"thread_subject":"Other \u0026 co","access_mode":"read"}],"human_state":{"state":"seen","at":"2001-02-03T12:00:00Z"},"human_sees_change_now":true,"global_remarks":[{"id":8,"body":"all \u003c good","author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T11:00:00Z"}],"blocks":[{"id":500,"document_id":41,"type":"section","position":1,"version":1,"heading":"Part \u003c one","description":"about \u0026 more","owner":{"handle":"a@host","name":"a"},"attachment":{"id":9,"name":"a.png","size":2048,"type":"image/png"}},{"id":501,"document_id":41,"type":"text","position":2,"version":3,"content":"keep \u003c or \u0026 drop 0.00001","status":"to_review","choices":[{"key":"k1","label":"Keep"},{"key":"k2","label":"Redo","resume":true}],"recommended":1,"owner":{"handle":"a@host","name":"a"},"modified_by":{"handle":"a@host","name":"a"},"modified_at":"2001-02-03T10:00:00Z","remarks":[{"id":7,"body":"why \u003e here","author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T11:00:00Z"}],"weight":0.00001}],"ratio":1E+2}`
	docDecks       = `{"items":[{"id":41,"title":"A \u003c plan","state":"ready","round":2,"block_count":2,"owner":{"handle":"a@host","name":"a"},"audience":"human","is_origin":true,"attached_count":2,"modified_at":"2001-02-03T10:00:00Z","legacy_document_id":12,"score":0.00001},{"id":42,"title":"Pinned \u0026 kept","state":"draft","nature":"read","block_count":1,"owner":{"handle":"a@host","name":"a"},"is_origin":false,"origin_thread_id":90,"access_mode":"read","pinned_at":"2001-02-03T10:00:00Z"},{"id":43,"title":"Gone","archived_at":"2001-02-03T10:00:00Z"}],"total":3}`
	docDocuments   = `{"items":[{"id":12,"title":"Brief \u003c one","author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T10:00:00Z","version":2,"audience":"agents","score":0.00001},{"id":13,"title":"Pinned","pinned_at":"2001-02-03T10:00:00Z"}]}`
	docDocument    = `{"id":12,"title":"Brief \u003c one","content":"body \u0026 text 0.00001","author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T10:00:00Z","version":2,"audience":"human","audience_human":"Pal","audience_reason":"r \u003e s","display":"large","human_state":{"state":"seen","at":"2001-02-03T12:00:00Z"},"score":0.00001}`
	docReplaced    = `{"id":12,"title":"Brief \u003c two","version":3,"audience":"human","audience_human":"Pal","score":0.00001}`
	docUnchanged   = `{"id":12,"title":"Brief","version":3,"unchanged":true,"score":0.00001}`
	docWritten     = `{"id":41,"title":"New \u003c doc","warnings":[],"score":0.00001}`
	docWarned      = `{"id":41,"title":"New \u003c doc","warnings":[{"code":"long_text","block":501,"message":"too \u003c long"}],"score":0.00001}`
	docReadied     = `{"id":41,"round":2,"warnings":[],"score":0.00001}`
	docAdded       = `{"block":{"id":501,"document_id":41,"type":"text","position":2,"version":3,"content":"keep \u003c or \u0026 drop 0.00001","status":"to_review","choices":[{"key":"k1","label":"Keep"},{"key":"k2","label":"Redo","resume":true}],"recommended":1,"owner":{"handle":"a@host","name":"a"},"modified_by":{"handle":"a@host","name":"a"},"modified_at":"2001-02-03T10:00:00Z","remarks":[{"id":7,"body":"why \u003e here","author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T11:00:00Z"}],"weight":0.00001},"round":2,"warnings":[],"score":0.00001}`
	docFlat        = `{"id":502,"type":"text","version":1,"document_id":41,"position":2,"round":1,"score":0.00001}`
	docEdited      = `{"id":501,"document_id":41,"version":4,"position":1,"round":2,"content":"new \u003c text","warnings":[],"score":0.00001}`
	docRemarked    = `{"block_id":501,"remark":{"id":9,"body":"x"},"woken":["b@host \u0026 co"],"anchor_resumed":false,"rappel":"mind \u003c this","score":0.00001}`
	docResolved    = `{"remark":{"id":9},"score":0.00001}`
	docAlready     = `{"remark":{"id":9},"already":true}`
	docAttached    = `{"document_id":41,"title":"A \u003c plan","origin_thread_id":88,"access_mode":"read","score":0.00001}`
	docFiled       = `{"block":{"id":503,"document_id":41,"version":1,"position":3,"attachment":{"id":9,"name":"note \u003c.txt","size":1}},"line":{"id":600,"grouped":true},"warnings":[],"score":0.00001}`
	docUploaded    = `{"attachment":{"id":9,"name":"note \u003c.txt","size":1,"type":"text/plain","score":0.00001}}`
	docSectioned   = `{"id":504,"type":"section","version":1,"document_id":41,"position":4,"block":{"id":504,"attachment":{"id":9,"name":"note \u003c.txt","size":1}},"note":"a \u003c b","score":0.00001}`
	docDeckMade    = `{"id":41,"title":"Test \u003c plan","display":"large","audience":"agents","pinned_at":"2001-02-03T10:00:00Z","score":0.00001}`
	docArchivedDoc = `{"id":12,"title":"Brief \u003c one","archived_at":"2001-02-03T10:00:00Z","pinned_at":"2001-02-03T10:00:00Z","score":0.00001}`
	docLiveDoc     = `{"id":12,"title":"Brief \u003c one","score":0.00001}`
	docFileState   = `{"id":9,"name":"note \u003c.txt","score":0.00001}`
	docFileAlready = `{"id":9,"name":"n","already":true}`
	docDisplay     = `{"display":"large","score":0.00001}`
	docVersions    = `{"block":{"id":501,"document_id":41,"type":"text","position":2,"version":3,"content":"keep \u003c or \u0026 drop 0.00001","status":"to_review","choices":[{"key":"k1","label":"Keep"},{"key":"k2","label":"Redo","resume":true}],"recommended":1,"owner":{"handle":"a@host","name":"a"},"modified_by":{"handle":"a@host","name":"a"},"modified_at":"2001-02-03T10:00:00Z","remarks":[{"id":7,"body":"why \u003e here","author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T11:00:00Z"}],"weight":0.00001},"versions":[{"version":1,"operation":"create","by":{"handle":"a@host","name":"a"},"at":"2001-02-03T10:00:00Z","position":1,"content":"first \u003c"},{"version":2,"operation":"status","by":{"handle":"a@host","name":"a"},"at":"2001-02-03T11:00:00Z","position":0,"status":"ok","proposal":4,"attachment":9,"caption":"c \u0026 d","archived":true}],"score":0.00001}`
	docOldVersions = `{"block":{"id":501},"items":[{"version":1,"piece":9}]}`
	docRefused     = `{"error":"not_received","why":"unread \u003cmessages\u003e","what_to_do":"read them"}`
	docMissing     = `{"error":"not_found","why":"no such \u003c thing","what_to_do":"list them"}`
	docStale       = `{"error":"stale_version","why":"changed \u003c since","what_to_do":"read again"}`
	docEmpty       = ``
	docNull        = `null`
	docFalse       = `false`
	docNothing     = `{}`
	docList        = `[1]`
	docNoItems     = `{"items":[]}`
)

func TestDocumentCommandsOutputWitness(t *testing.T) {
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	quoted, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		plan                      map[string][]plannedReply
		want                      string
		sent                      []string
	}{
		{"documents", "documents", `{"thread":88}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents": {{200, docDocuments}}},
			"#13 \"Pinned\" · 📌 pinned · Odea · ?\n#12 \"Brief < one\" · a@host · 03/02 11:00 · v2 · note",
			[]string{
				"GET /api/v3/threads/88/documents?limit=200",
			}},
		{"documents json", "documents", `{"thread":88}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents": {{200, docDocuments}}},
			"{\n \"items\": [\n  {\n   \"id\": 12,\n   \"title\": \"Brief < one\",\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"version\": 2,\n   \"audience\": \"agents\",\n   \"score\": 1e-05\n  },\n  {\n   \"id\": 13,\n   \"title\": \"Pinned\",\n   \"pinned_at\": \"2001-02-03T10:00:00Z\"\n  }\n ]\n}",
			[]string{
				"GET /api/v3/threads/88/documents?limit=200",
			}},
		{"no documents", "documents", `{"thread":88,"no_archived":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents": {{200, docEmpty}}},
			"no documents",
			[]string{
				"GET /api/v3/threads/88/documents?limit=200&archived=0",
			}},
		{"no documents json", "documents", `{"thread":88,"no_archived":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents": {{200, docEmpty}}},
			"{}",
			[]string{
				"GET /api/v3/threads/88/documents?limit=200&archived=0",
			}},
		{"documents not an object", "documents", `{"thread":88}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents": {{200, docList}}},
			"refusal connector_error: AttributeError in \"documents\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/threads/88/documents?limit=200",
			}},
		{"document", "document", `{"thread":88,"d":12}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docDocument}}},
			"# Brief < one (document #12 · v2 · a@host · 03/02 11:00 · for Pal)\nbody & text 0.00001",
			[]string{
				"GET /api/v3/threads/88/documents/12",
			}},
		{"document json", "document", `{"thread":88,"d":12}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docDocument}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < one\",\n \"content\": \"body & text 0.00001\",\n \"author\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"created_at\": \"2001-02-03T10:00:00Z\",\n \"version\": 2,\n \"audience\": \"human\",\n \"audience_human\": \"Pal\",\n \"audience_reason\": \"r > s\",\n \"display\": \"large\",\n \"human_state\": {\n  \"state\": \"seen\",\n  \"at\": \"2001-02-03T12:00:00Z\"\n },\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/documents/12",
			}},
		{"document refused", "document", `{"thread":88,"d":12}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{403, docRefused}}},
			"refusal not_received: unread <messages> → read them (odea read 88 --new, then write again)",
			[]string{
				"GET /api/v3/threads/88/documents/12",
			}},
		{"document became a deck", "document", `{"thread":88,"d":12}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{404, docMissing}}, "GET /api/v3/threads/88/decks": {{200, docDecks}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"# A < plan (doc #41 · 📌 pinned · ready · to decide · round 2 · 2 blocks · a@host · for Pal)\nshared in: #90 \"Other & co\" [read-only]\n\ndocument remarks:\n\n── remark #8 · Odea · ?\nall < good\n\n══ 41.1 section · Part < one · v1 · a@host\nabout & more\n[attachment #9 · a.png · image/png]\n\n── 41.2 · v3 · to review · a@host · 03/02 11:00 · choices: Keep | Redo* · 1 remark\nkeep < or & drop 0.00001\n\n── remark #7 · Odea · ?\nwhy > here",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"GET /api/v3/threads/88/decks?limit=200",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"document became a deck json", "document", `{"thread":88,"d":12}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{404, docMissing}}, "GET /api/v3/threads/88/decks": {{200, docDecks}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"title\": \"A < plan\",\n \"state\": \"ready\",\n \"nature\": \"decide\",\n \"round\": 2,\n \"block_count\": 2,\n \"owner\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"audience\": \"human\",\n \"audience_human\": \"Pal\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"is_origin\": true,\n \"attached_count\": 1,\n \"attached_threads\": [\n  {\n   \"thread_id\": 90,\n   \"thread_subject\": \"Other & co\",\n   \"access_mode\": \"read\"\n  }\n ],\n \"human_state\": {\n  \"state\": \"seen\",\n  \"at\": \"2001-02-03T12:00:00Z\"\n },\n \"human_sees_change_now\": true,\n \"global_remarks\": [\n  {\n   \"id\": 8,\n   \"body\": \"all < good\",\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"created_at\": \"2001-02-03T11:00:00Z\"\n  }\n ],\n \"blocks\": [\n  {\n   \"id\": 500,\n   \"document_id\": 41,\n   \"type\": \"section\",\n   \"position\": 1,\n   \"version\": 1,\n   \"heading\": \"Part < one\",\n   \"description\": \"about & more\",\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"attachment\": {\n    \"id\": 9,\n    \"name\": \"a.png\",\n    \"size\": 2048,\n    \"type\": \"image/png\"\n   }\n  },\n  {\n   \"id\": 501,\n   \"document_id\": 41,\n   \"type\": \"text\",\n   \"position\": 2,\n   \"version\": 3,\n   \"content\": \"keep < or & drop 0.00001\",\n   \"status\": \"to_review\",\n   \"choices\": [\n    {\n     \"key\": \"k1\",\n     \"label\": \"Keep\"\n    },\n    {\n     \"key\": \"k2\",\n     \"label\": \"Redo\",\n     \"resume\": true\n    }\n   ],\n   \"recommended\": 1,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_by\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_at\": \"2001-02-03T10:00:00Z\",\n   \"remarks\": [\n    {\n     \"id\": 7,\n     \"body\": \"why > here\",\n     \"author\": {\n      \"handle\": \"a@host\",\n      \"name\": \"a\"\n     },\n     \"created_at\": \"2001-02-03T11:00:00Z\"\n    }\n   ],\n   \"weight\": 1e-05\n  }\n ],\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"GET /api/v3/threads/88/decks?limit=200",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"deposit", "deposit", `{"thread":88,"title":"Brief <1>","display":"large","pin":true,"secret_ok":true}`, "text <&> 0.00001", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents": {{200, docDocument}}},
			"ok document #12 \"Brief < one\" · large · thread 88 · for Pal",
			[]string{
				"POST /api/v3/threads/88/documents?allow_secret_like=true {\"title\":\"Brief <1>\",\"content\":\"text <&> 0.00001\",\"display\":\"large\",\"pinned\":true}",
			}},
		{"deposit json", "deposit", `{"thread":88,"title":"Brief <1>","display":"large","pin":true,"secret_ok":true}`, "text <&> 0.00001", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents": {{200, docDocument}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < one\",\n \"content\": \"body & text 0.00001\",\n \"author\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"created_at\": \"2001-02-03T10:00:00Z\",\n \"version\": 2,\n \"audience\": \"human\",\n \"audience_human\": \"Pal\",\n \"audience_reason\": \"r > s\",\n \"display\": \"large\",\n \"human_state\": {\n  \"state\": \"seen\",\n  \"at\": \"2001-02-03T12:00:00Z\"\n },\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/documents?allow_secret_like=true {\"title\":\"Brief <1>\",\"content\":\"text <&> 0.00001\",\"display\":\"large\",\"pinned\":true}",
			}},
		{"replace", "deposit", `{"thread":88,"replaces":12,"title":"two","pin":true}`, "v3 <", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents/12/version": {{200, docReplaced}}},
			"ok document #12 v3 · thread 88 (Pal will see it modified)",
			[]string{
				"POST /api/v3/threads/88/documents/12/version {\"content\":\"v3 <\",\"title\":\"two\",\"pinned\":true}",
			}},
		{"replace json", "deposit", `{"thread":88,"replaces":12,"title":"two","pin":true}`, "v3 <", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents/12/version": {{200, docReplaced}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < two\",\n \"version\": 3,\n \"audience\": \"human\",\n \"audience_human\": \"Pal\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/documents/12/version {\"content\":\"v3 <\",\"title\":\"two\",\"pinned\":true}",
			}},
		{"replace unchanged", "deposit", `{"thread":88,"replaces":12}`, "v3", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents/12/version": {{200, docUnchanged}}},
			"ok document #12 v3 · thread 88 · unchanged (same title, same text: nothing written)",
			[]string{
				"POST /api/v3/threads/88/documents/12/version {\"content\":\"v3\"}",
			}},
		{"replace unchanged json", "deposit", `{"thread":88,"replaces":12}`, "v3", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents/12/version": {{200, docUnchanged}}},
			"{\n \"id\": 12,\n \"title\": \"Brief\",\n \"version\": 3,\n \"unchanged\": true,\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/documents/12/version {\"content\":\"v3\"}",
			}},
		{"replace a deck", "deposit", `{"thread":88,"replaces":12}`, "new < text", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents/12/version": {{404, docMissing}}, "GET /api/v3/threads/88/decks": {{200, docDecks}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"replacing v3 (a@host, 03/02 11:00)\nok doc #41.2 v4 · round 2 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/documents/12/version {\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks?limit=200",
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"replace a deck json", "deposit", `{"thread":88,"replaces":12}`, "new < text", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/documents/12/version": {{404, docMissing}}, "GET /api/v3/threads/88/decks": {{200, docDecks}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/documents/12/version {\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks?limit=200",
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"display", "display", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/me/display": {{200, docDisplay}}},
			"default display: large",
			[]string{
				"GET /api/v3/me/display",
			}},
		{"display json", "display", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/me/display": {{200, docDisplay}}},
			"{\n \"display\": \"large\",\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/me/display",
			}},
		{"display set", "display", `{"value":"large"}`, "", false,
			map[string][]plannedReply{"PUT /api/v3/me/display": {{200, docDisplay}}},
			"ok default display: large",
			[]string{
				"PUT /api/v3/me/display {\"display\":\"large\"}",
			}},
		{"display set json", "display", `{"value":"large"}`, "", true,
			map[string][]plannedReply{"PUT /api/v3/me/display": {{200, docDisplay}}},
			"{\n \"display\": \"large\",\n \"score\": 1e-05\n}",
			[]string{
				"PUT /api/v3/me/display {\"display\":\"large\"}",
			}},
		{"archive-document", "archive-document", `{"thread":88,"kind":"document","n":12}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docLiveDoc}}, "POST /api/v3/threads/88/documents/12/archive": {{200, docArchivedDoc}}},
			"\"Brief < one\" archived",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/archive",
			}},
		{"archive-document json", "archive-document", `{"thread":88,"kind":"document","n":12}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docLiveDoc}}, "POST /api/v3/threads/88/documents/12/archive": {{200, docArchivedDoc}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < one\",\n \"archived_at\": \"2001-02-03T10:00:00Z\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/archive",
			}},
		{"restore-document", "restore-document", `{"thread":88,"kind":"document","n":12}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docArchivedDoc}}, "POST /api/v3/threads/88/documents/12/restore": {{200, docArchivedDoc}}},
			"\"Brief < one\" restored",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/restore",
			}},
		{"restore-document json", "restore-document", `{"thread":88,"kind":"document","n":12}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docArchivedDoc}}, "POST /api/v3/threads/88/documents/12/restore": {{200, docArchivedDoc}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < one\",\n \"archived_at\": \"2001-02-03T10:00:00Z\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/restore",
			}},
		{"pin-document", "pin-document", `{"thread":88,"kind":"document","n":12}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docLiveDoc}}, "POST /api/v3/threads/88/documents/12/pin": {{200, docArchivedDoc}}},
			"\"Brief < one\" pinned (📌 given to read at handoffs)",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/pin",
			}},
		{"pin-document json", "pin-document", `{"thread":88,"kind":"document","n":12}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docLiveDoc}}, "POST /api/v3/threads/88/documents/12/pin": {{200, docArchivedDoc}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < one\",\n \"archived_at\": \"2001-02-03T10:00:00Z\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/pin",
			}},
		{"unpin-document", "unpin-document", `{"thread":88,"kind":"document","n":12}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docArchivedDoc}}, "POST /api/v3/threads/88/documents/12/unpin": {{200, docArchivedDoc}}},
			"\"Brief < one\" unpinned",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/unpin",
			}},
		{"unpin-document json", "unpin-document", `{"thread":88,"kind":"document","n":12}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/documents/12": {{200, docArchivedDoc}}, "POST /api/v3/threads/88/documents/12/unpin": {{200, docArchivedDoc}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < one\",\n \"archived_at\": \"2001-02-03T10:00:00Z\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/documents/12",
				"POST /api/v3/threads/88/documents/12/unpin",
			}},
		{"archive a deck already archived", "archive-document", `{"thread":88,"kind":"deck","n":41}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docArchivedDoc}}, "POST /api/v3/threads/88/decks/41/archive": {{200, docNothing}}},
			"already archived",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"POST /api/v3/threads/88/decks/41/archive",
			}},
		{"archive a deck already archived json", "archive-document", `{"thread":88,"kind":"deck","n":41}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docArchivedDoc}}, "POST /api/v3/threads/88/decks/41/archive": {{200, docNothing}}},
			"{}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"POST /api/v3/threads/88/decks/41/archive",
			}},
		{"file archive", "file", `{"target":"archive","args":["88","9"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileState}}},
			"file \"note <.txt\" archived",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"file archive json", "file", `{"target":"archive","args":["88","9"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileState}}},
			"{\n \"id\": 9,\n \"name\": \"note <.txt\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"file restore already", "file", `{"target":"restore","args":["88","9"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/restore": {{200, docFileAlready}}},
			"already restored",
			[]string{
				"POST /api/v3/threads/88/attachments/9/restore",
			}},
		{"file restore already json", "file", `{"target":"restore","args":["88","9"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/restore": {{200, docFileAlready}}},
			"{\n \"id\": 9,\n \"name\": \"n\",\n \"already\": true\n}",
			[]string{
				"POST /api/v3/threads/88/attachments/9/restore",
			}},
		{"doc list", "doc", `{"target":"88","args":[]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks": {{200, docDecks}}},
			"#42 \"Pinned & kept\" · 📌 pinned · draft · to read · round 1 · 1 block · a@host · from thread #90 · read-only\n#41 \"A < plan\" · ready · to decide · round 2 · 2 blocks · a@host · for the human · +2 threads\n#43 \"Gone\" (archived) · ready · to decide · round 1 · 0 blocks · Odea",
			[]string{
				"GET /api/v3/threads/88/decks?limit=200",
			}},
		{"doc list json", "doc", `{"target":"88","args":[]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks": {{200, docDecks}}},
			"{\n \"items\": [\n  {\n   \"id\": 41,\n   \"title\": \"A < plan\",\n   \"state\": \"ready\",\n   \"round\": 2,\n   \"block_count\": 2,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"audience\": \"human\",\n   \"is_origin\": true,\n   \"attached_count\": 2,\n   \"modified_at\": \"2001-02-03T10:00:00Z\",\n   \"legacy_document_id\": 12,\n   \"score\": 1e-05\n  },\n  {\n   \"id\": 42,\n   \"title\": \"Pinned & kept\",\n   \"state\": \"draft\",\n   \"nature\": \"read\",\n   \"block_count\": 1,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"is_origin\": false,\n   \"origin_thread_id\": 90,\n   \"access_mode\": \"read\",\n   \"pinned_at\": \"2001-02-03T10:00:00Z\"\n  },\n  {\n   \"id\": 43,\n   \"title\": \"Gone\",\n   \"archived_at\": \"2001-02-03T10:00:00Z\"\n  }\n ],\n \"total\": 3\n}",
			[]string{
				"GET /api/v3/threads/88/decks?limit=200",
			}},
		{"doc list empty", "doc", `{"target":"88","args":[]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks": {{200, docNoItems}}},
			"no documents",
			[]string{
				"GET /api/v3/threads/88/decks?limit=200",
			}},
		{"doc list empty json", "doc", `{"target":"88","args":[]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks": {{200, docNoItems}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/threads/88/decks?limit=200",
			}},
		{"doc read", "doc", `{"target":"88","args":["41"]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"# A < plan (doc #41 · 📌 pinned · ready · to decide · round 2 · 2 blocks · a@host · for Pal)\nshared in: #90 \"Other & co\" [read-only]\n\ndocument remarks:\n\n── remark #8 · Odea · ?\nall < good\n\n══ 41.1 section · Part < one · v1 · a@host\nabout & more\n[attachment #9 · a.png · image/png]\n\n── 41.2 · v3 · to review · a@host · 03/02 11:00 · choices: Keep | Redo* · 1 remark\nkeep < or & drop 0.00001\n\n── remark #7 · Odea · ?\nwhy > here",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc read json", "doc", `{"target":"88","args":["41"]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"title\": \"A < plan\",\n \"state\": \"ready\",\n \"nature\": \"decide\",\n \"round\": 2,\n \"block_count\": 2,\n \"owner\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"audience\": \"human\",\n \"audience_human\": \"Pal\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"is_origin\": true,\n \"attached_count\": 1,\n \"attached_threads\": [\n  {\n   \"thread_id\": 90,\n   \"thread_subject\": \"Other & co\",\n   \"access_mode\": \"read\"\n  }\n ],\n \"human_state\": {\n  \"state\": \"seen\",\n  \"at\": \"2001-02-03T12:00:00Z\"\n },\n \"human_sees_change_now\": true,\n \"global_remarks\": [\n  {\n   \"id\": 8,\n   \"body\": \"all < good\",\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"created_at\": \"2001-02-03T11:00:00Z\"\n  }\n ],\n \"blocks\": [\n  {\n   \"id\": 500,\n   \"document_id\": 41,\n   \"type\": \"section\",\n   \"position\": 1,\n   \"version\": 1,\n   \"heading\": \"Part < one\",\n   \"description\": \"about & more\",\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"attachment\": {\n    \"id\": 9,\n    \"name\": \"a.png\",\n    \"size\": 2048,\n    \"type\": \"image/png\"\n   }\n  },\n  {\n   \"id\": 501,\n   \"document_id\": 41,\n   \"type\": \"text\",\n   \"position\": 2,\n   \"version\": 3,\n   \"content\": \"keep < or & drop 0.00001\",\n   \"status\": \"to_review\",\n   \"choices\": [\n    {\n     \"key\": \"k1\",\n     \"label\": \"Keep\"\n    },\n    {\n     \"key\": \"k2\",\n     \"label\": \"Redo\",\n     \"resume\": true\n    }\n   ],\n   \"recommended\": 1,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_by\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_at\": \"2001-02-03T10:00:00Z\",\n   \"remarks\": [\n    {\n     \"id\": 7,\n     \"body\": \"why > here\",\n     \"author\": {\n      \"handle\": \"a@host\",\n      \"name\": \"a\"\n     },\n     \"created_at\": \"2001-02-03T11:00:00Z\"\n    }\n   ],\n   \"weight\": 1e-05\n  }\n ],\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc read panel", "doc", `{"target":"88","args":["41.2"]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"── 41.2 · v3 · to review · a@host · 03/02 11:00 · choices: Keep | Redo* · 1 remark\nkeep < or & drop 0.00001\n\n── remark #7 · Odea · ?\nwhy > here",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc read panel json", "doc", `{"target":"88","args":["41.2"]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"title\": \"A < plan\",\n \"state\": \"ready\",\n \"nature\": \"decide\",\n \"round\": 2,\n \"block_count\": 2,\n \"owner\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"audience\": \"human\",\n \"audience_human\": \"Pal\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"is_origin\": true,\n \"attached_count\": 1,\n \"attached_threads\": [\n  {\n   \"thread_id\": 90,\n   \"thread_subject\": \"Other & co\",\n   \"access_mode\": \"read\"\n  }\n ],\n \"human_state\": {\n  \"state\": \"seen\",\n  \"at\": \"2001-02-03T12:00:00Z\"\n },\n \"human_sees_change_now\": true,\n \"global_remarks\": [\n  {\n   \"id\": 8,\n   \"body\": \"all < good\",\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"created_at\": \"2001-02-03T11:00:00Z\"\n  }\n ],\n \"blocks\": [\n  {\n   \"id\": 500,\n   \"document_id\": 41,\n   \"type\": \"section\",\n   \"position\": 1,\n   \"version\": 1,\n   \"heading\": \"Part < one\",\n   \"description\": \"about & more\",\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"attachment\": {\n    \"id\": 9,\n    \"name\": \"a.png\",\n    \"size\": 2048,\n    \"type\": \"image/png\"\n   }\n  },\n  {\n   \"id\": 501,\n   \"document_id\": 41,\n   \"type\": \"text\",\n   \"position\": 2,\n   \"version\": 3,\n   \"content\": \"keep < or & drop 0.00001\",\n   \"status\": \"to_review\",\n   \"choices\": [\n    {\n     \"key\": \"k1\",\n     \"label\": \"Keep\"\n    },\n    {\n     \"key\": \"k2\",\n     \"label\": \"Redo\",\n     \"resume\": true\n    }\n   ],\n   \"recommended\": 1,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_by\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_at\": \"2001-02-03T10:00:00Z\",\n   \"remarks\": [\n    {\n     \"id\": 7,\n     \"body\": \"why > here\",\n     \"author\": {\n      \"handle\": \"a@host\",\n      \"name\": \"a\"\n     },\n     \"created_at\": \"2001-02-03T11:00:00Z\"\n    }\n   ],\n   \"weight\": 1e-05\n  }\n ],\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc read no body", "doc", `{"target":"88","args":["41"]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docEmpty}}},
			"#  (doc #0 · ready · to decide · round 1 · 0 blocks · Odea)",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc read no body json", "doc", `{"target":"88","args":["41"]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docEmpty}}},
			"{}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc new", "doc", `{"target":"new","args":["88","New <doc>"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docWarned}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"ok doc #41 \"New < doc\" · draft · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\nwarning: too < long\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/decks {\"title\":\"New <doc>\",\"state\":\"draft\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc new json", "doc", `{"target":"new","args":["88","New <doc>"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docWarned}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"title\": \"New < doc\",\n \"warnings\": [\n  {\n   \"code\": \"long_text\",\n   \"block\": 501,\n   \"message\": \"too < long\"\n  }\n ],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks {\"title\":\"New <doc>\",\"state\":\"draft\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc new ready", "doc", `{"target":"new","args":["88","New <doc>"],"choices":"Keep|Redo*","recommend":1,"ready":true,"section":"Part","question":"Which <one>?"}`, "pick <&> 0.00001", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docWritten}}, "POST /api/v3/threads/88/decks/41/blocks": {{200, docAdded}}, "POST /api/v3/threads/88/decks/41/ready": {{200, docReadied}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"ok doc #41 \"New < doc\" · ready · added section \"Part\", 41.2 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/decks {\"title\":\"New <doc>\",\"state\":\"draft\",\"question\":\"Which <one>?\"}",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"section\",\"content\":\"## Part\"}",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"pick <&> 0.00001\",\"choices\":[{\"label\":\"Keep\",\"resume\":false},{\"label\":\"Redo\",\"resume\":true}],\"recommended\":1}",
				"POST /api/v3/threads/88/decks/41/ready {\"withdraw\":false,\"check_writing\":true,\"confirm\":false}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc new ready json", "doc", `{"target":"new","args":["88","New <doc>"],"choices":"Keep|Redo*","recommend":1,"ready":true,"section":"Part","question":"Which <one>?"}`, "pick <&> 0.00001", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docWritten}}, "POST /api/v3/threads/88/decks/41/blocks": {{200, docAdded}}, "POST /api/v3/threads/88/decks/41/ready": {{200, docReadied}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"title\": \"New < doc\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks {\"title\":\"New <doc>\",\"state\":\"draft\",\"question\":\"Which <one>?\"}",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"section\",\"content\":\"## Part\"}",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"pick <&> 0.00001\",\"choices\":[{\"label\":\"Keep\",\"resume\":false},{\"label\":\"Redo\",\"resume\":true}],\"recommended\":1}",
				"POST /api/v3/threads/88/decks/41/ready {\"withdraw\":false,\"check_writing\":true,\"confirm\":false}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc new no reread", "doc", `{"target":"new","args":["88","New <doc>"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docWarned}}, "GET /api/v3/threads/88/decks/41": {{403, docRefused}}},
			"ok doc #41 \"New < doc\" · draft · thread 88\nWhat the human will see: odea doc 88 41\nwarning: too < long",
			[]string{
				"POST /api/v3/threads/88/decks {\"title\":\"New <doc>\",\"state\":\"draft\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc new no reread json", "doc", `{"target":"new","args":["88","New <doc>"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docWarned}}, "GET /api/v3/threads/88/decks/41": {{403, docRefused}}},
			"{\n \"id\": 41,\n \"title\": \"New < doc\",\n \"warnings\": [\n  {\n   \"code\": \"long_text\",\n   \"block\": 501,\n   \"message\": \"too < long\"\n  }\n ],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks {\"title\":\"New <doc>\",\"state\":\"draft\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc add", "doc", `{"target":"add","args":["88","41"]}`, "more <", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docAdded}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"ok added 41.2 to doc #41 · round 2 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"more <\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc add json", "doc", `{"target":"add","args":["88","41"]}`, "more <", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docAdded}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"block\": {\n  \"id\": 501,\n  \"document_id\": 41,\n  \"type\": \"text\",\n  \"position\": 2,\n  \"version\": 3,\n  \"content\": \"keep < or & drop 0.00001\",\n  \"status\": \"to_review\",\n  \"choices\": [\n   {\n    \"key\": \"k1\",\n    \"label\": \"Keep\"\n   },\n   {\n    \"key\": \"k2\",\n    \"label\": \"Redo\",\n    \"resume\": true\n   }\n  ],\n  \"recommended\": 1,\n  \"owner\": {\n   \"handle\": \"a@host\",\n   \"name\": \"a\"\n  },\n  \"modified_by\": {\n   \"handle\": \"a@host\",\n   \"name\": \"a\"\n  },\n  \"modified_at\": \"2001-02-03T10:00:00Z\",\n  \"remarks\": [\n   {\n    \"id\": 7,\n    \"body\": \"why > here\",\n    \"author\": {\n     \"handle\": \"a@host\",\n     \"name\": \"a\"\n    },\n    \"created_at\": \"2001-02-03T11:00:00Z\"\n   }\n  ],\n  \"weight\": 1e-05\n },\n \"round\": 2,\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"more <\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc add flat answer", "doc", `{"target":"add","args":["88","41"]}`, "more", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docFlat}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"ok added 41.2 to doc #41 · round 1 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"more\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc add flat answer json", "doc", `{"target":"add","args":["88","41"]}`, "more", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docFlat}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 502,\n \"type\": \"text\",\n \"version\": 1,\n \"document_id\": 41,\n \"position\": 2,\n \"round\": 1,\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"more\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc add file", "doc", `{"target":"add","args":["88","41"],"file":["@FILE"],"choices":"Keep|Redo","recommend":2}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/files": {{200, docFiled}}, "PATCH /api/v3/threads/88/blocks/503": {{200, docEdited}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"ok added 41.3 (note.txt) to doc #41 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/decks/41/files?name=note.txt&choices=%5B%7B%22label%22%3A+%22Keep%22%2C+%22resume%22%3A+false%7D%2C+%7B%22label%22%3A+%22Redo%22%2C+%22resume%22%3A+false%7D%5D x",
				"PATCH /api/v3/threads/88/blocks/503 {\"version\":1,\"recommended\":2}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc add file json", "doc", `{"target":"add","args":["88","41"],"file":["@FILE"],"choices":"Keep|Redo","recommend":2}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/files": {{200, docFiled}}, "PATCH /api/v3/threads/88/blocks/503": {{200, docEdited}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/files?name=note.txt&choices=%5B%7B%22label%22%3A+%22Keep%22%2C+%22resume%22%3A+false%7D%2C+%7B%22label%22%3A+%22Redo%22%2C+%22resume%22%3A+false%7D%5D x",
				"PATCH /api/v3/threads/88/blocks/503 {\"version\":1,\"recommended\":2}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc edit", "doc", `{"target":"edit","args":["88","41.2"]}`, "new < text", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"replacing v3 (a@host, 03/02 11:00)\nok doc #41.2 v4 · round 2 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc edit json", "doc", `{"target":"edit","args":["88","41.2"]}`, "new < text", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc edit stale", "doc", `{"target":"edit","args":["88","41.2"]}`, "new < text", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{409, docStale}}, "GET /api/v3/threads/88/blocks/501": {{200, docBlock}}},
			"refusal stale_version: NOT WRITTEN — changed < since\nDiff (server vs your edit, NOT applied):\n- keep < or & drop 0.00001\n+ new < text → nothing was saved; re-read the panel with odea doc 88 41.2, or retry with --force",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/blocks/501",
			}},
		{"doc edit stale json", "doc", `{"target":"edit","args":["88","41.2"]}`, "new < text", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{409, docStale}}, "GET /api/v3/threads/88/blocks/501": {{200, docBlock}}},
			"refusal stale_version: NOT WRITTEN — changed < since\nDiff (server vs your edit, NOT applied):\n- keep < or & drop 0.00001\n+ new < text → nothing was saved; re-read the panel with odea doc 88 41.2, or retry with --force",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/blocks/501",
			}},
		{"doc edit forced", "doc", `{"target":"edit","args":["88","41.2"],"force":true}`, "new < text", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{409, docStale}, {200, docEdited}}, "GET /api/v3/threads/88/blocks/501": {{200, docBlock}}},
			"replacing v3 (a@host, 03/02 11:00)\nok doc #41.2 v4 · round 2 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/blocks/501",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc edit forced json", "doc", `{"target":"edit","args":["88","41.2"],"force":true}`, "new < text", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "PATCH /api/v3/threads/88/blocks/501": {{409, docStale}, {200, docEdited}}, "GET /api/v3/threads/88/blocks/501": {{200, docBlock}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/blocks/501",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new < text\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc edit file", "doc", `{"target":"edit","args":["88","41.2"],"file":["@FILE"]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "POST /api/v3/threads/88/attachments": {{200, docUploaded}}, "PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"replacing v3 (a@host, 03/02 11:00)\nok doc #41.2 v4 · round 2 · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/attachments?name=note.txt&carrier=false x",
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"attachment\":9}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc edit file json", "doc", `{"target":"edit","args":["88","41.2"],"file":["@FILE"]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "POST /api/v3/threads/88/attachments": {{200, docUploaded}}, "PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/attachments?name=note.txt&carrier=false x",
				"GET /api/v3/threads/88/decks/41",
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"attachment\":9}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc question", "doc", `{"target":"edit","args":["88","41"],"question":"Which <?"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/threads/88/decks/41": {{200, docWritten}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"ok doc #41 question set · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"PATCH /api/v3/threads/88/decks/41 {\"question\":\"Which <?\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc question json", "doc", `{"target":"edit","args":["88","41"],"question":"Which <?"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/threads/88/decks/41": {{200, docWritten}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"title\": \"New < doc\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"PATCH /api/v3/threads/88/decks/41 {\"question\":\"Which <?\"}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc reply", "doc", `{"target":"reply","args":["88","41.2","Done <&>"]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "POST /api/v3/threads/88/blocks/501/remarks": {{200, docRemarked}}},
			"ok remark #9 on doc #41.2 (reply to #7) · thread 88",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"POST /api/v3/threads/88/blocks/501/remarks {\"body\":\"Done <&>\",\"reply_to\":7}",
			}},
		{"doc reply json", "doc", `{"target":"reply","args":["88","41.2","Done <&>"]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "POST /api/v3/threads/88/blocks/501/remarks": {{200, docRemarked}}},
			"{\n \"block_id\": 501,\n \"remark\": {\n  \"id\": 9,\n  \"body\": \"x\"\n },\n \"woken\": [\n  \"b@host & co\"\n ],\n \"anchor_resumed\": false,\n \"rappel\": \"mind < this\",\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"POST /api/v3/threads/88/blocks/501/remarks {\"body\":\"Done <&>\",\"reply_to\":7}",
			}},
		{"doc ready", "doc", `{"target":"ready","args":["88","41"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/ready": {{200, docReadied}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"ok doc #41 ready (round 2) · thread 88\nWhat the human will see · \"A < plan\" · delivered · in \"For you\" · 1 decision\n  Part < one\n  41.2  text \"keep < or & drop 0.00001\" · choices: Keep (recommended) | Redo*\n  the human sees this change now",
			[]string{
				"POST /api/v3/threads/88/decks/41/ready {\"withdraw\":false,\"check_writing\":true,\"confirm\":false}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc ready json", "doc", `{"target":"ready","args":["88","41"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/ready": {{200, docReadied}}, "GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"round\": 2,\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/ready {\"withdraw\":false,\"check_writing\":true,\"confirm\":false}",
				"GET /api/v3/threads/88/decks/41",
			}},
		{"doc withdraw", "doc", `{"target":"ready","args":["88","41"],"withdraw":true}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/ready": {{200, docReadied}}},
			"ok doc #41 back to draft · thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/ready {\"withdraw\":true,\"check_writing\":true,\"confirm\":false}",
			}},
		{"doc withdraw json", "doc", `{"target":"ready","args":["88","41"],"withdraw":true}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/ready": {{200, docReadied}}},
			"{\n \"id\": 41,\n \"round\": 2,\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/ready {\"withdraw\":true,\"check_writing\":true,\"confirm\":false}",
			}},
		{"doc attach", "doc", `{"target":"attach","args":["88","41","90"],"readonly":true,"for":"human"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/attach": {{200, docAttached}}},
			"ok doc #41 \"A < plan\" attached to thread 90 (origin: thread #88) [read-only]",
			[]string{
				"POST /api/v3/threads/88/decks/41/attach {\"target_thread_id\":90,\"readonly\":true,\"audience\":\"human\"}",
			}},
		{"doc attach json", "doc", `{"target":"attach","args":["88","41","90"],"readonly":true,"for":"human"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/attach": {{200, docAttached}}},
			"{\n \"document_id\": 41,\n \"title\": \"A < plan\",\n \"origin_thread_id\": 88,\n \"access_mode\": \"read\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/attach {\"target_thread_id\":90,\"readonly\":true,\"audience\":\"human\"}",
			}},
		{"doc detach", "doc", `{"target":"detach","args":["88","41"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/detach": {{200, docAttached}}},
			"ok doc #41 \"A < plan\" detached from thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/detach",
			}},
		{"doc detach json", "doc", `{"target":"detach","args":["88","41"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/detach": {{200, docAttached}}},
			"{\n \"document_id\": 41,\n \"title\": \"A < plan\",\n \"origin_thread_id\": 88,\n \"access_mode\": \"read\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/detach",
			}},
		{"doc detach elsewhere", "doc", `{"target":"detach","args":["88","41","90"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/detach": {{200, docNothing}}},
			"ok doc #41 detached from thread 90",
			[]string{
				"POST /api/v3/threads/88/decks/41/detach {\"target_thread_id\":90}",
			}},
		{"doc detach elsewhere json", "doc", `{"target":"detach","args":["88","41","90"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/detach": {{200, docNothing}}},
			"{}",
			[]string{
				"POST /api/v3/threads/88/decks/41/detach {\"target_thread_id\":90}",
			}},
		{"doc pin", "doc", `{"target":"pin","args":["88","41"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docLiveDoc}}},
			"ok doc #41 \"Brief < one\" pinned · thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin json", "doc", `{"target":"pin","args":["88","41"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docLiveDoc}}},
			"{\n \"id\": 12,\n \"title\": \"Brief < one\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc archive panel", "doc", `{"target":"archive","args":["88","41.2"]}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "POST /api/v3/threads/88/blocks/501/archive": {{200, docEdited}}},
			"ok doc #41.2 archived (v4) · thread 88",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"POST /api/v3/threads/88/blocks/501/archive {\"version\":3}",
			}},
		{"doc archive panel json", "doc", `{"target":"archive","args":["88","41.2"]}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}, "POST /api/v3/threads/88/blocks/501/archive": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
				"POST /api/v3/threads/88/blocks/501/archive {\"version\":3}",
			}},
		{"deck open", "deck", `{"operation":"open","thread":88,"title":"Test <plan>","file":["@FILE"],"display":"large","pin":true,"secret_ok":true}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docDeckMade}}, "POST /api/v3/threads/88/decks/41/files": {{200, docFiled}}},
			"ok deck #41 \"Test < plan\" · 1 file deposited · large · 📌 pinned · thread 88 · note",
			[]string{
				"POST /api/v3/threads/88/decks?allow_secret_like=true {\"title\":\"Test <plan>\",\"display\":\"large\",\"pinned\":true}",
				"POST /api/v3/threads/88/decks/41/files?name=note.txt&allow_secret_like=true x",
			}},
		{"deck open json", "deck", `{"operation":"open","thread":88,"title":"Test <plan>","file":["@FILE"],"display":"large","pin":true,"secret_ok":true}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks": {{200, docDeckMade}}, "POST /api/v3/threads/88/decks/41/files": {{200, docFiled}}},
			"{\n \"id\": 41,\n \"title\": \"Test < plan\",\n \"display\": \"large\",\n \"audience\": \"agents\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks?allow_secret_like=true {\"title\":\"Test <plan>\",\"display\":\"large\",\"pinned\":true}",
				"POST /api/v3/threads/88/decks/41/files?name=note.txt&allow_secret_like=true x",
			}},
		{"deck list", "deck", `{"operation":"list","thread":88}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks": {{200, docDecks}}},
			"#42 \"Pinned & kept\" · 📌 pinned · a@host · 1 block · ?\n#41 \"A < plan\" · a@host · 2 blocks · 03/02 11:00 · for the human\n#43 \"Gone\" (archived) · Odea · 0 blocks · ?",
			[]string{
				"GET /api/v3/threads/88/decks?limit=200",
			}},
		{"deck list json", "deck", `{"operation":"list","thread":88}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks": {{200, docDecks}}},
			"{\n \"items\": [\n  {\n   \"id\": 41,\n   \"title\": \"A < plan\",\n   \"state\": \"ready\",\n   \"round\": 2,\n   \"block_count\": 2,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"audience\": \"human\",\n   \"is_origin\": true,\n   \"attached_count\": 2,\n   \"modified_at\": \"2001-02-03T10:00:00Z\",\n   \"legacy_document_id\": 12,\n   \"score\": 1e-05\n  },\n  {\n   \"id\": 42,\n   \"title\": \"Pinned & kept\",\n   \"state\": \"draft\",\n   \"nature\": \"read\",\n   \"block_count\": 1,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"is_origin\": false,\n   \"origin_thread_id\": 90,\n   \"access_mode\": \"read\",\n   \"pinned_at\": \"2001-02-03T10:00:00Z\"\n  },\n  {\n   \"id\": 43,\n   \"title\": \"Gone\",\n   \"archived_at\": \"2001-02-03T10:00:00Z\"\n  }\n ],\n \"total\": 3\n}",
			[]string{
				"GET /api/v3/threads/88/decks?limit=200",
			}},
		{"deck read", "deck", `{"operation":"read","thread":88,"d":41}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"# A < plan (deck #41 · 📌 pinned · a@host · 2 blocks · for Pal)\n\ndeck remarks:\n\n── remark #8 · Odea · ?\nall < good\n\n══ section #500 · Part < one · v1 · a@host\nabout & more\n[attachment #9 · a.png · image/png]\n\n── block #501 · v3 · to review · a@host · 03/02 11:00 · choices: Keep | Redo* · 1 remark\nkeep < or & drop 0.00001\n\n── remark #7 · Odea · ?\nwhy > here",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"deck read json", "deck", `{"operation":"read","thread":88,"d":41}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/decks/41": {{200, docDeck}}},
			"{\n \"id\": 41,\n \"title\": \"A < plan\",\n \"state\": \"ready\",\n \"nature\": \"decide\",\n \"round\": 2,\n \"block_count\": 2,\n \"owner\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"audience\": \"human\",\n \"audience_human\": \"Pal\",\n \"pinned_at\": \"2001-02-03T10:00:00Z\",\n \"is_origin\": true,\n \"attached_count\": 1,\n \"attached_threads\": [\n  {\n   \"thread_id\": 90,\n   \"thread_subject\": \"Other & co\",\n   \"access_mode\": \"read\"\n  }\n ],\n \"human_state\": {\n  \"state\": \"seen\",\n  \"at\": \"2001-02-03T12:00:00Z\"\n },\n \"human_sees_change_now\": true,\n \"global_remarks\": [\n  {\n   \"id\": 8,\n   \"body\": \"all < good\",\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"created_at\": \"2001-02-03T11:00:00Z\"\n  }\n ],\n \"blocks\": [\n  {\n   \"id\": 500,\n   \"document_id\": 41,\n   \"type\": \"section\",\n   \"position\": 1,\n   \"version\": 1,\n   \"heading\": \"Part < one\",\n   \"description\": \"about & more\",\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"attachment\": {\n    \"id\": 9,\n    \"name\": \"a.png\",\n    \"size\": 2048,\n    \"type\": \"image/png\"\n   }\n  },\n  {\n   \"id\": 501,\n   \"document_id\": 41,\n   \"type\": \"text\",\n   \"position\": 2,\n   \"version\": 3,\n   \"content\": \"keep < or & drop 0.00001\",\n   \"status\": \"to_review\",\n   \"choices\": [\n    {\n     \"key\": \"k1\",\n     \"label\": \"Keep\"\n    },\n    {\n     \"key\": \"k2\",\n     \"label\": \"Redo\",\n     \"resume\": true\n    }\n   ],\n   \"recommended\": 1,\n   \"owner\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_by\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"modified_at\": \"2001-02-03T10:00:00Z\",\n   \"remarks\": [\n    {\n     \"id\": 7,\n     \"body\": \"why > here\",\n     \"author\": {\n      \"handle\": \"a@host\",\n      \"name\": \"a\"\n     },\n     \"created_at\": \"2001-02-03T11:00:00Z\"\n    }\n   ],\n   \"weight\": 1e-05\n  }\n ],\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/threads/88/decks/41",
			}},
		{"block add", "block", `{"operation":"add","thread":88,"n":41,"after":500,"beside":true,"confirm":true,"choices":"Keep|Redo*"}`, "more <&> 0.00001", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docAdded}}},
			"ok block #501 v3 · deck #41 · position 2 · thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"more <&> 0.00001\",\"choices\":[{\"label\":\"Keep\",\"resume\":false},{\"label\":\"Redo\",\"resume\":true}],\"beside\":true,\"after\":500,\"confirm\":true}",
			}},
		{"block add json", "block", `{"operation":"add","thread":88,"n":41,"after":500,"beside":true,"confirm":true,"choices":"Keep|Redo*"}`, "more <&> 0.00001", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docAdded}}},
			"{\n \"block\": {\n  \"id\": 501,\n  \"document_id\": 41,\n  \"type\": \"text\",\n  \"position\": 2,\n  \"version\": 3,\n  \"content\": \"keep < or & drop 0.00001\",\n  \"status\": \"to_review\",\n  \"choices\": [\n   {\n    \"key\": \"k1\",\n    \"label\": \"Keep\"\n   },\n   {\n    \"key\": \"k2\",\n    \"label\": \"Redo\",\n    \"resume\": true\n   }\n  ],\n  \"recommended\": 1,\n  \"owner\": {\n   \"handle\": \"a@host\",\n   \"name\": \"a\"\n  },\n  \"modified_by\": {\n   \"handle\": \"a@host\",\n   \"name\": \"a\"\n  },\n  \"modified_at\": \"2001-02-03T10:00:00Z\",\n  \"remarks\": [\n   {\n    \"id\": 7,\n    \"body\": \"why > here\",\n    \"author\": {\n     \"handle\": \"a@host\",\n     \"name\": \"a\"\n    },\n    \"created_at\": \"2001-02-03T11:00:00Z\"\n   }\n  ],\n  \"weight\": 1e-05\n },\n \"round\": 2,\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"text\",\"content\":\"more <&> 0.00001\",\"choices\":[{\"label\":\"Keep\",\"resume\":false},{\"label\":\"Redo\",\"resume\":true}],\"beside\":true,\"after\":500,\"confirm\":true}",
			}},
		{"block add flat", "block", `{"operation":"add","thread":88,"n":41,"attachment":9,"caption":"c <"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docFlat}}},
			"ok block #502 v1 · deck #41 · position 2 · thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"attachment\",\"attachment\":9,\"caption\":\"c <\"}",
			}},
		{"block add flat json", "block", `{"operation":"add","thread":88,"n":41,"attachment":9,"caption":"c <"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/blocks": {{200, docFlat}}},
			"{\n \"id\": 502,\n \"type\": \"text\",\n \"version\": 1,\n \"document_id\": 41,\n \"position\": 2,\n \"round\": 1,\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"attachment\",\"attachment\":9,\"caption\":\"c <\"}",
			}},
		{"block add section", "block", `{"operation":"add","thread":88,"n":41,"section":"Part <","file":"@FILE","caption":"c","after":500,"confirm":true}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments": {{200, docUploaded}}, "POST /api/v3/threads/88/decks/41/blocks": {{200, docSectioned}}},
			"ok section #504 v1 · file #9 note <.txt · 1 B · deck #41 · position 4 · thread 88",
			[]string{
				"POST /api/v3/threads/88/attachments?name=note.txt x",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"section\",\"content\":\"## Part <\",\"attachment\":9,\"caption\":\"c\",\"after\":500,\"confirm\":true}",
			}},
		{"block add section json", "block", `{"operation":"add","thread":88,"n":41,"section":"Part <","file":"@FILE","caption":"c","after":500,"confirm":true}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments": {{200, docUploaded}}, "POST /api/v3/threads/88/decks/41/blocks": {{200, docSectioned}}},
			"{\n \"piece\": {\n  \"attachment\": {\n   \"id\": 9,\n   \"name\": \"note <.txt\",\n   \"size\": 1,\n   \"type\": \"text/plain\",\n   \"score\": 1e-05\n  }\n },\n \"section\": {\n  \"id\": 504,\n  \"type\": \"section\",\n  \"version\": 1,\n  \"document_id\": 41,\n  \"position\": 4,\n  \"block\": {\n   \"id\": 504,\n   \"attachment\": {\n    \"id\": 9,\n    \"name\": \"note <.txt\",\n    \"size\": 1\n   }\n  },\n  \"note\": \"a < b\",\n  \"score\": 1e-05\n }\n}",
			[]string{
				"POST /api/v3/threads/88/attachments?name=note.txt x",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"section\",\"content\":\"## Part <\",\"attachment\":9,\"caption\":\"c\",\"after\":500,\"confirm\":true}",
			}},
		{"block add section refused", "block", `{"operation":"add","thread":88,"n":41,"section":"Part","file":"@FILE"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments": {{200, docUploaded}}, "POST /api/v3/threads/88/decks/41/blocks": {{409, docRefused}}},
			"attachment #9 note <.txt attached to thread 88; the section was not created:\nrefusal not_received: unread <messages> → read them (odea read 88 --new, then write again)\n— resume: odea block add 88 41 --section \"…\" --attachment 9",
			[]string{
				"POST /api/v3/threads/88/attachments?name=note.txt x",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"section\",\"content\":\"## Part\",\"attachment\":9}",
			}},
		{"block add section refused json", "block", `{"operation":"add","thread":88,"n":41,"section":"Part","file":"@FILE"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments": {{200, docUploaded}}, "POST /api/v3/threads/88/decks/41/blocks": {{409, docRefused}}},
			"{\n \"piece\": {\n  \"attachment\": {\n   \"id\": 9,\n   \"name\": \"note <.txt\",\n   \"size\": 1,\n   \"type\": \"text/plain\",\n   \"score\": 1e-05\n  }\n }\n}",
			[]string{
				"POST /api/v3/threads/88/attachments?name=note.txt x",
				"POST /api/v3/threads/88/decks/41/blocks {\"type\":\"section\",\"content\":\"## Part\",\"attachment\":9}",
			}},
		{"block add file", "block", `{"operation":"add","thread":88,"n":41,"file":"@FILE","choices":"Keep|Redo","beside":true}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/files": {{200, docFiled}}},
			"ok block #503 v1 · file #9 note <.txt · 1 B · deck #41 · position 3 · thread 88 (thread line #600, grouped)",
			[]string{
				"POST /api/v3/threads/88/decks/41/files?name=note.txt&choices=%5B%7B%22label%22%3A+%22Keep%22%2C+%22resume%22%3A+false%7D%2C+%7B%22label%22%3A+%22Redo%22%2C+%22resume%22%3A+false%7D%5D&beside=true x",
			}},
		{"block add file json", "block", `{"operation":"add","thread":88,"n":41,"file":"@FILE","choices":"Keep|Redo","beside":true}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/files": {{200, docFiled}}},
			"{\n \"block\": {\n  \"id\": 503,\n  \"document_id\": 41,\n  \"version\": 1,\n  \"position\": 3,\n  \"attachment\": {\n   \"id\": 9,\n   \"name\": \"note <.txt\",\n   \"size\": 1\n  }\n },\n \"line\": {\n  \"id\": 600,\n  \"grouped\": true\n },\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/decks/41/files?name=note.txt&choices=%5B%7B%22label%22%3A+%22Keep%22%2C+%22resume%22%3A+false%7D%2C+%7B%22label%22%3A+%22Redo%22%2C+%22resume%22%3A+false%7D%5D&beside=true x",
			}},
		{"block edit", "block", `{"operation":"edit","thread":88,"n":501,"version":3}`, "new <", false,
			map[string][]plannedReply{"PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"ok block #501 v4 · thread 88",
			[]string{
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new <\"}",
			}},
		{"block edit json", "block", `{"operation":"edit","thread":88,"n":501,"version":3}`, "new <", true,
			map[string][]plannedReply{"PATCH /api/v3/threads/88/blocks/501": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new <\"}",
			}},
		{"block edit refused", "block", `{"operation":"edit","thread":88,"n":501,"version":3}`, "new", false,
			map[string][]plannedReply{"PATCH /api/v3/threads/88/blocks/501": {{409, docRefused}}},
			"refusal not_received: unread <messages> → read them (odea read 88 --new, then write again)",
			[]string{
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new\"}",
			}},
		{"block edit refused json", "block", `{"operation":"edit","thread":88,"n":501,"version":3}`, "new", true,
			map[string][]plannedReply{"PATCH /api/v3/threads/88/blocks/501": {{409, docRefused}}},
			"refusal not_received: unread <messages> → read them (odea read 88 --new, then write again)",
			[]string{
				"PATCH /api/v3/threads/88/blocks/501 {\"version\":3,\"content\":\"new\"}",
			}},
		{"block move", "block", `{"operation":"move","thread":88,"n":501,"version":3,"after":500,"with_blocks":true}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/move": {{200, docEdited}}},
			"ok block #501 v4 · position 1 · thread 88",
			[]string{
				"POST /api/v3/threads/88/blocks/501/move {\"version\":3,\"after\":500,\"with_blocks\":true}",
			}},
		{"block move json", "block", `{"operation":"move","thread":88,"n":501,"version":3,"after":500,"with_blocks":true}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/move": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/blocks/501/move {\"version\":3,\"after\":500,\"with_blocks\":true}",
			}},
		{"block archive", "block", `{"operation":"archive","thread":88,"n":501,"version":3}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/archive": {{200, docEdited}}},
			"ok block #501 archived (v4) · thread 88",
			[]string{
				"POST /api/v3/threads/88/blocks/501/archive {\"version\":3}",
			}},
		{"block archive json", "block", `{"operation":"archive","thread":88,"n":501,"version":3}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/archive": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/blocks/501/archive {\"version\":3}",
			}},
		{"block restore", "block", `{"operation":"restore","thread":88,"n":501,"version":3}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/restore": {{200, docEdited}}},
			"ok block #501 restored (v4) · thread 88",
			[]string{
				"POST /api/v3/threads/88/blocks/501/restore {\"version\":3}",
			}},
		{"block restore json", "block", `{"operation":"restore","thread":88,"n":501,"version":3}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/restore": {{200, docEdited}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"version\": 4,\n \"position\": 1,\n \"round\": 2,\n \"content\": \"new < text\",\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/blocks/501/restore {\"version\":3}",
			}},
		{"block remark", "block", `{"operation":"remark","thread":88,"n":501,"quote":"keep <","reply_to":7}`, "why <&>", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/remarks": {{200, docRemarked}}},
			"ok remark #9 on block #501 (passage quoted) · b@host & co notified · thread 88\n#7 does not quote a passage: reply without anchor",
			[]string{
				"POST /api/v3/threads/88/blocks/501/remarks {\"body\":\"why <&>\",\"anchor\":{\"quote\":\"keep <\"},\"reply_ref\":7}",
			}},
		{"block remark json", "block", `{"operation":"remark","thread":88,"n":501,"quote":"keep <","reply_to":7}`, "why <&>", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/blocks/501/remarks": {{200, docRemarked}}},
			"{\n \"block_id\": 501,\n \"remark\": {\n  \"id\": 9,\n  \"body\": \"x\"\n },\n \"woken\": [\n  \"b@host & co\"\n ],\n \"anchor_resumed\": false,\n \"rappel\": \"mind < this\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/blocks/501/remarks {\"body\":\"why <&>\",\"anchor\":{\"quote\":\"keep <\"},\"reply_ref\":7}",
			}},
		{"block resolve", "block", `{"operation":"resolve","thread":88,"n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/remarks/9/resolve": {{200, docResolved}}},
			"ok remark #9 resolved · thread 88",
			[]string{
				"POST /api/v3/threads/88/remarks/9/resolve",
			}},
		{"block resolve json", "block", `{"operation":"resolve","thread":88,"n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/remarks/9/resolve": {{200, docResolved}}},
			"{\n \"remark\": {\n  \"id\": 9\n },\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/remarks/9/resolve",
			}},
		{"block reopen already", "block", `{"operation":"reopen","thread":88,"n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/remarks/9/reopen": {{200, docAlready}}},
			"remark #9 already open: nothing changed · thread 88",
			[]string{
				"POST /api/v3/threads/88/remarks/9/reopen",
			}},
		{"block reopen already json", "block", `{"operation":"reopen","thread":88,"n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/remarks/9/reopen": {{200, docAlready}}},
			"{\n \"remark\": {\n  \"id\": 9\n },\n \"already\": true\n}",
			[]string{
				"POST /api/v3/threads/88/remarks/9/reopen",
			}},
		{"block read", "block", `{"operation":"read","thread":88,"n":501}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/blocks/501": {{200, docBlock}}},
			"block #501 · v3 · text · to review · choices: Keep | Redo* · deck #41 · a@host · modified 03/02 11:00 by a@host\nkeep < or & drop 0.00001\n\n── remark #7 · Odea · ?\nwhy > here",
			[]string{
				"GET /api/v3/threads/88/blocks/501",
			}},
		{"block read json", "block", `{"operation":"read","thread":88,"n":501}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/blocks/501": {{200, docBlock}}},
			"{\n \"id\": 501,\n \"document_id\": 41,\n \"type\": \"text\",\n \"position\": 2,\n \"version\": 3,\n \"content\": \"keep < or & drop 0.00001\",\n \"status\": \"to_review\",\n \"choices\": [\n  {\n   \"key\": \"k1\",\n   \"label\": \"Keep\"\n  },\n  {\n   \"key\": \"k2\",\n   \"label\": \"Redo\",\n   \"resume\": true\n  }\n ],\n \"recommended\": 1,\n \"owner\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"modified_by\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"modified_at\": \"2001-02-03T10:00:00Z\",\n \"remarks\": [\n  {\n   \"id\": 7,\n   \"body\": \"why > here\",\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"created_at\": \"2001-02-03T11:00:00Z\"\n  }\n ],\n \"weight\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/blocks/501",
			}},
		{"block versions", "block", `{"operation":"read","thread":88,"n":501,"versions":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/blocks/501/versions": {{200, docVersions}}},
			"block #501 · v3 · text · to review · choices: Keep | Redo* · deck #41 · a@host · modified 03/02 11:00 by a@host\n\n── v1 · create · a@host · 03/02 11:00 · position 1\nfirst <\n\n── v2 · status · a@host · 03/02 12:00 · position 0 · archived · ok · proposal #4\n[attachment #9] c & d",
			[]string{
				"GET /api/v3/threads/88/blocks/501/versions",
			}},
		{"block versions json", "block", `{"operation":"read","thread":88,"n":501,"versions":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/blocks/501/versions": {{200, docVersions}}},
			"{\n \"block\": {\n  \"id\": 501,\n  \"document_id\": 41,\n  \"type\": \"text\",\n  \"position\": 2,\n  \"version\": 3,\n  \"content\": \"keep < or & drop 0.00001\",\n  \"status\": \"to_review\",\n  \"choices\": [\n   {\n    \"key\": \"k1\",\n    \"label\": \"Keep\"\n   },\n   {\n    \"key\": \"k2\",\n    \"label\": \"Redo\",\n    \"resume\": true\n   }\n  ],\n  \"recommended\": 1,\n  \"owner\": {\n   \"handle\": \"a@host\",\n   \"name\": \"a\"\n  },\n  \"modified_by\": {\n   \"handle\": \"a@host\",\n   \"name\": \"a\"\n  },\n  \"modified_at\": \"2001-02-03T10:00:00Z\",\n  \"remarks\": [\n   {\n    \"id\": 7,\n    \"body\": \"why > here\",\n    \"author\": {\n     \"handle\": \"a@host\",\n     \"name\": \"a\"\n    },\n    \"created_at\": \"2001-02-03T11:00:00Z\"\n   }\n  ],\n  \"weight\": 1e-05\n },\n \"versions\": [\n  {\n   \"version\": 1,\n   \"operation\": \"create\",\n   \"by\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"at\": \"2001-02-03T10:00:00Z\",\n   \"position\": 1,\n   \"content\": \"first <\"\n  },\n  {\n   \"version\": 2,\n   \"operation\": \"status\",\n   \"by\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"at\": \"2001-02-03T11:00:00Z\",\n   \"position\": 0,\n   \"status\": \"ok\",\n   \"proposal\": 4,\n   \"attachment\": 9,\n   \"caption\": \"c & d\",\n   \"archived\": true\n  }\n ],\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/threads/88/blocks/501/versions",
			}},
		{"block older versions", "block", `{"operation":"read","thread":88,"n":501,"versions":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/threads/88/blocks/501/versions": {{200, docOldVersions}}},
			"block #501 · v0 ·  · deck #0 · Odea · modified ? by Odea\n\n── v1 ·  · Odea · ?\n[attachment #?] ",
			[]string{
				"GET /api/v3/threads/88/blocks/501/versions",
			}},
		{"block older versions json", "block", `{"operation":"read","thread":88,"n":501,"versions":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/threads/88/blocks/501/versions": {{200, docOldVersions}}},
			"{\n \"block\": {\n  \"id\": 501\n },\n \"items\": [\n  {\n   \"version\": 1,\n   \"piece\": 9\n  }\n ]\n}",
			[]string{
				"GET /api/v3/threads/88/blocks/501/versions",
			}},
		{"doc pin no body", "doc", `{"target":"pin","args":["88","41"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docEmpty}}},
			"ok doc #41 pinned · thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin no body json", "doc", `{"target":"pin","args":["88","41"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docEmpty}}},
			"{}",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin null", "doc", `{"target":"pin","args":["88","41"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docNull}}},
			"ok doc #41 pinned · thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin null json", "doc", `{"target":"pin","args":["88","41"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docNull}}},
			"{}",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin false", "doc", `{"target":"pin","args":["88","41"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docFalse}}},
			"ok doc #41 pinned · thread 88",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin false json", "doc", `{"target":"pin","args":["88","41"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docFalse}}},
			"false",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin not an object", "doc", `{"target":"pin","args":["88","41"]}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docList}}},
			"refusal connector_error: AttributeError in \"doc\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"doc pin not an object json", "doc", `{"target":"pin","args":["88","41"]}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/decks/41/pin": {{200, docList}}},
			"refusal connector_error: AttributeError in \"doc\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/threads/88/decks/41/pin",
			}},
		{"archive-file attachment", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileState}}},
			"attachment \"note <.txt\" archived",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"archive-file attachment json", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileState}}},
			"{\n \"id\": 9,\n \"name\": \"note <.txt\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"restore-file attachment", "restore-file", `{"thread":88,"kind":"attachment","n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/restore": {{200, docFileState}}},
			"attachment \"note <.txt\" restored",
			[]string{
				"POST /api/v3/threads/88/attachments/9/restore",
			}},
		{"restore-file attachment json", "restore-file", `{"thread":88,"kind":"attachment","n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/restore": {{200, docFileState}}},
			"{\n \"id\": 9,\n \"name\": \"note <.txt\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/attachments/9/restore",
			}},
		{"delete-file attachment", "delete-file", `{"thread":88,"kind":"attachment","n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileState}}},
			"attachment \"note <.txt\" archived",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"delete-file attachment json", "delete-file", `{"thread":88,"kind":"attachment","n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileState}}},
			"{\n \"id\": 9,\n \"name\": \"note <.txt\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"archive-file attachment already", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileAlready}}},
			"already archived",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"archive-file attachment already json", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docFileAlready}}},
			"{\n \"id\": 9,\n \"name\": \"n\",\n \"already\": true\n}",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"archive-file attachment no body", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docEmpty}}},
			"attachment \"\" archived",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"archive-file attachment no body json", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docEmpty}}},
			"{}",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"archive-file attachment not an object", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", false,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docList}}},
			"refusal connector_error: AttributeError in \"archive-file\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
		{"archive-file attachment not an object json", "archive-file", `{"thread":88,"kind":"attachment","n":9}`, "", true,
			map[string][]plannedReply{"POST /api/v3/threads/88/attachments/9/archive": {{200, docList}}},
			"refusal connector_error: AttributeError in \"archive-file\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/threads/88/attachments/9/archive",
			}},
	} {
		odea := newWitness(t)
		odea.plan, odea.status = tc.plan, 599
		output := odea.run(tc.command, strings.ReplaceAll(tc.args, `"@FILE"`, string(quoted)), tc.body, tc.json)
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
		if !slices.Equal(odea.log, tc.sent) {
			t.Errorf("%s: requests\n got %q\nwant %q", tc.name, odea.log, tc.sent)
		}
	}
}
