package domain

import (
	"strings"
	"testing"
	"time"
)

func TestIsFirstUseOfDay(t *testing.T) {
	now := time.Date(2026, 12, 30, 0, 10, 0, 0, time.UTC)
	today := UseDay(now)
	yesterday := today.AddDate(0, 0, -1)
	if !IsFirstUseOfDay(nil, now) || !IsFirstUseOfDay(&yesterday, now) {
		t.Fatal("a session never used, or used yesterday, records today")
	}
	if IsFirstUseOfDay(&today, now.Add(23*time.Hour)) {
		t.Fatal("a second request of the same day records nothing")
	}
}

func TestBrowserSignInTruncates(t *testing.T) {
	browser, address := BrowserSignIn(strings.Repeat("é", 300), strings.Repeat("1", 80))
	if len([]rune(browser)) != 200 || len(address) != 64 {
		t.Fatalf("lengths = %d, %d", len([]rune(browser)), len(address))
	}
}
