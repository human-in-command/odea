package operations

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"odea/connector/internal/v3fake"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/shared/apiv3"
)

func keepRedoResp() []apiv3.DeckChoice {
	return []apiv3.DeckChoice{
		{Key: "keep", Label: "Keep", Resume: false},
		{Key: "redo", Label: "Redo", Resume: true},
	}
}

func strValPtr(s string) *string { return &s }

func int64ValPtr(v int64) *int64 { return &v }

func imagePanel(id, position int64, name, caption string, choices []apiv3.DeckChoice) apiv3.BlockResponse {
	var capPtr *string
	if caption != "" {
		capPtr = &caption
	}
	return apiv3.BlockResponse{
		ID:       id,
		Position: int(position),
		Type:     apiv3.BlockTypeAttachment,
		Caption:  capPtr,
		Choices:  choices,
		Attachment: &apiv3.BlockAttachment{
			ID:   id + 500,
			Name: name,
			Type: "image/png",
		},
	}
}

func TestPanelSummary(t *testing.T) {
	decided := imagePanel(14, 5, "c.png", "", keepRedoResp())
	decided.Status = strValPtr("redo")
	b17 := imagePanel(17, 8, "c1.png", "", nil)
	b17.Panel = int64ValPtr(16)
	b18 := imagePanel(18, 9, "c2.png", "", nil)
	b18.Panel = int64ValPtr(16)
	blocks := []apiv3.BlockResponse{
		{ID: 10, Position: 1, Type: apiv3.BlockTypeSection, Heading: strValPtr("Palettes")},
		{ID: 11, Position: 2, Type: apiv3.BlockTypeText, Content: strValPtr("## Two palettes\nsame screen")},
		imagePanel(12, 3, "a.png", "A", keepRedoResp()),
		{ID: 13, Position: 4, Type: apiv3.BlockTypeAttachment, Attachment: &apiv3.BlockAttachment{ID: 9, Name: "notes.pdf", Type: "application/pdf"}},
		decided,
		{ID: 15, Position: 6, Type: apiv3.BlockTypeText, Content: strValPtr("gone"), Archived: true, Choices: keepRedoResp()},
		{ID: 16, Position: 7, Type: apiv3.BlockTypeText, Content: strValPtr("## C"), Choices: keepRedoResp()},
		b17,
		b18,
	}
	d := &apiv3.DeckResponse{
		ID:     1700,
		Title:  "Winter theme",
		State:  apiv3.DeckStateDraft,
		Blocks: &blocks,
	}
	want := strings.Join([]string{
		`What the human will see · "Winter theme" · draft, not delivered · 3 decisions`,
		`  Palettes`,
		`  1700.2  text "Two palettes" · no choices`,
		`  1700.3  image a.png "A" · choices: Keep | Redo*`,
		`  1700.4  file notes.pdf · no choices`,
		`  1700.5  image c.png · choices: Keep | Redo* · decided: Redo`,
		`  1700.7  text "C" · choices: Keep | Redo*`,
		`    + 1700.8  image c1.png`,
		`    + 1700.9  image c2.png`,
	}, "\n")
	if got := attached(panelSummary(d, "88", panelSummaryMax)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPanelSummaryWithoutDecisionNorPanel(t *testing.T) {
	empty := []apiv3.BlockResponse{}
	d := &apiv3.DeckResponse{ID: 7, Title: "T", State: apiv3.DeckStateReady, Blocks: &empty}
	if got := attached(panelSummary(d, "88", panelSummaryMax)); got !=
		"What the human will see · \"T\" · delivered · in Documents and thread only (not in \"For you\", no --choices)\n  (no panel yet)" {
		t.Errorf("got %q", got)
	}
	d.Audience = apiv3.DocumentAudienceAgents
	if got := panelSummary(d, "88", panelSummaryMax)[0]; !strings.HasPrefix(got, "For agents, not for the human") {
		t.Errorf("got %q", got)
	}
}

func TestPanelSummaryDestinationHeaders(t *testing.T) {
	withChoice := []apiv3.BlockResponse{imagePanel(1, 1, "p.png", "", keepRedoResp())}
	d := &apiv3.DeckResponse{ID: 7, Title: "T", State: apiv3.DeckStateReady, Blocks: &withChoice}
	if got := panelSummary(d, "88", panelSummaryMax)[0]; got != `What the human will see · "T" · delivered · in "For you" · 1 decision` {
		t.Errorf("got %q", got)
	}
	twoChoices := []apiv3.BlockResponse{
		imagePanel(1, 1, "a.png", "", keepRedoResp()),
		imagePanel(2, 2, "b.png", "", keepRedoResp()),
	}
	d.Blocks = &twoChoices
	if got := panelSummary(d, "88", panelSummaryMax)[0]; got != `What the human will see · "T" · delivered · in "For you" · 2 decisions` {
		t.Errorf("got %q", got)
	}
	d.State = apiv3.DeckStateDraft
	if got := panelSummary(d, "88", panelSummaryMax)[0]; got != `What the human will see · "T" · draft, not delivered · 2 decisions` {
		t.Errorf("got %q", got)
	}
}

func TestPanelSummaryKeepsTheLastPanels(t *testing.T) {
	var blocks []apiv3.BlockResponse
	for i := int64(1); i <= 40; i++ {
		blocks = append(blocks, imagePanel(i, i, "p.png", "", keepRedoResp()))
	}
	d := &apiv3.DeckResponse{ID: 7, Title: "T", State: apiv3.DeckStateDraft, Blocks: &blocks}
	lines := panelSummary(d, "88", 30)
	if len(lines) != 32 || !strings.Contains(lines[0], "40 decisions") || lines[1] != "  … 10 more above (odea doc 88 7)" ||
		!strings.Contains(lines[31], "7.40  image") {
		t.Errorf("%d lines: %q … %q", len(lines), lines[:3], lines[len(lines)-1])
	}
	if lines := panelSummary(d, "88", 0); len(lines) != 41 {
		t.Errorf("without a limit: %d lines", len(lines))
	}
}

func TestPanelDepositRefusals(t *testing.T) {
	text := "some text"
	for name, c := range map[string]struct {
		a    A
		text *string
		why  string
	}{
		"text with --each":          {A{"file": grammar.StrList("a.png"), "each": grammar.Bool(true), "choices": grammar.Str("Yes|No")}, &text, "the text would belong to none"},
		"--each without a file":     {A{"each": grammar.Bool(true), "choices": grammar.Str("Yes|No")}, nil, "--each needs files"},
		"choices without a content": {A{"choices": grammar.Str("Yes|No"), "section": grammar.Str("S")}, nil, "needs something to decide on"},
		"title without a content":   {A{"title": grammar.Str("C"), "choices": grammar.Str("Yes|No")}, nil, "--title names a panel"},
		"title with --each":         {A{"title": grammar.Str("C"), "file": grammar.StrList("a.png"), "each": grammar.Bool(true)}, nil, "the title would belong to none"},
		"beside nothing":            {A{"section": grammar.Str("S"), "beside": grammar.Bool(true)}, nil, "it needs text or --file"},
		"beside a chapter":          {A{"section": grammar.Str("S"), "beside": grammar.Bool(true)}, &text, "the first panel of a chapter"},
		"four files side by side":   {A{"file": grammar.StrList("a", "b", "c", "d"), "each": grammar.Bool(true), "beside": grammar.Bool(true)}, nil, "3 panels at most"},
		"--below on a new panel":    {A{"below": grammar.Bool(true)}, &text, "goes with doc edit"},
		"a single choice":           {A{"file": grammar.StrList("a.png"), "choices": grammar.Str("Yes")}, nil, "2 to 4 entries"},
	} {
		if _, err := readPanelDeposit(c.a, c.text, "odea doc add 88 7"); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// several contents make one panel, with choices or without.
	path := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(path, []byte("A"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, choices := range []grammar.ArgValue{{}, grammar.Str("none")} {
		p, err := readPanelDeposit(A{"file": grammar.List(grammar.Str(path), grammar.Str(path)), "choices": choices}, &text, "odea doc add 88 7")
		if err != nil || len(p.files) != 2 || p.text != text || p.choices != nil {
			t.Errorf("choices %v: %+v / %v", choices, p, err)
		}
	}
	for name, c := range map[string]struct {
		text *string
		want string
	}{
		"title and text": {&text, "## Option C\n\nsome text"},
		"title alone":    {nil, "## Option C"},
	} {
		p, err := readPanelDeposit(A{"file": grammar.List(grammar.Str(path)), "title": grammar.Str("Option C"), "choices": grammar.Str("Yes|No")}, c.text, "odea doc add 88 7")
		if err != nil || p.text != c.want || len(p.choices) != 2 {
			t.Errorf("%s: %+v / %v", name, p, err)
		}
	}
}

func TestDocPanelsCarryTheirChoices(t *testing.T) {
	tmp := t.TempDir()
	a, b := filepath.Join(tmp, "a.png"), filepath.Join(tmp, "b.png")
	_ = os.WriteFile(a, []byte("A"), 0o600)
	_ = os.WriteFile(b, []byte("B"), 0o600)
	position := 0
	sv, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		base := "/api/v3/threads/42/decks"
		switch {
		case rec.Method == "POST" && rec.Path == base:
			return jsonResp(201, json.RawMessage(fmt.Sprintf(`{"id":7,"title":%s,"state":%s,"round":1}`, jsonOf(rec.Body["title"]), jsonOf(rec.Body["state"]))))
		case rec.Method == "POST" && rec.Path == base+"/7/blocks":
			position++
			return jsonResp(201, json.RawMessage(fmt.Sprintf(`{"id":%d,"version":1,"position":%d,"type":%s}`, 70+position, position, jsonOf(rec.Body["type"]))))
		case rec.Method == "POST" && rec.Path == base+"/7/files":
			position++
			return jsonResp(201, json.RawMessage(fmt.Sprintf(`{"round":1,"block":{"id":%d,"version":1,"position":%d}}`, 70+position, position)))
		case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/71":
			return jsonResp(200, json.RawMessage(`{"id":71,"version":2}`))
		case rec.Method == "POST" && rec.Path == base+"/7/ready":
			return jsonResp(200, json.RawMessage(`{"deck":7,"round":1}`))
		case rec.Method == "GET" && rec.Path == base+"/7":
			return jsonResp(200, json.RawMessage(`{"id":7,"title":"Winter","state":"draft","blocks":[{"id":71,"position":1,"version":1,"type":"attachment","caption":"A","attachment":{"id":9,"name":"a.png","type":"image/png"},"choices":[{"key":"keep","label":"Keep","resume":false},{"key":"redo","label":"Redo","resume":true}]}]}`))
		}
		t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
		return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
	})
	run := func(text *string, argv ...string) string {
		t.Helper()
		*seen = nil
		r := runCLI(t, sv, argv, text)
		if code, _ := int64Arg(r.Get("code")); code != grammar.OK {
			t.Fatalf("%v: %s", argv, r.Get("output"))
		}
		return s(r.Get("output"))
	}
	choicesOf := func(rec recordedHTTP) string {
		q, _ := url.ParseQuery(rec.Query)
		return q.Get("choices")
	}
	const wire = `[{"label": "Keep", "resume": false}, {"label": "Redo", "resume": true}]`

	// the first panel comes with the deck, whose own body asks nothing
	out := run(nil, "doc", "new", "42", "Winter", "--file", a, "--caption", "A", "--choices", "Keep|Redo*")
	if _, sent := (*seen)[0].Body["choices"]; sent {
		t.Errorf("deck body: %+v", (*seen)[0].Body)
	}
	if got := choicesOf((*seen)[1]); got != wire {
		t.Errorf("choices of the file: %s", got)
	}
	for _, want := range []string{`ok doc #7 "Winter" · draft · added 7.1 (a.png) · thread 42`,
		"What the human will see · \"Winter\" · draft, not delivered · 1 decision",
		`  7.1  image a.png "A" · choices: Keep | Redo*`} {
		if !strings.Contains(out, want) {
			t.Errorf("%q missing from\n%s", want, out)
		}
	}

	// --section: the heading, then the text as the panel below it, with the choices
	text := "Two palettes."
	run(&text, "doc", "add", "42", "7", "--section", "Palettes", "--choices", "Keep|Redo*")
	if (*seen)[0].Body["type"] != "section" || (*seen)[0].Body["content"] != "## Palettes" || (*seen)[0].Body["choices"] != nil {
		t.Errorf("section: %+v", (*seen)[0].Body)
	}
	if l, _ := (*seen)[1].Body["choices"].([]any); (*seen)[1].Body["content"] != text || len(l) != 2 {
		t.Errorf("text panel: %+v", (*seen)[1].Body)
	}

	// --each: the same choices on each file
	run(nil, "doc", "add", "42", "7", "--file", a, "--file", b, "--each", "--choices", "Keep|Redo*")
	if choicesOf((*seen)[0]) != wire || choicesOf((*seen)[1]) != wire {
		t.Errorf("--each: %q / %q", (*seen)[0].Query, (*seen)[1].Query)
	}

	// --beside: one panel beside the previous one; with --each, the files side by side
	besideOf := func(rec recordedHTTP) string {
		q, _ := url.ParseQuery(rec.Query)
		return q.Get("beside")
	}
	run(nil, "doc", "add", "42", "7", "--file", a, "--beside")
	if besideOf((*seen)[0]) != "true" {
		t.Errorf("--beside: %q", (*seen)[0].Query)
	}
	run(nil, "doc", "add", "42", "7", "--file", a, "--file", b, "--each", "--beside")
	if besideOf((*seen)[0]) != "" || besideOf((*seen)[1]) != "true" {
		t.Errorf("--each --beside: %q / %q", (*seen)[0].Query, (*seen)[1].Query)
	}
	// a title, text and two files: one panel, whose first block carries the choices and the place
	run(&text, "doc", "add", "42", "7", "--title", "Option C", "--file", a, "--file", b, "--choices", "Keep|Redo*", "--beside")
	if l, _ := (*seen)[0].Body["choices"].([]any); (*seen)[0].Body["content"] != "## Option C\n\n"+text || len(l) != 2 || (*seen)[0].Body["beside"] != true {
		t.Errorf("opening block: %+v", (*seen)[0].Body)
	}
	for _, rec := range (*seen)[1:3] {
		if q, _ := url.ParseQuery(rec.Query); q.Get("panel") != strconv.Itoa(70+position-2) || q.Get("choices") != "" || q.Get("beside") != "" {
			t.Errorf("content of the panel: %q", rec.Query)
		}
	}
	// two files without text: the first one opens the panel
	run(nil, "doc", "add", "42", "7", "--file", a, "--file", b, "--choices", "Keep|Redo*")
	if q, _ := url.ParseQuery((*seen)[1].Query); choicesOf((*seen)[0]) != wire || q.Get("panel") != strconv.Itoa(70+position-1) || q.Get("choices") != "" {
		t.Errorf("two files: %q / %q", (*seen)[0].Query, (*seen)[1].Query)
	}

	run(&text, "doc", "add", "42", "7", "--beside")
	if (*seen)[0].Body["beside"] != true {
		t.Errorf("text --beside: %+v", (*seen)[0].Body)
	}
	for flag, want := range map[string]bool{"--beside": true, "--below": false} {
		run(nil, "doc", "edit", "42", "7.1", flag)
		if (*seen)[1].Body["beside"] != want {
			t.Errorf("edit %s: %+v", flag, (*seen)[1].Body)
		}
	}
	if r := runCLI(t, sv, []string{"doc", "new", "42", "Winter", "--file", a, "--beside"}, nil); !strings.Contains(s(r.Get("output")), "has no panel to stand beside") {
		t.Errorf("first panel beside: %s", r.Get("output"))
	}

	// edit: new choices, or none
	run(nil, "doc", "edit", "42", "7.1", "--choices", "Yes|No")
	if l, _ := (*seen)[1].Body["choices"].([]any); len(l) != 2 {
		t.Errorf("edit: %+v", (*seen)[1].Body)
	}
	run(nil, "doc", "edit", "42", "7.1", "--choices", "none")
	if l, ok := (*seen)[1].Body["choices"].([]any); !ok || len(l) != 0 {
		t.Errorf("edit none: %+v", (*seen)[1].Body)
	}

	// --ready delivers after the panels
	run(&text, "doc", "new", "42", "Winter", "--ready")
	paths := []string{}
	for _, rec := range *seen {
		paths = append(paths, rec.Method+" "+filepath.Base(rec.Path))
	}
	if got := strings.Join(paths, ", "); got != "POST decks, POST blocks, POST ready, GET "+strconv.Itoa(7) {
		t.Errorf("calls: %s", got)
	}
}

func TestBlockAddChoices(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.BlockCreated(v3fake.Block(412, 1)), nil)
	text := "Which one?"
	if _, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "choices": grammar.Str("Yes|No*")}, &text); err != nil {
		t.Fatal(err)
	}
	if got := jsonBody((*seenSet)[0].body); !strings.Contains(got, `{"label": "No", "resume": true}`) {
		t.Errorf("body: %s", got)
	}
	if _, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "section": grammar.Str("S"), "choices": grammar.Str("Yes|No")}, nil); err == nil {
		t.Error("choices accepted on a section")
	}
}
