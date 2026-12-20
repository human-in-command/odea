package httpapi

import (
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// TestGroupDeckFileEvent pins how a new file folds into the previous file
// message: the window, the stamp the window counts from, and the blocks it
// keeps. The previous message is read in the legacy or the typed shape; the
// grouped message is written typed.
func TestGroupDeckFileEvent(t *testing.T) {
	created := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		raw        string
		minutes    int
		wantBlocks []int64
		wantCount  int
		wantOK     bool
	}{
		{"one_file", `{"par":"agent","qui":"A","titre":"T","document":5,"fil":20,"travail":true,"fichiers":1,"blocs":[10],"dernier":"2026-12-03T12:00:00Z"}`, 3, []int64{10, 11}, 2, true},
		{"typed_previous", `{"actor":{"kind":"agent","name":"A"},"title":"T","document_id":5,"deck":true,"files":2,"blocks":[10,11],"last_at":"2026-12-03T12:00:00.5Z"}`, 1, []int64{10, 11, 11}, 3, true},
		{"too_late", `{"fichiers":1,"blocs":[10],"dernier":"2026-12-03T12:00:00Z"}`, 6, nil, 0, false},
		{"at_window", `{"fichiers":1,"blocs":[10],"dernier":"2026-12-03T12:00:00Z"}`, 5, []int64{10, 11}, 2, true},
		{"no_last_uses_created", `{"fichiers":1,"blocs":[10]}`, 1, []int64{10, 11}, 2, true},
		{"bad_last_uses_created", `{"fichiers":1,"blocs":[10],"dernier":"nope"}`, 1, []int64{10, 11}, 2, true},
		{"last_in_future", `{"fichiers":1,"blocs":[10],"dernier":"2026-12-03T12:10:00Z"}`, 1, nil, 0, false},
		{"no_count", `{"blocs":[10],"dernier":"2026-12-03T12:00:00Z"}`, 1, nil, 0, false},
		{"zero_count", `{"fichiers":0,"blocs":[10]}`, 1, nil, 0, false},
		{"odd_blocs", `{"fichiers":3,"blocs":[10,0,"x",-4,12.0],"dernier":"2026-12-03T12:00:00Z"}`, 1, []int64{10, 12, 11}, 4, true},
		{"no_blocs", `{"fichiers":1}`, 1, []int64{11}, 2, true},
		{"null", `null`, 1, nil, 0, false},
		{"invalid", `{`, 1, nil, 0, false},
		{"empty", ``, 1, nil, 0, false},
	}
	for _, c := range cases {
		got, count, ok, err := groupDeckFileEvent([]byte(c.raw), created, created.Add(time.Duration(c.minutes)*time.Minute), deckFileGroupInput{
			by: "humain", whoName: "Zed", title: "Titre", deckID: 5, threadID: 20, blockID: 11,
		})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if count != c.wantCount || ok != c.wantOK {
			t.Errorf("%s: grouping changed: got %d %v, want %d %v", c.name, count, ok, c.wantCount, c.wantOK)
			continue
		}
		if !ok {
			continue
		}
		decoded, err := domain.DecodeThreadEvent("document", got, "", "")
		if err != nil {
			t.Fatalf("%s: the grouped event does not decode: %v", c.name, err)
		}
		doc, isDoc := decoded.(domain.DocumentEvent)
		if !isDoc || doc.Files != c.wantCount || !reflect.DeepEqual(doc.Blocks, c.wantBlocks) ||
			doc.DocumentID != 5 || doc.ThreadID != 20 || doc.Title != "Titre" || doc.Actor.Name != "Zed" ||
			doc.Actor.Kind != domain.EventActorHuman || !doc.Deck {
			t.Errorf("%s: grouped event = %+v", c.name, decoded)
		}
	}
}
