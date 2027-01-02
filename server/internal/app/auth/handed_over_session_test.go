package auth

import (
	"testing"

	"odea/server/internal/domain"
)

func TestResolveActorMarksHandedOverSessionWithoutTouching(t *testing.T) {
	t.Parallel()

	handed := domain.SessionDetail{
		MachineID:  3,
		HandedOver: true,
		Session:    domain.Session{ID: 81, Code: "old01"},
	}
	active := domain.SessionDetail{
		MachineID:  3,
		HandedOver: false,
		Session:    domain.Session{ID: 82, Code: "new01"},
	}
	svc, repo := presentationService(handed, active)

	oldActor, err := callAs(svc, "old01", "")
	if err != nil {
		t.Fatalf("ResolveActor(old01): %v", err)
	}
	if !oldActor.SessionHandedOver || oldActor.SessionID != 81 {
		t.Fatalf("got actor %+v, want SessionHandedOver=true for session 81", oldActor)
	}
	if len(repo.touched) != 0 {
		t.Fatalf("handed-over session must not be touched, got %v", repo.touched)
	}

	newActor, err := callAs(svc, "new01", "")
	if err != nil {
		t.Fatalf("ResolveActor(new01): %v", err)
	}
	if newActor.SessionHandedOver || newActor.SessionID != 82 {
		t.Fatalf("got actor %+v, want SessionHandedOver=false for session 82", newActor)
	}
	if len(repo.touched) != 1 || repo.touched[0] != 82 {
		t.Fatalf("active session must be touched once, got %v", repo.touched)
	}
}
