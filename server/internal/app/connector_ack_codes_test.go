package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type ackCodesRepoStub struct {
	ports.OrchestrationRepository
	states   map[int64]domain.DeliverySessionState
	maxMsgID int64
	maxBCID  int64
}

func (r *ackCodesRepoStub) GetDeliverySessionStates(_ context.Context, _ []int64) (map[int64]domain.DeliverySessionState, error) {
	return r.states, nil
}

func (r *ackCodesRepoStub) GetMaxDeliveryIDs(_ context.Context) (int64, int64, error) {
	return r.maxMsgID, r.maxBCID, nil
}

func (r *ackCodesRepoStub) GetDeliverySessionState(_ context.Context, sessionID int64) (domain.DeliverySessionState, error) {
	st, ok := r.states[sessionID]
	if !ok {
		return domain.DeliverySessionState{}, domain.ErrNotFound
	}
	return st, nil
}

func (r *ackCodesRepoStub) GetSessionSuccessorID(_ context.Context, _ int64) (*int64, error) {
	return nil, nil
}

func TestRefuseConnectorItemCodesMatchClosedList(t *testing.T) {
	guards := map[int64]ports.ConnectorSessionGuard{
		2: {MachineID: 99, Ended: false},
		3: {MachineID: 10, Ended: true},
	}
	var produced []domain.ConnectorAckCode
	for _, id := range []int64{1, 2, 3} {
		ack, refused := refuseConnectorItem(id, 10, guards)
		if !refused {
			t.Fatalf("session %d: expected refusal", id)
		}
		if !ack.Code.Valid() {
			t.Fatalf("session %d: produced invalid ConnectorAckCode %q", id, ack.Code)
		}
		produced = append(produced, ack.Code)
	}
	slices.Sort(produced)
	want := slices.Clone(domain.AllConnectorAckCodes())
	slices.Sort(want)
	if !slices.Equal(produced, want) {
		t.Fatalf("produced ConnectorAckCodes = %v, want %v", produced, want)
	}
}

func TestAckConnectorDeliveryCodesMatchClosedList(t *testing.T) {
	endedAt := time.Unix(1700000000, 0)
	svc := &OrchestrationService{
		repo: &ackCodesRepoStub{
			states: map[int64]domain.DeliverySessionState{
				2: {SessionID: 2, MachineID: 99},
				3: {SessionID: 3, MachineID: 10, EndedAt: &endedAt},
				4: {SessionID: 4, MachineID: 10},
			},
			maxMsgID: 5,
			maxBCID:  5,
		},
	}
	inputs := []ConnectorAckInput{
		{SessionID: 10, UpTo: "bad-cursor"},
		{SessionID: 1, UpTo: "1.0"},
		{SessionID: 2, UpTo: "1.0"},
		{SessionID: 3, UpTo: "1.0"},
		{SessionID: 4, UpTo: "99.0"},
	}
	results, parsed, sessionIDs := parseConnectorAcks(inputs)
	if _, err := svc.validateParsedAcks(context.Background(), domain.Actor{MachineID: 10}, parsed, sessionIDs, results); err != nil {
		t.Fatalf("validateParsedAcks: %v", err)
	}
	seen := make(map[domain.DeliveryAckCode]bool)
	for _, res := range results {
		if !res.Code.Valid() {
			t.Fatalf("session %d: produced invalid DeliveryAckCode %q", res.SessionID, res.Code)
		}
		seen[res.Code] = true
	}
	for _, code := range domain.AllDeliveryAckCodes() {
		if !seen[code] {
			t.Fatalf("declared DeliveryAckCode %q was never produced", code)
		}
	}
}

func TestConnectorWaitRejectionCodesMatchClosedList(t *testing.T) {
	endedAt := time.Unix(1700000000, 0)
	svc := &OrchestrationService{
		repo: &ackCodesRepoStub{
			states: map[int64]domain.DeliverySessionState{
				2: {SessionID: 2, MachineID: 99, Deliverer: "connector"},
				3: {SessionID: 3, MachineID: 10, EndedAt: &endedAt, Deliverer: "connector"},
				4: {SessionID: 4, MachineID: 10, Deliverer: ""},
			},
		},
	}
	seen := make(map[domain.WaitRejectedCode]bool)
	for _, id := range []int64{1, 2, 3, 4} {
		_, rej, err := svc.classifyConnectorWaitSession(context.Background(), 10, ConnectorWaitSessionInput{SessionID: id})
		if err != nil {
			t.Fatalf("classifyConnectorWaitSession(%d): %v", id, err)
		}
		if rej == nil || !rej.Code.Valid() {
			t.Fatalf("session %d: invalid rejection %+v", id, rej)
		}
		seen[rej.Code] = true
	}
	_, _, rej, err := connectorWaitSessionCursor(ConnectorWaitSessionInput{SessionID: 5, After: "bad"}, domain.DeliverySessionState{})
	if err != nil {
		t.Fatalf("connectorWaitSessionCursor: %v", err)
	}
	if rej == nil || !rej.Code.Valid() {
		t.Fatalf("cursor rejection: invalid %+v", rej)
	}
	seen[rej.Code] = true
	for _, code := range domain.AllWaitRejectedCodes() {
		if !seen[code] {
			t.Fatalf("declared WaitRejectedCode %q was never produced", code)
		}
	}
}

type enrollVerifyMachineRepoStub struct {
	ports.MachineRepository
	rec         ports.InstallationCodeRecord
	bound       ports.InstallationBoundMachine
	retiredInto string
	retiredHit  bool
	activeCount int
}

func (r *enrollVerifyMachineRepoStub) GetInstallationCodeByHash(_ context.Context, _ string) (ports.InstallationCodeRecord, error) {
	return r.rec, nil
}

func (r *enrollVerifyMachineRepoStub) GetBoundMachineReturnInfo(_ context.Context, _ int64) (ports.InstallationBoundMachine, error) {
	return r.bound, nil
}

func (r *enrollVerifyMachineRepoStub) IsOwnerOperatorMachineName(_ context.Context, _ int64, _ string) (bool, error) {
	return false, nil
}

func (r *enrollVerifyMachineRepoStub) FindRetiredMachineMergedTarget(_ context.Context, _ int64, _ string) (string, bool, error) {
	return r.retiredInto, r.retiredHit, nil
}

func (r *enrollVerifyMachineRepoStub) CountActiveTokensForOwnerMachineName(_ context.Context, _ int64, _ string) (int, error) {
	return r.activeCount, nil
}

type enrollClockStub struct{ now time.Time }

func (c enrollClockStub) Now() time.Time { return c.now }

func TestVerifyInstallationCodeStatesMatchClosedList(t *testing.T) {
	now := time.Unix(1700000000, 0)
	expires := now.Add(time.Hour)
	ownerID := int64(42)
	machineID := int64(7)
	cases := []struct {
		name string
		repo *enrollVerifyMachineRepoStub
		mach string
	}{
		{
			name: "linked",
			repo: &enrollVerifyMachineRepoStub{
				rec:   ports.InstallationCodeRecord{MachineID: &machineID, CreatedAt: now, ExpiresAt: expires},
				bound: ports.InstallationBoundMachine{ID: machineID, Return: domain.MachineReturn{Name: "alpha"}},
			},
			mach: "alpha",
		},
		{
			name: "free",
			repo: &enrollVerifyMachineRepoStub{
				rec: ports.InstallationCodeRecord{OwnerUserID: &ownerID, CreatedAt: now, ExpiresAt: expires},
			},
			mach: "beta",
		},
		{
			name: "retired",
			repo: &enrollVerifyMachineRepoStub{
				rec:         ports.InstallationCodeRecord{OwnerUserID: &ownerID, CreatedAt: now, ExpiresAt: expires},
				retiredInto: "gamma",
				retiredHit:  true,
			},
			mach: "old-beta",
		},
		{
			name: "exists",
			repo: &enrollVerifyMachineRepoStub{
				rec:         ports.InstallationCodeRecord{OwnerUserID: &ownerID, CreatedAt: now, ExpiresAt: expires},
				activeCount: 1,
			},
			mach: "beta",
		},
	}
	seen := make(map[domain.EnrollRepoState]bool)
	for _, tc := range cases {
		svc := &EnrollmentService{machines: tc.repo, clock: enrollClockStub{now: now}}
		res, err := svc.VerifyInstallationCode(context.Background(), "hash", tc.mach)
		if err != nil {
			t.Fatalf("%s: VerifyInstallationCode: %v", tc.name, err)
		}
		if !res.State.Valid() {
			t.Fatalf("%s: produced invalid EnrollRepoState %q", tc.name, res.State)
		}
		seen[res.State] = true
	}
	for _, state := range domain.AllEnrollRepoStates() {
		if !seen[state] {
			t.Fatalf("declared EnrollRepoState %q was never produced", state)
		}
	}
}

func (*ackCodesRepoStub) GetActionByID(context.Context, int64) (domain.Action, error) {
	return domain.Action{}, domain.ErrNotFound
}
