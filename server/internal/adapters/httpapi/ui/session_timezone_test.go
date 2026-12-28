package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHandleUISessionAnnouncesTimezone(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		loc  *time.Location
		want string
	}{
		{name: "nil defaults to UTC", loc: nil, want: "UTC"},
		{name: "west of UTC", loc: newYork, want: "America/New_York"},
		{name: "east of UTC", loc: tokyo, want: "Asia/Tokyo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewHandler(Deps{Location: tc.loc})
			req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/session", nil)
			rec := httptest.NewRecorder()
			handler.handleUISession(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			var got SessionResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got.Timezone != tc.want {
				t.Fatalf("timezone = %q, want %q", got.Timezone, tc.want)
			}
		})
	}
}
