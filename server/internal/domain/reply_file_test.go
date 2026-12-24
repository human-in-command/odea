package domain

import "testing"

func TestSeenReplyFile(t *testing.T) {
	files := []MessageFile{
		{ID: 11, Name: "a.png", ContentType: "image/png", Archived: true},
		{ID: 12, Name: "b.png", ContentType: "image/png"},
		{ID: 13, Name: "c.png", ContentType: "image/png"},
	}
	base := ReplyTarget{MessageID: 30, ParentID: 20, FileID: 13}

	got := SeenReplyFile(base, files)
	if got == nil || *got != (ReplyFile{ID: 13, Name: "c.png", ContentType: "image/png", Rank: 2, Total: 2}) {
		t.Fatalf("SeenReplyFile = %+v, want the second of two files still there", got)
	}

	entry := base
	entry.ReadsFrom = 20
	if SeenReplyFile(entry, files) == nil {
		t.Fatal("a reader entered at the replied message reads it")
	}

	for name, change := range map[string]func(*ReplyTarget){
		"erased file":         func(r *ReplyTarget) { r.FileID = 11 },
		"file of another one": func(r *ReplyTarget) { r.FileID = 99 },
		"deleted message":     func(r *ReplyTarget) { r.ParentDeleted = true },
		"hidden message":      func(r *ReplyTarget) { r.ParentHidden = true },
		"before reader entry": func(r *ReplyTarget) { r.ReadsFrom = 21 },
	} {
		target := base
		change(&target)
		if got := SeenReplyFile(target, files); got != nil {
			t.Errorf("%s: SeenReplyFile = %+v, want nil", name, got)
		}
	}
}
