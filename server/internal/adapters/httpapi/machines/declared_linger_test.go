package machines

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func TestDeclaredLinger(t *testing.T) {
	t.Parallel()
	if got := declaredLinger(nil); got != "" {
		t.Fatalf("no declaration: %q", got)
	}
	if got := declaredLinger(domain.ReadCapabilitiesObject([]byte(`{"roots":[]}`))); got != "" {
		t.Fatalf("older connector: %q", got)
	}
	if got := declaredLinger(domain.ReadCapabilitiesObject([]byte(`{"linger":"bogus"}`))); got != "" {
		t.Fatalf("unknown value: %q", got)
	}
	for _, want := range apiv3.AllLingerStates() {
		raw := []byte(`{"linger":"` + string(want) + `"}`)
		if got := declaredLinger(domain.ReadCapabilitiesObject(raw)); got != want {
			t.Fatalf("declared %q: got %q", want, got)
		}
	}
}

func TestBuildMachineOverviewJSONLingerServedAndAbsent(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	owner := domain.Actor{UserID: 7, Kind: domain.ActorOperator}
	other := domain.Actor{UserID: 99, Kind: domain.ActorOperator}
	handler := &Handler{}

	build := func(actor domain.Actor, caps []byte) machineOverviewJSON {
		snap := machinesapp.MachinesOverviewSnapshot{
			Machines: []machinesports.OverviewMachineRow{
				{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7, OwnerLogin: "owner", Capabilities: caps},
			},
		}
		idx := buildOverviewMachineIndexes(snap)
		var machIdx *domain.ProjectIndex
		detail := machinesapp.MachineOverviewDetail{Machine: snap.Machines[0]}
		return handler.buildMachineOverviewJSON(context.Background(), actor, domain.SpaceKeyAll, now, detail, idx, &machIdx, machinesapp.NewUnreadParts(nil))
	}

	served := build(owner, []byte(`{"linger":"inactive"}`))
	if served.Linger != apiv3.LingerInactive {
		t.Fatalf("served.Linger = %q, want %q", served.Linger, apiv3.LingerInactive)
	}
	servedRaw, err := json.Marshal(served)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(servedRaw), `"linger":"inactive"`) {
		t.Fatalf("expected linger in JSON, got %s", servedRaw)
	}

	absent := build(owner, []byte(`{"roots":[]}`))
	if absent.Linger != "" {
		t.Fatalf("absent.Linger = %q, want empty", absent.Linger)
	}
	absentRaw, err := json.Marshal(absent)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(absentRaw), `"linger"`) {
		t.Fatalf("expected linger omitted when absent, got %s", absentRaw)
	}

	nonOwner := build(other, []byte(`{"linger":"inactive"}`))
	if nonOwner.Mine || nonOwner.Linger != "" {
		t.Fatalf("non-owner got Mine=%v Linger=%q, want Mine=false empty", nonOwner.Mine, nonOwner.Linger)
	}
	nonOwnerRaw, err := json.Marshal(nonOwner)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(nonOwnerRaw), `"linger"`) {
		t.Fatalf("expected linger omitted for non-owner, got %s", nonOwnerRaw)
	}
}
