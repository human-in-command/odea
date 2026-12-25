package content

import (
	"net/http"
	"strconv"
	"strings"
)

func readerRound(r *http.Request) *int {
	if !strings.HasPrefix(r.URL.Path, "/api/v3/ui/") {
		return nil
	}
	n, err := strconv.Atoi(r.URL.Query().Get("round"))
	if err != nil || n <= 0 {
		return nil
	}
	return &n
}
