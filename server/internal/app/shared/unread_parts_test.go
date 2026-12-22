package shared

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestUnreadPartsRecordsAndWarnsOnFailureAlone(t *testing.T) {
	var log bytes.Buffer
	u := NewUnreadParts(slog.New(slog.NewTextHandler(&log, nil)))

	if !u.Read(context.Background(), apiv3.UnreadPartQuotas, nil) {
		t.Fatal("a successful read must report true")
	}
	if u.List() != nil || log.Len() != 0 {
		t.Fatalf("list = %v, log = %q, want nothing recorded", u.List(), log.String())
	}
	if u.Read(context.Background(), apiv3.UnreadPartInstallations, errors.New("boom"), slog.Int64("machine_id", 7)) {
		t.Fatal("a failed read must report false")
	}
	if want := []apiv3.UnreadPart{apiv3.UnreadPartInstallations}; !slices.Equal(u.List(), want) {
		t.Fatalf("list = %v, want %v", u.List(), want)
	}
	for _, want := range []string{"level=WARN", "machine_id=7", "part=installations", "error=boom"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log %q lacks %q", log.String(), want)
		}
	}
}
