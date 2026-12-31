package claude

// The wake-up proof looks for markerOf(text) in the transcript: a reaction notice must give a marker naming that notice, not a header shared by all notices of its kind.

import (
	"strconv"
	"strings"
	"testing"

	"odea/connector/internal/delivery"
)

func reactionNotice(t *testing.T, id int64, line string) string {
	t.Helper()
	m := delivery.Message{
		Kind:           "ariane",
		ID:             "ariane-" + strconv.FormatInt(id, 10),
		Thread:         "5",
		Subject:        "Topic",
		Author:         "bob@m",
		Content:        line,
		BreadcrumbKind: "reaction",
	}
	return delivery.Format(m, false, false, "commande")
}

func TestMarkerOfReactionNoticeLeadsWithItsID(t *testing.T) {
	text := reactionNotice(t, 228860, "ok")
	marker := markerOf(text)
	if !strings.HasPrefix(marker, "[Odea Ariane thread ariane-228860]") {
		t.Fatalf("marker does not name the notice: %q (text %q)", marker, text)
	}
	for i := 0; i < len(marker); i++ {
		if marker[i] < 0x20 || marker[i] > 0x7e {
			t.Fatalf("marker is not printable ASCII at byte %d: %q", i, marker)
		}
	}
}

func TestMarkerOfReactionNoticesDiffer(t *testing.T) {
	const generic = " Ariane thread] reaction "
	a := markerOf(reactionNotice(t, 7, "ok"))
	b := markerOf(reactionNotice(t, 8, "ok"))
	if a == b {
		t.Fatalf("two reaction notices share one marker: %q", a)
	}
	for _, m := range []string{a, b} {
		if m == generic {
			t.Fatalf("marker is the generic header of every notice: %q", m)
		}
	}
}
