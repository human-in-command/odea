package operations

import (
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

// Nothing is erased. `archiver-depot` and `restaurer-depot` (document or
// attachment), `masquer` and `demasquer` (message); the old names
// `supprimer-depot` and `supprimer` archive and hide.

func TestArchiveFileAttachment(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.JSON(apiv3.AttachmentArchiveResponse{ID: 13, ThreadID: 88, Name: "rapport.docx", Archived: true}), nil)
	output, err := g.archiveFile(A{"thread": grammar.Int64(88), "kind": grammar.Str("attachment"), "n": grammar.Int64(13)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "attachment \"rapport.docx\" archived" {
		t.Errorf("sortie : %q", output.Text)
	}
	if len(*seenSet) != 1 || (*seenSet)[0].method != "POST" || (*seenSet)[0].path != "/api/v3/threads/88/attachments/13/archive" {
		t.Fatalf("appels : %+v", *seenSet)
	}
	if (*seenSet)[0].body != nil {
		t.Errorf("un POST sans corps, reçu %v", (*seenSet)[0].body)
	}
}

func TestRestoreFileAttachmentAlready(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.JSON(apiv3.AttachmentArchiveResponse{ID: 13, ThreadID: 88, Name: "rapport.docx", Already: true}), nil)
	output, err := g.restoreFile(A{"thread": grammar.Int64(88), "kind": grammar.Str("attachment"), "n": grammar.Int64(13)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "already restored" || (*seenSet)[0].path != "/api/v3/threads/88/attachments/13/restore" {
		t.Errorf("sortie : %q, appels : %+v", output.Text, *seenSet)
	}
}

func TestArchiveFileDocument(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.JSON(v3fake.ArchivedDocument(41, "Compte rendu", "")), nil)
	output, err := g.archiveFile(A{"thread": grammar.Int64(88), "kind": grammar.Str("document"), "n": grammar.Int64(41)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "\"Compte rendu\" archived" {
		t.Errorf("sortie : %q", output.Text)
	}
	if len(*seenSet) != 2 || (*seenSet)[1].method != "POST" || (*seenSet)[1].path != "/api/v3/threads/88/documents/41/archive" {
		t.Fatalf("appels : %+v", *seenSet)
	}
}

func TestDeleteFileArchived(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.JSON(apiv3.AttachmentArchiveResponse{ID: 13, ThreadID: 88, Name: "rapport.docx", Archived: true}), nil)
	if _, err := Table["delete-file"](g, A{"thread": grammar.Int64(88), "kind": grammar.Str("attachment"), "n": grammar.Int64(13)}, nil); err != nil {
		t.Fatal(err)
	}
	for _, v := range *seenSet {
		if v.method == "DELETE" {
			t.Fatalf("l'ancien nom n'efface plus : %+v", *seenSet)
		}
	}
	if (*seenSet)[0].path != "/api/v3/threads/88/attachments/13/archive" {
		t.Errorf("appels : %+v", *seenSet)
	}
}

func TestArchiveFileServerRefusal(t *testing.T) {
	g, _ := fakeOperations(nil, errTest("pas_deposant"))
	if _, err := g.archiveFile(A{"thread": grammar.Int64(1), "kind": grammar.Str("attachment"), "n": grammar.Int64(2)}, nil); err == nil {
		t.Error("le refus du serveur doit remonter")
	}
}

func TestHideAndUnhide(t *testing.T) {
	for _, c := range []struct{ name, path, text string }{
		{"masquer", "/api/v3/threads/88/messages/7741/hide", "ok #7741 hidden · thread 88"},
		{"supprimer", "/api/v3/threads/88/messages/7741/hide", "ok #7741 hidden · thread 88"},
		{"demasquer", "/api/v3/threads/88/messages/7741/unhide", "ok #7741 unhidden · thread 88"},
	} {
		g, seenSet := fakeOperations(v3fake.JSON(apiv3.MessageHiddenResponse{ID: 7741}), nil)
		output, err := Table[grammar.ResolveName(c.name)](g, A{"thread": grammar.Int64(88), "message": grammar.Int64(7741), "reason": grammar.Str("r")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if output.Text != c.text {
			t.Errorf("%s : %q", c.name, output.Text)
		}
		if len(*seenSet) != 1 || (*seenSet)[0].method != "POST" || (*seenSet)[0].path != c.path || (*seenSet)[0].body != nil {
			t.Errorf("%s : appels %+v", c.name, *seenSet)
		}
	}
	g, _ := fakeOperations(v3fake.JSON(apiv3.MessageHiddenResponse{ID: 7741, Already: true}), nil)
	if output, _ := g.hide(A{"thread": grammar.Int64(88), "message": grammar.Int64(7741)}, nil); output.Text != "ok #7741 hidden (already done) · thread 88" {
		t.Errorf("déjà : %q", output.Text)
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }
