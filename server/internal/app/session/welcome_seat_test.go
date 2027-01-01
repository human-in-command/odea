package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestWelcomeSheetCarriesTheSeat(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	repo := &welcomeMockSessionRepo{detail: domain.SessionDetail{
		Session:     domain.Session{ID: 7, AgentID: 11, Code: "k9m2p", Adapter: "claude-code", StartedAt: now},
		AgentName:   "claude",
		AgentType:   "claude-code",
		MachineName: "workstation",
		OwnerUserID: 1,
	}, reqTotal: 1}
	service := NewService(nil, Stores{Queries: repo, WelcomeContext: repo, WelcomeSeats: repo, WelcomeInbox: repo, News: repo, ThreadZDR: repo}, nil, welcomeTestClock{now: now}, "test")
	actor := domain.Actor{Kind: domain.ActorSession, SessionID: 7, AgentID: 11}
	read := func(short bool) string {
		t.Helper()
		sheet, err := service.GetWelcomeWithOptions(context.Background(), actor, 7, WelcomeOptions{Access: "command", Short: short})
		if err != nil {
			t.Fatalf("read the sheet: %v", err)
		}
		return sheet.Text
	}
	if text := read(false); strings.Contains(text, "seat") {
		t.Errorf("a session without a seat reads:\n%s", text)
	}
	repo.seat = &domain.WelcomeSeat{Structure: "Support", Crew: "Shop", Seat: "desk", Plan: domain.StructurePlan{Seats: []domain.Seat{{Key: "desk", Name: "Front desk", Brief: "Answer the customers."}}}}
	for _, short := range []bool{false, true} {
		text := read(short)
		for _, want := range []string{`Your seat: "Front desk"`, "\n  Answer the customers.\n", "Your load: 1 open request.", "(2) the brief of your seat"} {
			if !strings.Contains(text, want) {
				t.Errorf("short %t: the sheet lacks %q:\n%s", short, want, text)
			}
		}
	}
}
