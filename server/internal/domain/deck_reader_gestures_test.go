package domain

import (
	"testing"
	"time"
)

func TestTheReadersOwnGesturesShowOnTheVersionTheyRead(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	reader, author := int64(7), int64(9)
	got := WithReaderGestures(
		[]Block{{ID: 1, Position: 1}, {ID: 2, Position: 2}},
		[]Block{
			{ID: 1, ArchivedAt: &at, ArchivedBy: &reader},
			{ID: 2, ArchivedAt: &at, ArchivedBy: &author},
			{ID: 3, Position: 3, CreatedBy: reader},
			{ID: 4, Position: 4, CreatedBy: author},
		}, []int64{reader})
	if len(got) != 2 || got[0].ID != 2 || got[1].ID != 3 {
		t.Errorf("blocks: %+v", got)
	}
}
