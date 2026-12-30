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
	depUploaded = `{"zz":"keep \u003c \u0026 é","attachment":{"size":1,"name":"a \u003e.txt","id":9,"type":"text/plain"},"message":{"id":600,"display":"large"},"score":0.00001,"nothing":null,"many":[1.50,{}]}`
	depFiled    = `{"zz":1,"block":{"id":503,"document_id":41,"version":1,"position":3,"attachment":{"id":9,"name":"note \u003c.txt","size":1}},"line":{"id":600,"grouped":true},"warnings":[],"score":0.00001}`
	depDeck     = `{"id":41,"title":"A","blocks":[]}`
)

func TestDepositAnswersOutputWitness(t *testing.T) {
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	quoted, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, command, args, route, reply string
		status                            int
		json                              bool
		want                              string
		sent                              []string
	}{
		{"attach", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", depUploaded, 200, false,
			"ok attachment #9 · a >.txt · 1 B · text/plain · large · thread 88 (#600)",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach json", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", depUploaded, 200, true,
			"{\n \"zz\": \"keep < & é\",\n \"attachment\": {\n  \"size\": 1,\n  \"name\": \"a >.txt\",\n  \"id\": 9,\n  \"type\": \"text/plain\"\n },\n \"message\": {\n  \"id\": 600,\n  \"display\": \"large\"\n },\n \"score\": 1e-05,\n \"nothing\": null,\n \"many\": [\n  1.5,\n  {}\n ]\n}",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach empty", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", ``, 200, false,
			"ok attachment #0 ·  · 0 B ·  · thread 88 (#0)",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach empty json", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", ``, 200, true,
			"ok attachment #0 ·  · 0 B ·  · thread 88 (#0)",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach unreadable", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", `<html>`, 200, false,
			"refusal agora_unreachable: unreadable response from Odea (expected JSON) → retry in a minute; if it does not come back, tell the machine's owner outside Odea",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach unreadable json", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", `<html>`, 200, true,
			"refusal agora_unreachable: unreadable response from Odea (expected JSON) → retry in a minute; if it does not come back, tell the machine's owner outside Odea",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach list", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", `[1]`, 200, false,
			"refusal connector_error: AttributeError in \"attach\" → retry; if it comes back, tell the machine's owner",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach list json", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", `[1]`, 200, true,
			"refusal connector_error: AttributeError in \"attach\" → retry; if it comes back, tell the machine's owner",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach refused", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", `{"error":"too_big","why":"w \u003c","what_to_do":"d"}`, 409, false,
			"refusal too_big: w < → d",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"attach refused json", "attach", `{"thread":88,"path":"@FILE"}`, "POST /api/v3/threads/88/attachments", `{"error":"too_big","why":"w \u003c","what_to_do":"d"}`, 409, true,
			"refusal too_big: w < → d",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x"}},
		{"block add file", "block", `{"operation":"add","thread":88,"n":41,"file":"@FILE"}`, "POST /api/v3/threads/88/decks/41/files", depFiled, 200, false,
			"ok block #503 v1 · file #9 note <.txt · 1 B · deck #41 · position 3 · thread 88 (thread line #600, grouped)",
			[]string{"POST /api/v3/threads/88/decks/41/files?name=note.txt x"}},
		{"block add file json", "block", `{"operation":"add","thread":88,"n":41,"file":"@FILE"}`, "POST /api/v3/threads/88/decks/41/files", depFiled, 200, true,
			"{\n \"zz\": 1,\n \"block\": {\n  \"id\": 503,\n  \"document_id\": 41,\n  \"version\": 1,\n  \"position\": 3,\n  \"attachment\": {\n   \"id\": 9,\n   \"name\": \"note <.txt\",\n   \"size\": 1\n  }\n },\n \"line\": {\n  \"id\": 600,\n  \"grouped\": true\n },\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{"POST /api/v3/threads/88/decks/41/files?name=note.txt x"}},
		{"doc add file", "doc", `{"target":"add","args":["88","41"],"file":["@FILE"]}`, "POST /api/v3/threads/88/decks/41/files", depFiled, 200, false,
			"ok added 41.3 (note.txt) to doc #41 · thread 88\nWhat the human will see · \"A\" · delivered · in Documents and thread only (not in \"For you\", no --choices)\n  (no panel yet)",
			[]string{"POST /api/v3/threads/88/decks/41/files?name=note.txt x", "GET /api/v3/threads/88/decks/41"}},
		{"doc add file json", "doc", `{"target":"add","args":["88","41"],"file":["@FILE"]}`, "POST /api/v3/threads/88/decks/41/files", depFiled, 200, true,
			"{\n \"zz\": 1,\n \"block\": {\n  \"id\": 503,\n  \"document_id\": 41,\n  \"version\": 1,\n  \"position\": 3,\n  \"attachment\": {\n   \"id\": 9,\n   \"name\": \"note <.txt\",\n   \"size\": 1\n  }\n },\n \"line\": {\n  \"id\": 600,\n  \"grouped\": true\n },\n \"warnings\": [],\n \"score\": 1e-05\n}",
			[]string{"POST /api/v3/threads/88/decks/41/files?name=note.txt x", "GET /api/v3/threads/88/decks/41"}},
	} {
		odea := newWitness(t)
		odea.plan = map[string][]plannedReply{tc.route: {{tc.status, tc.reply}}, "GET /api/v3/threads/88/decks/41": {{200, depDeck}}}
		odea.status = 599
		output := odea.run(tc.command, strings.ReplaceAll(tc.args, `"@FILE"`, string(quoted)), "", tc.json)
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
		if !slices.Equal(odea.log, tc.sent) {
			t.Errorf("%s: requests\n got %q\nwant %q", tc.name, odea.log, tc.sent)
		}
	}
}
