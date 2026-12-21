package machines

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

type enrollVerifyMachineRepoStub struct {
	machinesports.InstallationCodes
	machinesports.InstallationNameChecks
	machinesports.InstallationMachines
	machinesports.InstallationTokens
	rec         machinesports.InstallationCodeRecord
	bound       machinesports.InstallationBoundMachine
	retiredInto string
	retiredHit  bool
	activeCount int
}

func (r *enrollVerifyMachineRepoStub) GetInstallationCodeByHash(_ context.Context, _ string) (machinesports.InstallationCodeRecord, error) {
	return r.rec, nil
}

func (r *enrollVerifyMachineRepoStub) GetBoundMachineReturnInfo(_ context.Context, _ int64) (machinesports.InstallationBoundMachine, error) {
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
				rec:   machinesports.InstallationCodeRecord{MachineID: &machineID, CreatedAt: now, ExpiresAt: expires},
				bound: machinesports.InstallationBoundMachine{ID: machineID, Return: domain.MachineReturn{Name: "alpha"}},
			},
			mach: "alpha",
		},
		{
			name: "free",
			repo: &enrollVerifyMachineRepoStub{
				rec: machinesports.InstallationCodeRecord{OwnerUserID: &ownerID, CreatedAt: now, ExpiresAt: expires},
			},
			mach: "beta",
		},
		{
			name: "retired",
			repo: &enrollVerifyMachineRepoStub{
				rec:         machinesports.InstallationCodeRecord{OwnerUserID: &ownerID, CreatedAt: now, ExpiresAt: expires},
				retiredInto: "gamma",
				retiredHit:  true,
			},
			mach: "old-beta",
		},
		{
			name: "exists",
			repo: &enrollVerifyMachineRepoStub{
				rec:         machinesports.InstallationCodeRecord{OwnerUserID: &ownerID, CreatedAt: now, ExpiresAt: expires},
				activeCount: 1,
			},
			mach: "beta",
		},
	}
	seen := make(map[domain.EnrollRepoState]bool)
	for _, tc := range cases {
		svc := &EnrollmentService{stores: EnrollmentStores{Codes: tc.repo, NameChecks: tc.repo, Installed: tc.repo, InstallationTokens: tc.repo}, clock: enrollClockStub{now: now}}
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
