package operations

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

type listDeck struct {
	blocks []apiv3.BlockResponse
	nextID int64
	writes int
	failAt int
}

func newListDeck(failAt int) *listDeck {
	return &listDeck{nextID: 500, failAt: failAt}
}

func (d *listDeck) operations(t *testing.T) *Operations {
	return &Operations{
		raw:         rawOf(v3fake.Call(t, d.serve)),
		depositFile: v3fake.Deposit(t, d.deposit),
	}
}

func (d *listDeck) cut() error {
	d.writes++
	if d.failAt > 0 && d.writes == d.failAt {
		return fmt.Errorf("the connection was cut")
	}
	return nil
}

func (d *listDeck) add(b apiv3.BlockResponse) apiv3.BlockResponse {
	d.nextID++
	b.ID = d.nextID
	b.Position = len(d.blocks) + 1
	b.Round = 1
	b.Version = 1
	d.blocks = append(d.blocks, b)
	return b
}

func (d *listDeck) serve(method, path string, body any) (any, error) {
	if method == "GET" {
		return v3fake.DeckDetail(v3fake.Deck(10, "Plan de recette"), append([]apiv3.BlockResponse(nil), d.blocks...)...), nil
	}
	req, ok := body.(blockAddRequest)
	if !ok {
		return nil, fmt.Errorf("unexpected %s %s", method, path)
	}
	if err := d.cut(); err != nil {
		return nil, err
	}
	content := req.Content
	b := apiv3.BlockResponse{Type: apiv3.BlockType(req.Type), Content: &content}
	if req.Type == "section" {
		heading := strings.TrimPrefix(content, "## ")
		b.Heading = &heading
	}
	for _, c := range req.Choices {
		b.Choices = append(b.Choices, apiv3.DeckChoice{Key: "k" + strconv.Itoa(len(b.Choices)+1), Label: c.Label, Resume: c.Resume})
	}
	return v3fake.BlockCreated(d.add(b)), nil
}

func (d *listDeck) deposit(path string, data []byte) (any, error) {
	if err := d.cut(); err != nil {
		return nil, err
	}
	parsed, err := url.Parse(path)
	if err != nil {
		return nil, err
	}
	query := parsed.Query()
	b := apiv3.BlockResponse{Type: apiv3.BlockTypeAttachment,
		Attachment: &apiv3.BlockAttachment{Name: query.Get("name"), Type: "image/png", Size: int64(len(data))}}
	if c := query.Get("caption"); c != "" {
		b.Caption = &c
	}
	if panelID := query.Get("panel"); panelID != "" {
		id, err := strconv.ParseInt(panelID, 10, 64)
		if err != nil {
			return nil, err
		}
		b.Panel = &id
	}
	return apiv3.DeckFileResponse{Block: d.add(b), Round: 1}, nil
}

func (d *listDeck) sequence() []string {
	var out []string
	for _, b := range d.blocks {
		switch b.Type {
		case apiv3.BlockTypeSection:
			out = append(out, "section "+derefStr(b.Heading))
		case apiv3.BlockTypeText:
			out = append(out, "text "+derefStr(b.Content))
		default:
			out = append(out, "file "+b.Attachment.Name)
		}
	}
	return out
}

func writeDocList(t *testing.T, dir string, entries []map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "panels.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func listArgs(path string) grammar.Args {
	return grammar.Args{"list": grammar.Str(path)}
}

func refusalOf(t *testing.T, err error) *local.LocalRefusal {
	t.Helper()
	var refusal *local.LocalRefusal
	if !errors.As(err, &refusal) {
		t.Fatalf("a refusal is expected, got %v", err)
	}
	return refusal
}

func TestDocAddListResumesWithoutDuplicates(t *testing.T) {
	var entries []map[string]any
	var want []string
	for i := 0; i < 200; i++ {
		entry := map[string]any{"title": fmt.Sprintf("Titre %d", i), "text": fmt.Sprintf("Texte %d", i), "choices": "Garder|Refaire*"}
		if i%40 == 0 {
			entry["section"] = fmt.Sprintf("Chapitre %d", i/40+1)
			want = append(want, fmt.Sprintf("section Chapitre %d", i/40+1))
		}
		entries = append(entries, entry)
		want = append(want, fmt.Sprintf("text ## Titre %d\n\nTexte %d", i, i))
	}
	for _, cut := range []int{0, 1, 2, 3, 41, 150, 399} {
		t.Run("cut at write "+strconv.Itoa(cut), func(t *testing.T) {
			list := writeDocList(t, t.TempDir(), entries)
			deck := newListDeck(cut)
			ops := deck.operations(t)
			out, err := ops.docAddList(listArgs(list), "88", "10", nil)
			if err != nil && cut > 0 {
				deck.writes, deck.failAt = 0, 0
				out, err = ops.docAddList(listArgs(list), "88", "10", nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := deck.sequence(); strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Fatalf("the deck does not hold the list in order without duplicates: %d blocks, want %d", len(got), len(want))
			}
			if !strings.Contains(out.Text, "ok list:") {
				t.Errorf("the answer must say what was added: %q", out.Text)
			}
		})
	}
}

func TestDocAddListCompletesAPanelCutInTheMiddle(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("\x89PNG "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list := writeDocList(t, dir, []map[string]any{{
		"title": "Palettes", "text": "Deux pistes", "file": []string{"a.png", "b.png"},
		"caption": []string{"Chaud", "Froid"}, "choices": "Retenir|Refaire*",
	}})
	deck := newListDeck(2)
	ops := deck.operations(t)
	if _, err := ops.docAddList(listArgs(list), "88", "10", nil); err == nil {
		t.Fatal("the first file write must fail")
	}
	deck.writes, deck.failAt = 0, 0
	if _, err := ops.docAddList(listArgs(list), "88", "10", nil); err != nil {
		t.Fatal(err)
	}
	if len(deck.blocks) != 3 {
		t.Fatalf("the panel must hold its text and its two files, once: %v", deck.sequence())
	}
	text := deck.blocks[0]
	if len(text.Choices) != 2 || text.Panel != nil {
		t.Errorf("the text opens the panel and carries its choices: %+v", text)
	}
	for _, f := range deck.blocks[1:] {
		if f.Panel == nil || *f.Panel != text.ID || len(f.Choices) != 0 {
			t.Errorf("a file completes the panel of the text, without choices of its own: %+v", f)
		}
	}
}

func TestDocAddListNamesTheEntryAndTheField(t *testing.T) {
	cases := []struct {
		name, entries, want string
	}{
		{"unknown field", `[{"text":"a"},{"text":"b","colour":"red"}]`, `entry 2: unknown field "colour"`},
		{"one choice", `[{"text":"a","choices":"Seul"}]`, `entry 1, field "choices"`},
		{"title alone", `[{"text":"a"},{"title":"Titre seul"}]`, `entry 2, field "title"`},
		{"caption without file", `[{"text":"a","caption":"x"}]`, `entry 1, field "caption"`},
		{"text not a string", `[{"text":42}]`, `entry 1, field "text"`},
		{"empty entry", `[{"text":"a"},{}]`, `entry 2: a panel needs text or a file`},
		{"missing file", `[{"text":"a"},{"file":"absent.png"}]`, `entry 2, field "file"`},
		{"not an object", `["a"]`, `entry 1: a panel is a JSON object`},
		{"not an array", `{"text":"a"}`, `--list needs a JSON array of panels`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			list := filepath.Join(t.TempDir(), "panels.json")
			if err := os.WriteFile(list, []byte(c.entries), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			ops := &Operations{raw: rawOf(func(method, path string, body any) (any, error) {
				calls++
				return nil, nil
			})}
			_, err := ops.docAddList(listArgs(list), "88", "10", nil)
			refusal := refusalOf(t, err)
			if !strings.Contains(refusal.Why, c.want) {
				t.Errorf("the refusal must name the entry and the field: %q, want %q", refusal.Why, c.want)
			}
			if calls != 0 {
				t.Errorf("the list is checked before any request, %d sent", calls)
			}
		})
	}
}

func TestDocAddListRefusesWhatBelongsToOnePanel(t *testing.T) {
	list := writeDocList(t, t.TempDir(), []map[string]any{{"text": "a"}})
	stdin := "du texte"
	cases := []struct {
		name string
		a    grammar.Args
		text *string
	}{
		{"file", grammar.Args{"list": grammar.Str(list), "file": grammar.StrList(list)}, nil},
		{"section", grammar.Args{"list": grammar.Str(list), "section": grammar.Str("Chapitre")}, nil},
		{"choices", grammar.Args{"list": grammar.Str(list), "choices": grammar.Str("A|B")}, nil},
		{"each", grammar.Args{"list": grammar.Str(list), "each": grammar.Bool(true)}, nil},
		{"standard input", listArgs(list), &stdin},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			ops := &Operations{raw: rawOf(func(method, path string, body any) (any, error) {
				calls++
				return nil, nil
			})}
			_, err := ops.docAddList(c.a, "88", "10", c.text)
			refusal := refusalOf(t, err)
			if refusal.Code != "usage" || calls != 0 {
				t.Errorf("a refusal before any request: code %q, %d requests", refusal.Code, calls)
			}
		})
	}
}

func TestDocListGoesOnlyWithDocAdd(t *testing.T) {
	err := checkDocQuestionOptions("new", grammar.Args{"list": grammar.Str("/tmp/panels.json")})
	if refusal := refusalOf(t, err); refusal.Code != "usage" {
		t.Errorf("--list with doc new must be refused: %+v", refusal)
	}
	if err := checkDocQuestionOptions("add", grammar.Args{"list": grammar.Str("/tmp/panels.json")}); err != nil {
		t.Errorf("--list with doc add is allowed: %v", err)
	}
}
