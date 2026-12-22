package operations

import (
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// --affichage leaves with the send (body of deposer and travail ouvrir,
// parameter of joindre, whose body is the file); absent, it is not there:
// the server takes the agent's default. The output says "en grand" when the
// send is displayed so. `agora affichage` reads or sets the agent's default.

func TestDepositDisplay(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.Unserved(pyjson.O("id", int64(41), "title", "Compte rendu", "display", "large"), "display"), nil)
	output, err := g.deposit(A{"thread": grammar.Int64(88), "title": grammar.Str("Compte rendu"), "display": grammar.Str("large")}, txt("# CR"))
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok document #41 \"Compte rendu\" · large · thread 88" {
		t.Errorf("sortie : %q", output.Text)
	}
	if jsonBody((*seenSet)[0].body) != `{"title": "Compte rendu", "content": "# CR", "display": "large"}` {
		t.Errorf("corps : %s", jsonBody((*seenSet)[0].body))
	}
}

func TestDepositWithoutDisplay(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.Unserved(pyjson.O("id", int64(41), "title", "CR", "display", "inline"), "display"), nil)
	output, err := g.deposit(A{"thread": grammar.Int64(88), "title": grammar.Str("CR")}, txt("x"))
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok document #41 \"CR\" · thread 88" ||
		jsonBody((*seenSet)[0].body) != `{"title": "CR", "content": "x"}` {
		t.Errorf("%q / %s", output.Text, jsonBody((*seenSet)[0].body))
	}
}

func TestDeckOpenDisplay(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.Unserved(pyjson.O("id", int64(7), "title", "Plan", "display", "large"), "display"), nil)
	output, err := g.work(A{"operation": grammar.Str("open"), "thread": grammar.Int64(88), "title": grammar.Str("Plan"), "display": grammar.Str("large")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok deck #7 \"Plan\" · large · thread 88" ||
		jsonBody((*seenSet)[0].body) != `{"title": "Plan", "display": "large"}` {
		t.Errorf("%q / %s", output.Text, jsonBody((*seenSet)[0].body))
	}
}

func TestAttachDisplay(t *testing.T) {
	rep := v3fake.JSON(apiv3.AttachmentUploadResponse{Attachment: v3fake.Upload(13, "a.png", "image/png", 10).Attachment,
		Message: &apiv3.AttachmentUploadMessage{ID: 7740, Display: apiv3.MessageDisplay("large")}})
	var seen string
	g := &Operations{depositFile: v3fake.Deposit(t, func(path string, _ []byte) (any, error) {
		seen = path
		return rep, nil
	})}
	path := testFilePath(t, "a.png", "\x89PNG")
	output, err := g.joinPath(A{"thread": grammar.Int64(88), "path": grammar.Str(path), "display": grammar.Str("large")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(seen, "&display=large") {
		t.Errorf("chemin : %q", seen)
	}
	if output.Text != "ok attachment #13 · a.png · 10 B · image/png · large · thread 88 (#7740)" {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestDisplayRead(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.JSON(apiv3.DisplayPreferenceResponse{Display: apiv3.MessageDisplay("inline")}), nil)
	output, err := g.display(A{"value": grammar.ArgValue{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "default display: inline" || (*seenSet)[0].method != "GET" ||
		(*seenSet)[0].path != "/api/v3/me/display" {
		t.Errorf("%q / %+v", output.Text, *seenSet)
	}
}

func TestDisplaySet(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.JSON(apiv3.DisplayPreferenceResponse{Display: apiv3.MessageDisplay("large")}), nil)
	output, err := g.display(A{"value": grammar.Str("large")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok default display: large" || (*seenSet)[0].method != "PUT" ||
		jsonBody((*seenSet)[0].body) != `{"display": "large"}` {
		t.Errorf("%q / %+v", output.Text, *seenSet)
	}
}
