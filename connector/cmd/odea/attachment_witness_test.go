package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAttachmentCommandsOutputWitness(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		want                      string
		sent                      []string
	}{
		{"attachment", "attachment", `{"thread":88,"n":9,"to":"@DIR/plain/"}`, "", false,
			"ok attachment #9 · piece-9 · 5 B ·  → @DIR/plain/piece-9\nOpen it with your image reading tool (Claude Code: Read on this path); a model without vision will not see the image.",
			[]string{"GET /api/v3/threads/88/attachments/9"}},
		{"attachment json", "attachment", `{"thread":88,"n":9,"to":"@DIR/asjson/"}`, "", true,
			"{\n \"fil\": 88,\n \"piece\": 9,\n \"nom\": \"piece-9\",\n \"type\": \"\",\n \"taille\": 5,\n \"chemin\": \"@DIR/asjson/piece-9\"\n}",
			[]string{"GET /api/v3/threads/88/attachments/9"}},
		{"attach options", "attach", `{"thread":88,"path":"@DIR/note.txt","name":"a b.txt","secret_ok":true,"display":"large"}`, "", false,
			"ok attachment #9 · a >.txt · 1 B · text/plain · large · thread 88 (#600)",
			[]string{"POST /api/v3/threads/88/attachments?name=a+b.txt&allow_secret_like=true&display=large x"}},
		{"attach with text", "attach", `{"thread":88,"path":"@DIR/note.txt"}`, "see <this>", false,
			"ok attachment #9 · a >.txt · 1 B · text/plain · large · thread 88 (#600) ; message #601",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x", "POST /api/v3/threads/88/messages {\"content\":\"see <this>\"}"}},
		{"attach with text json", "attach", `{"thread":88,"path":"@DIR/note.txt"}`, "see <this>", true,
			"{\n \"depot\": {\n  \"zz\": \"keep < & é\",\n  \"attachment\": {\n   \"size\": 1,\n   \"name\": \"a >.txt\",\n   \"id\": 9,\n   \"type\": \"text/plain\"\n  },\n  \"message\": {\n   \"id\": 600,\n   \"display\": \"large\"\n  },\n  \"score\": 1e-05,\n  \"nothing\": null,\n  \"many\": [\n   1.5,\n   {}\n  ]\n },\n \"message\": {\n  \"zz\": \"<\",\n  \"message\": {\n   \"id\": 601\n  },\n  \"reminders\": [],\n  \"score\": 1e-05\n }\n}",
			[]string{"POST /api/v3/threads/88/attachments?name=note.txt x", "POST /api/v3/threads/88/messages {\"content\":\"see <this>\"}"}},
		{"attach text refused", "attach", `{"thread":89,"path":"@DIR/note.txt"}`, "see", false,
			"ok attachment #9 · a >.txt · 1 B · text/plain · large · thread 89 (#600)\nrefusal not_received: w → d (odea read 89 --new, then write again) — the attachment is uploaded, only the message failed: odea write 89 to send it",
			[]string{"POST /api/v3/threads/89/attachments?name=note.txt x", "POST /api/v3/threads/89/messages {\"content\":\"see\"}"}},
		{"attach text refused json", "attach", `{"thread":89,"path":"@DIR/note.txt"}`, "see", true,
			"{\n \"depot\": {\n  \"zz\": \"keep < & é\",\n  \"attachment\": {\n   \"size\": 1,\n   \"name\": \"a >.txt\",\n   \"id\": 9,\n   \"type\": \"text/plain\"\n  },\n  \"message\": {\n   \"id\": 600,\n   \"display\": \"large\"\n  },\n  \"score\": 1e-05,\n  \"nothing\": null,\n  \"many\": [\n   1.5,\n   {}\n  ]\n },\n \"message\": null\n}",
			[]string{"POST /api/v3/threads/89/attachments?name=note.txt x", "POST /api/v3/threads/89/messages {\"content\":\"see\"}"}},
	} {
		odea := newWitness(t)
		odea.plan = map[string][]plannedReply{
			"GET /api/v3/threads/88/attachments/9": {{200, "bytes"}},
			"POST /api/v3/threads/88/attachments":  {{200, depUploaded}},
			"POST /api/v3/threads/89/attachments":  {{200, depUploaded}},
			"POST /api/v3/threads/88/messages":     {{200, `{"zz":"\u003c","message":{"id":601},"reminders":[],"score":0.00001}`}},
			"POST /api/v3/threads/89/messages":     {{409, `{"error":"not_received","why":"w","what_to_do":"d"}`}},
		}
		odea.status = 599
		quoted, err := json.Marshal(folder)
		if err != nil {
			t.Fatal(err)
		}
		inner := strings.Trim(string(quoted), `"`)
		output := odea.run(tc.command, strings.ReplaceAll(tc.args, "@DIR", inner), tc.body, tc.json)
		if tc.json {
			output = strings.ReplaceAll(output, inner, "@DIR")
			if os.PathSeparator == '\\' {
				output = strings.ReplaceAll(output, `\\`, "/")
			}
		} else {
			output = strings.ReplaceAll(output, folder, "@DIR")
			if os.PathSeparator == '\\' {
				output = strings.ReplaceAll(output, `\`, "/")
			}
		}
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
		if !slices.Equal(odea.log, tc.sent) {
			t.Errorf("%s: requests\n got %q\nwant %q", tc.name, odea.log, tc.sent)
		}
	}
}
