package ui

import (
	"testing"
	"time"
)

func TestAFiledDeckStaysFiledWhileItsNextVersionIsWritten(t *testing.T) {
	t.Parallel()
	filed := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	row := DeckInboxRow{ID: 5, DeckState: "draft", Round: 2, FiledAt: &filed, ThreadState: "open"}
	news := map[int64]DeckNews{5: {Modified: 1}}
	items := assembleDeckInboxItems([]DeckInboxRow{row}, nil, news, nil, filed.Add(time.Hour))
	if items[0].state != "filed" || items[0].news.HasAny() {
		t.Errorf("state %q, news %+v", items[0].state, items[0].news)
	}
}
