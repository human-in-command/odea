package launch

import (
	"context"
	"reflect"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const offerCaps = `{"models":["claude-sonnet-5-5"],"repositories":[{"name":"app","path":"/home/dev/app"}]}`

func offerEnv(caps, tool string, choices ...domain.InventoryChoice) (*Service, *spawnCatalogTestOrchRepo, *spawnCatalogTestEventBus) {
	var installations []domain.Installation
	if tool != "" {
		installations = []domain.Installation{{ID: 1, MachineID: 10, Tool: tool, Capabilities: []byte(caps)}}
	}
	threads := map[int64]domain.Thread{303: {ID: 303, State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal}}
	svc, repo, bus := newSpawnCatalogTestEnv(installations, threads, []domain.Thread{threads[303]})
	repo.choices = choices
	return svc, repo, bus
}

func approved(path string) domain.InventoryChoice {
	return domain.InventoryChoice{MachineID: 10, Kind: "repository", Key: path, State: "confirmed"}
}

// Each thing the list says a machine lacks is something the launch refuses, and
// a machine the list says able is launched on. Offline and an absent project are
// the two facts the launch does not refuse itself.
func TestLaunchOfferAgreesWithTheLaunch(t *testing.T) {
	base := LaunchSessionInput{Level: "standard", Repo: "app", Role: "Helper", Brief: "Do this."}
	with := func(change func(*LaunchSessionInput)) LaunchSessionInput {
		in := base
		change(&in)
		return in
	}
	imposed := func(change func(*LaunchSessionInput)) LaunchSessionInput {
		return with(func(in *LaunchSessionInput) {
			in.Level, in.Tool, in.Because = "", "claude-code", "asked"
			change(in)
		})
	}
	excluded := domain.InventoryChoice{MachineID: 10, Kind: "tool", Key: "claude-code", State: "excluded"}
	ok := approved("/home/dev/app")
	waiting := `{"models":["claude-sonnet-5-5"],"repositories":[{"name":"app","path":"/home/dev/app"}],` +
		`"launch_consent":{"kind":"unprompted_actions","state":"required"}}`

	cases := []struct {
		name    string
		caps    string
		tool    string
		choices []domain.InventoryChoice
		in      LaunchSessionInput
		offline bool
		want    []apiv3.LaunchMissingReason
		project apiv3.LaunchProjectState
	}{
		{name: "able", caps: offerCaps, tool: "claude-code", choices: []domain.InventoryChoice{ok}, in: base, project: apiv3.LaunchProjectApproved},
		{name: "no agent", choices: []domain.InventoryChoice{ok}, in: base, project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingNoAgent}},
		{name: "no accepted tool", caps: offerCaps, tool: "claude-code", choices: []domain.InventoryChoice{ok, excluded}, in: base, project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingNoAcceptedTool}},
		{name: "consent required", caps: waiting, tool: "claude-code", choices: []domain.InventoryChoice{ok}, in: base, project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingToolConsentRequired}},
		{name: "consent required for the tool asked", caps: waiting, tool: "claude-code", choices: []domain.InventoryChoice{ok},
			in: imposed(func(*LaunchSessionInput) {}), project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingToolConsentRequired}},
		{name: "tool not offered", caps: offerCaps, tool: "claude-code", choices: []domain.InventoryChoice{ok},
			in: imposed(func(in *LaunchSessionInput) { in.Tool = "codex" }), project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingToolNotOffered}},
		{name: "model not offered", caps: offerCaps, tool: "claude-code", choices: []domain.InventoryChoice{ok},
			in: imposed(func(in *LaunchSessionInput) { in.Model = "claude-opus-5" }), project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingModelNotOffered}},
		{name: "project not approved", caps: offerCaps, tool: "claude-code", in: base, project: apiv3.LaunchProjectNotApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingProjectNotApproved}},
		{name: "isolation", caps: `{"models":["gpt-6"],"repositories":[{"name":"app","path":"/home/dev/app"}]}`, tool: "codex", choices: []domain.InventoryChoice{ok},
			in: imposed(func(in *LaunchSessionInput) { in.Tool, in.Isolation = "codex", "worktree" }), project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingIsolationUnsupported}},
		{name: "project absent", caps: offerCaps, tool: "claude-code", choices: []domain.InventoryChoice{ok},
			in: with(func(in *LaunchSessionInput) { in.Repo = "other" }), project: apiv3.LaunchProjectAbsent,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingProjectAbsent}},
		{name: "undeclared folder", caps: offerCaps, tool: "claude-code", choices: []domain.InventoryChoice{ok},
			in: with(func(in *LaunchSessionInput) { in.Repo, in.CWD = "", "/home/dev/elsewhere" }), project: apiv3.LaunchProjectUnknown},
		{name: "offline", caps: offerCaps, tool: "claude-code", choices: []domain.InventoryChoice{ok}, in: base, offline: true, project: apiv3.LaunchProjectApproved,
			want: []apiv3.LaunchMissingReason{apiv3.LaunchMissingOffline}},
	}
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, bus := offerEnv(c.caps, c.tool, c.choices...)
			in := c.in
			in.ThreadID = 303
			facts := []domain.LaunchMachineFacts{{Name: "workstation", Offline: c.offline}}
			list, err := svc.LaunchOffers(ctx, operator, in, facts)
			if err != nil || len(list.Offers) != 1 {
				t.Fatalf("LaunchOffers = %+v, %v", list, err)
			}
			var got []apiv3.LaunchMissingReason
			for _, m := range list.Offers[0].Missing {
				got = append(got, m.Code)
			}
			if !reflect.DeepEqual(got, c.want) || list.Offers[0].Project != c.project {
				t.Fatalf("missing %+v, project %q; want %v, %q", list.Offers[0].Missing, list.Offers[0].Project, c.want, c.project)
			}
			if len(repo.createdActions) != 0 || len(repo.sysMsgs) != 0 || len(bus.events) != 0 {
				t.Fatalf("listing wrote actions %+v, lines %+v, events %+v", repo.createdActions, repo.sysMsgs, bus.events)
			}
			in.Machine = "workstation"
			_, err = svc.LaunchSession(ctx, operator, in)
			launchOnly := c.offline || c.project == apiv3.LaunchProjectAbsent
			if refused := len(c.want) > 0 && !launchOnly; refused != (err != nil) {
				t.Fatalf("listed %v, launch error = %v", c.want, err)
			}
		})
	}
}

type markedOrchRepo struct {
	*lot1aOrchRepo
	projects []domain.ProjectIndexRepo
}

func (r *markedOrchRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return domain.NewProjectIndex(r.projects, nil, nil, []domain.ProjectIndexPresence{
		{RepositoryID: 1, MachineID: 10, Path: "/home/dev/client-site"},
	}), nil
}

func TestLaunchOfferOfAClientProject(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := offerEnv(`{"models":["gpt-6"]}`, "codex", approved("/home/dev/client-site"))
	marked := &markedOrchRepo{lot1aOrchRepo: &repo.lot1aOrchRepo, projects: []domain.ProjectIndexRepo{{ID: 1, CanonicalKey: "k1", DisplayName: "Client site", ClientZDR: true}}}
	accountStores := spawnCatalogAccountStores(repo)
	accountStores.ProjectMarks = marked
	setTestAccountStores(svc, accountStores)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	in := LaunchSessionInput{Level: "standard", CWD: "/home/dev/client-site", Role: "Helper"}
	list, err := svc.LaunchOffers(ctx, operator, in, []domain.LaunchMachineFacts{{Name: "workstation"}})
	if err != nil {
		t.Fatal(err)
	}
	offer := list.Offers[0]
	if len(offer.Tools) != 0 || len(offer.Missing) != 1 || offer.Missing[0].Code != apiv3.LaunchMissingProjectToolsExcluded {
		t.Fatalf("offer = %+v", offer)
	}
	in.Machine = "workstation"
	_, err = svc.LaunchSession(ctx, operator, in)
	assertRefusal(t, err, 409, domain.CodeClientZDRRequired)
}

// A session that launches on its own machine only is offered that one, and is
// told so; a request the launch refuses on any machine is refused as such.
func TestLaunchOffersStayInTheCallersScope(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := offerEnv(offerCaps, "claude-code", approved("/home/dev/app"))
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 5, SessionID: 55, MachineID: 10, MachineName: "workstation"}
	in := LaunchSessionInput{Level: "standard", Repo: "app", Role: "Helper"}
	facts := []domain.LaunchMachineFacts{{Name: "laptop"}, {Name: "workstation"}}

	list, err := svc.LaunchOffers(ctx, session, in, facts)
	if err != nil || !list.OwnMachineOnly || len(list.Offers) != 1 || list.Offers[0].Machine != "workstation" {
		t.Fatalf("LaunchOffers = %+v, %v", list, err)
	}
	empty, err := svc.LaunchOffers(ctx, session, in, nil)
	if err != nil || len(empty.Offers) != 0 {
		t.Fatalf("no machine: %+v, %v", empty, err)
	}
	in.Level = ""
	_, err = svc.LaunchOffers(ctx, session, in, facts)
	assertRefusal(t, err, 409, apiv3.CodeLevelRequired)
}
