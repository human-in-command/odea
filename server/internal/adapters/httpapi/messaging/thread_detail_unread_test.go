package messaging

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/shared/apiv3"
)

func TestThreadDetailNamesUnreadContextOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		unread []apiv3.UnreadPart
		want   bool
	}{{nil, false}, {[]apiv3.UnreadPart{apiv3.UnreadPartThreadProjects}, true}} {
		var detail threadDetailResponse
		setThreadDetailContext(&detail, httpx.ThreadContext{Unread: tc.unread})
		raw, err := json.Marshal(detail)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(raw), `"unread":["thread_projects"]`); got != tc.want {
			t.Fatalf("unread %v: wire %s", tc.unread, raw)
		}
	}
}
