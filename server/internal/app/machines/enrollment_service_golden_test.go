package machines

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testgolden"
)

var goldenNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

// enrollGoldenFake plays every port of EnrollmentService and logs each call, so
// the golden files keep the order of the checks and the transaction bounds.
type enrollGoldenFake struct {
	calls []string
	fail  map[string]error
	user  domain.User
	enr   domain.Enrollment

	machine   domain.Machine
	back      domain.MachineReturn
	hasActive bool
	conflicts int
}

func (f *enrollGoldenFake) log(name string, args ...any) error {
	f.calls = append(f.calls, strings.TrimSpace(name+" "+fmt.Sprint(args...)))
	return f.fail[name]
}

func (f *enrollGoldenFake) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	_ = f.log("tx.begin")
	err := fn(ctx)
	if err != nil {
		_ = f.log("tx.rollback")
		return err
	}
	return f.log("tx.commit")
}

func (f *enrollGoldenFake) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return f.WithinTx(ctx, fn)
}

func (f *enrollGoldenFake) Now() time.Time { return goldenNow }

func (f *enrollGoldenFake) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	return f.user, f.log("GetUserByID", id)
}

func (f *enrollGoldenFake) GetUserByLogin(_ context.Context, login string) (domain.User, error) {
	return f.user, f.log("GetUserByLogin", login)
}

func (f *enrollGoldenFake) CreateEnrollment(_ context.Context, e domain.Enrollment) (domain.Enrollment, error) {
	err := f.log("CreateEnrollment", fmt.Sprintf("owner=%d hash=%d code=%d machine=%s account=%s kind=%s requested=%s expires=%s ip=%s interval=%d",
		*e.OwnerUserID, len(e.DeviceCodeHash), len(e.UserCode), e.MachineName, e.Account, e.Kind,
		e.RequestedAt.Format(time.TimeOnly), e.ExpiresAt.Format(time.TimeOnly), e.RequestedIP, e.IntervalSeconds))
	if f.conflicts > 0 {
		f.conflicts--
		return domain.Enrollment{}, domain.ErrConflict
	}
	e.ID, e.DeviceCodeHash, e.UserCode = 7, "", ""
	return e, err
}

func (f *enrollGoldenFake) GetEnrollmentByUserCode(_ context.Context, code string) (domain.Enrollment, error) {
	return f.enr, f.log("GetEnrollmentByUserCode", code)
}

func (f *enrollGoldenFake) GetEnrollmentByDeviceCodeHash(_ context.Context, hash string) (domain.Enrollment, error) {
	return f.enr, f.log("GetEnrollmentByDeviceCodeHash", len(hash))
}

func (f *enrollGoldenFake) MarkEnrollmentDelivered(_ context.Context, id int64, _ time.Time) error {
	return f.log("MarkEnrollmentDelivered", id)
}

func (f *enrollGoldenFake) TouchEnrollmentPoll(_ context.Context, id int64, _ time.Time) error {
	return f.log("TouchEnrollmentPoll", id)
}

func (f *enrollGoldenFake) ApproveEnrollment(_ context.Context, id, owner int64, by string, _ time.Time) (domain.Enrollment, error) {
	return f.enr, f.log("ApproveEnrollment", id, " ", owner, " ", by)
}

func (f *enrollGoldenFake) ApproveEnrollmentWithOptions(_ context.Context, id, owner int64, name string, replace bool, by string, _ time.Time) (domain.Enrollment, error) {
	out := f.enr
	out.State = "approved"
	return out, f.log("ApproveEnrollmentWithOptions", id, " ", owner, " ", name, " ", replace, " ", by)
}

func (f *enrollGoldenFake) DenyEnrollment(_ context.Context, id int64, by, note string, _ time.Time) (domain.Enrollment, error) {
	return f.enr, f.log("DenyEnrollment", id, " ", by, " ", note)
}

func (f *enrollGoldenFake) GetMachineByID(_ context.Context, id int64) (domain.Machine, error) {
	return f.machine, f.log("GetMachineByID", id)
}

func (f *enrollGoldenFake) GetMachineByOwnerAndName(_ context.Context, owner int64, name string) (domain.Machine, error) {
	return f.machine, f.log("GetMachineByOwnerAndName", owner, " ", name)
}

func (f *enrollGoldenFake) CreateMachine(_ context.Context, m domain.Machine) (domain.Machine, error) {
	err := f.log("CreateMachine", m.OwnerUserID, " ", m.Name, " ", m.Kind)
	m.ID = 30
	return m, err
}

func (f *enrollGoldenFake) ListMachines(context.Context, int64, bool) ([]domain.Machine, error) {
	return nil, f.log("ListMachines")
}

func (f *enrollGoldenFake) GetMachineByTokenHash(context.Context, string) (domain.Machine, domain.MachineToken, domain.User, error) {
	return f.machine, domain.MachineToken{}, f.user, f.log("GetMachineByTokenHash")
}

func (f *enrollGoldenFake) TouchMachineToken(context.Context, int64, string, time.Time) error {
	return f.log("TouchMachineToken")
}

func (f *enrollGoldenFake) RevokeActiveMachineTokens(_ context.Context, id int64, by, reason string, _ time.Time) error {
	return f.log("RevokeActiveMachineTokens", id, " ", by, " ", reason)
}

func (f *enrollGoldenFake) CreateMachineToken(_ context.Context, tok domain.MachineToken) (domain.MachineToken, error) {
	return tok, f.log("CreateMachineToken", fmt.Sprintf("machine=%d hash=%d via=%s enrollment=%d", tok.MachineID, len(tok.TokenHash), tok.IssuedVia, *tok.EnrollmentID))
}

func (f *enrollGoldenFake) IsMachineTokenActive(context.Context, int64, int64) (bool, error) {
	return f.hasActive, f.log("IsMachineTokenActive")
}

func (f *enrollGoldenFake) HasActiveMachineToken(_ context.Context, id int64) (bool, error) {
	return f.hasActive, f.log("HasActiveMachineToken", id)
}

func (f *enrollGoldenFake) EndMachineSessions(_ context.Context, id int64, reason domain.SessionEndReason, _ time.Time) (int64, error) {
	return 0, f.log("EndMachineSessions", id, " ", reason)
}

func (f *enrollGoldenFake) LockMachineReturn(_ context.Context, id int64) (domain.MachineReturn, error) {
	return f.back, f.log("LockMachineReturn", id)
}

func (f *enrollGoldenFake) BringMachineBack(_ context.Context, id int64, _ time.Time) error {
	return f.log("BringMachineBack", id)
}

func (f *enrollGoldenFake) service() *EnrollmentService {
	return NewEnrollmentService(f, f, EnrollmentStores{
		Machines: f, Tokens: f, Lifecycle: f, Enrollments: f, Decisions: f,
	}, f)
}

type enrollGoldenResult struct {
	Case    string
	Outcome []string
	Calls   []string
}

// describeOutcome keeps everything a caller can observe of an error.
func describeOutcome(err error, success any) []string {
	if err == nil {
		return []string{fmt.Sprintf("ok %+v", success)}
	}
	out := []string{"error " + err.Error()}
	var ref *domain.Refusal
	if errors.As(err, &ref) {
		out = append(out, fmt.Sprintf("status %d code %s", ref.HTTPStatus(), ref.Code),
			"why "+ref.Why, "what "+ref.WhatToDo, fmt.Sprintf("kind %v fields %v", ref.Kind, ref.Fields))
	}
	return out
}

func TestRequestEnrollmentGolden(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	valid := RequestEnrollmentInput{Machine: "devbox", Account: " Alice ", RequestedIP: "192.0.2.1"}
	cases := []struct {
		name string
		in   RequestEnrollmentInput
		fake enrollGoldenFake
	}{
		{name: "bad machine first", in: RequestEnrollmentInput{Machine: "", Account: "", Kind: "x"}},
		{name: "bad account before kind", in: RequestEnrollmentInput{Machine: "devbox", Account: " ", Kind: "x"}},
		{name: "long account", in: RequestEnrollmentInput{Machine: "devbox", Account: strings.Repeat("a", 64)}},
		{name: "bad kind", in: RequestEnrollmentInput{Machine: "devbox", Account: "alice", Kind: "x"}},
		{name: "unknown account", in: valid, fake: enrollGoldenFake{fail: map[string]error{"GetUserByLogin": domain.ErrNotFound}}},
		{name: "account lookup fails", in: valid, fake: enrollGoldenFake{fail: map[string]error{"GetUserByLogin": boom}}},
		{name: "store fails", in: valid, fake: enrollGoldenFake{fail: map[string]error{"CreateEnrollment": boom}}},
		{name: "one code collision", in: valid, fake: enrollGoldenFake{conflicts: 1}},
		{name: "five code collisions", in: valid, fake: enrollGoldenFake{conflicts: 5}},
		{name: "application", in: RequestEnrollmentInput{Machine: "devbox", Account: "alice", Kind: " application "}},
	}
	var got []enrollGoldenResult
	for _, c := range cases {
		f := c.fake
		f.user = domain.User{ID: 2, Login: "alice"}
		res, err := f.service().RequestEnrollment(context.Background(), c.in)
		success := ""
		if err == nil {
			success = fmt.Sprintf("id=%d device=%d expires_in=%d machine=%s", res.Enrollment.ID, len(res.DeviceCode), res.ExpiresIn, res.Enrollment.MachineName)
		}
		got = append(got, enrollGoldenResult{c.name, describeOutcome(err, success), f.calls})
	}
	testgolden.Assert(t, "enrollment_request", got)
}

func TestApproveEnrollmentGolden(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	admin := domain.Actor{Kind: domain.ActorOperator, PlatformAdmin: true, UserID: 2, UserLogin: "Alice"}
	other := int64(9)
	cases := []struct {
		name  string
		code  string
		actor *domain.Actor
		opts  ApproveEnrollmentOptions
		edit  func(*enrollGoldenFake)
	}{
		{name: "not admin before code", code: "x", actor: &domain.Actor{Kind: domain.ActorOperator}},
		{name: "malformed code", code: "abc"},
		{name: "unknown code", edit: func(f *enrollGoldenFake) { f.fail["GetEnrollmentByUserCode"] = domain.ErrNotFound }},
		{name: "lookup fails", edit: func(f *enrollGoldenFake) { f.fail["GetEnrollmentByUserCode"] = boom }},
		{name: "expired before state", edit: func(f *enrollGoldenFake) { f.enr.ExpiresAt, f.enr.State = goldenNow, "rejected" }},
		{name: "decided before name", opts: ApproveEnrollmentOptions{Machine: "!"}, edit: func(f *enrollGoldenFake) { f.enr.State = "approved" }},
		{name: "bad name before account", opts: ApproveEnrollmentOptions{Machine: "!"}, edit: func(f *enrollGoldenFake) { f.enr.Account = "" }},
		{name: "no account", edit: func(f *enrollGoldenFake) { f.enr.Account = " " }},
		{name: "other account", edit: func(f *enrollGoldenFake) { f.enr.Account = "bob" }},
		{name: "login looked up", actor: &domain.Actor{Kind: domain.ActorOperator, PlatformAdmin: true, UserID: 2}},
		{name: "login lookup fails", actor: &domain.Actor{Kind: domain.ActorOperator, PlatformAdmin: true, UserID: 2}, edit: func(f *enrollGoldenFake) { f.fail["GetUserByID"] = boom }},
		{name: "no login no user", actor: &domain.Actor{Kind: domain.ActorOperator, PlatformAdmin: true}},
		{name: "other owner", edit: func(f *enrollGoldenFake) { f.enr.OwnerUserID = &other }},
		{name: "no user id skips machine checks", actor: &domain.Actor{Kind: domain.ActorOperator, PlatformAdmin: true, UserLogin: "alice"}},
		{name: "new machine"},
		{name: "renamed", opts: ApproveEnrollmentOptions{Machine: " other-box ", Replace: true}},
		{name: "operator entry before kind", edit: func(f *enrollGoldenFake) { existing(f); f.machine.IsOperator, f.machine.Kind = true, "application" }},
		{name: "kind mismatch", edit: func(f *enrollGoldenFake) { existing(f); f.machine.Kind = "application" }},
		{name: "lock fails", edit: func(f *enrollGoldenFake) { existing(f); f.fail["LockMachineReturn"] = boom }},
		{name: "merged before active", edit: func(f *enrollGoldenFake) { existing(f); f.back, f.hasActive = mergedAway(), true }},
		{name: "token check fails", edit: func(f *enrollGoldenFake) { existing(f); f.fail["HasActiveMachineToken"] = boom }},
		{name: "active token", edit: func(f *enrollGoldenFake) { existing(f); f.hasActive = true }},
		{name: "active token replaced", opts: ApproveEnrollmentOptions{Replace: true}, edit: func(f *enrollGoldenFake) { existing(f); f.hasActive = true }},
		{name: "machine lookup fails", edit: func(f *enrollGoldenFake) { f.fail["GetMachineByOwnerAndName"] = boom }},
		{name: "decided concurrently", edit: func(f *enrollGoldenFake) { f.fail["ApproveEnrollmentWithOptions"] = domain.ErrNotFound }},
		{name: "approve fails", edit: func(f *enrollGoldenFake) { f.fail["ApproveEnrollmentWithOptions"] = boom }},
		{name: "commit fails", edit: func(f *enrollGoldenFake) { f.fail["tx.commit"] = boom }},
	}
	var got []enrollGoldenResult
	for _, c := range cases {
		f := &enrollGoldenFake{
			fail: map[string]error{"GetMachineByOwnerAndName": domain.ErrNotFound},
			user: domain.User{ID: 2, Login: " ALICE "},
			enr: domain.Enrollment{ID: 7, State: "pending", MachineName: "devbox", Account: "alice", Kind: "machine",
				ExpiresAt: goldenNow.Add(time.Minute)},
		}
		if c.edit != nil {
			c.edit(f)
		}
		code, actor := c.code, admin
		if code == "" {
			code = "abc-234"
		}
		if c.actor != nil {
			actor = *c.actor
		}
		res, err := f.service().ApproveEnrollmentWithOptions(context.Background(), actor, code, c.opts)
		got = append(got, enrollGoldenResult{c.name, describeOutcome(err, fmt.Sprintf("id=%d state=%s", res.ID, res.State)), f.calls})
	}
	testgolden.Assert(t, "enrollment_approve", got)
}

// mergedAway is a machine that was merged into another one.
func mergedAway() domain.MachineReturn {
	at := goldenNow.Add(-time.Hour)
	return domain.MachineReturn{Name: "devbox", RetiredAt: &at, MergedInto: "target"}
}

// existing makes the machine of the enrollment already known.
func existing(f *enrollGoldenFake) {
	delete(f.fail, "GetMachineByOwnerAndName")
	f.machine = domain.Machine{ID: 20, Name: "devbox", Kind: "machine"}
}

func TestExchangeTokenGolden(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	owner, zero := int64(2), int64(0)
	state := func(s string) func(*enrollGoldenFake) {
		return func(f *enrollGoldenFake) { f.enr.State = s }
	}
	failing := func(method string, err error) func(*enrollGoldenFake) {
		return func(f *enrollGoldenFake) { f.fail[method] = err }
	}
	onExisting := func(edit func(*enrollGoldenFake)) func(*enrollGoldenFake) {
		return func(f *enrollGoldenFake) { existing(f); edit(f) }
	}
	retired := goldenNow.Add(-time.Hour)
	cases := []struct {
		name string
		code string
		edit func(*enrollGoldenFake)
	}{
		{name: "no device code", code: "  "},
		{name: "unknown", edit: failing("GetEnrollmentByDeviceCodeHash", domain.ErrNotFound)},
		{name: "lookup fails", edit: failing("GetEnrollmentByDeviceCodeHash", boom)},
		{name: "poll touch failure ignored", edit: failing("TouchEnrollmentPoll", boom)},
		{name: "expired before state", edit: func(f *enrollGoldenFake) { f.enr.ExpiresAt, f.enr.State = goldenNow, "pending" }},
		{name: "pending", edit: state("pending")},
		{name: "rejected", edit: state("rejected")},
		{name: "delivered", edit: state("delivered")},
		{name: "other state", edit: state("expired")},
		{name: "no owner", edit: func(f *enrollGoldenFake) { f.enr.OwnerUserID = nil }},
		{name: "zero owner", edit: func(f *enrollGoldenFake) { f.enr.OwnerUserID = &zero }},
		{name: "new machine"},
		{name: "machine lookup fails", edit: failing("GetMachineByOwnerAndName", boom)},
		{name: "machine creation fails", edit: failing("CreateMachine", boom)},
		{name: "existing machine", edit: existing},
		{name: "operator entry before kind", edit: onExisting(func(f *enrollGoldenFake) { f.machine.IsOperator, f.machine.Kind = true, "application" })},
		{name: "kind mismatch", edit: onExisting(func(f *enrollGoldenFake) { f.machine.Kind = "application" })},
		{name: "lock fails", edit: onExisting(failing("LockMachineReturn", boom))},
		{name: "merged", edit: onExisting(func(f *enrollGoldenFake) { f.back = mergedAway() })},
		{name: "retired after approval", edit: onExisting(func(f *enrollGoldenFake) {
			granted := retired.Add(-time.Hour)
			f.back.RetiredAt, f.enr.DecidedAt = &retired, &granted
		})},
		{name: "retired without decision date", edit: onExisting(func(f *enrollGoldenFake) { f.back.RetiredAt = &retired })},
		{name: "retired brought back", edit: onExisting(func(f *enrollGoldenFake) {
			granted := goldenNow
			f.back.RetiredAt, f.enr.DecidedAt = &retired, &granted
		})},
		{name: "bring back fails", edit: onExisting(func(f *enrollGoldenFake) {
			granted := goldenNow
			f.back.RetiredAt, f.enr.DecidedAt = &retired, &granted
			f.fail["BringMachineBack"] = boom
		})},
		{name: "token check fails", edit: onExisting(failing("HasActiveMachineToken", boom))},
		{name: "active token not approved", edit: onExisting(func(f *enrollGoldenFake) { f.hasActive = true })},
		{name: "active token replaced", edit: onExisting(func(f *enrollGoldenFake) { f.hasActive, f.enr.ReplaceActive = true, true })},
		{name: "revoke fails", edit: onExisting(func(f *enrollGoldenFake) {
			f.hasActive, f.enr.ReplaceActive = true, true
			f.fail["RevokeActiveMachineTokens"] = boom
		})},
		{name: "end sessions fails", edit: onExisting(func(f *enrollGoldenFake) {
			f.hasActive, f.enr.ReplaceActive = true, true
			f.fail["EndMachineSessions"] = boom
		})},
		{name: "token creation fails", edit: failing("CreateMachineToken", boom)},
		{name: "delivery mark fails", edit: failing("MarkEnrollmentDelivered", boom)},
		{name: "commit fails", edit: failing("tx.commit", boom)},
	}
	var got []enrollGoldenResult
	for _, c := range cases {
		f := &enrollGoldenFake{
			fail: map[string]error{"GetMachineByOwnerAndName": domain.ErrNotFound},
			enr: domain.Enrollment{ID: 7, State: "approved", OwnerUserID: &owner, MachineName: "devbox", Kind: "machine",
				DecidedBy: "alice", ExpiresAt: goldenNow.Add(time.Minute)},
		}
		if c.edit != nil {
			c.edit(f)
		}
		code := c.code
		if code == "" {
			code = " device "
		}
		res, err := f.service().ExchangeToken(context.Background(), code)
		success := fmt.Sprintf("token_prefix=%t token_len=%d machine=%s kind=%s replaced=%t",
			strings.HasPrefix(res.Token, "agora2-"), len(res.Token), res.Machine, res.Kind, res.Replaced)
		if err != nil && res != (ExchangeTokenResult{}) {
			t.Fatalf("%s: a failed exchange returned %+v", c.name, res)
		}
		got = append(got, enrollGoldenResult{c.name, describeOutcome(err, success), f.calls})
	}
	testgolden.Assert(t, "enrollment_exchange", got)
}
