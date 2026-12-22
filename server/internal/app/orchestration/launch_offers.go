package orchestration

// What each machine offers to a launch that names none (#2035). Every machine
// goes through planLaunch, the selection of the launch itself, so the list and
// the refusal of a launch cannot disagree. Nothing is written.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type offerKey struct{}

// isOfferContext reports whether a selection runs to describe a machine, not to
// launch: it then leaves no trace.
func isOfferContext(ctx context.Context) bool {
	offer, _ := ctx.Value(offerKey{}).(bool)
	return offer
}

// LaunchOffers says, for each of the caller's machines it may launch on, what it
// offers to the launch in, and what it lacks. in.Machine is ignored. It refuses
// what the launch would refuse whatever the machine.
func (s *Service) LaunchOffers(ctx context.Context, actor domain.Actor, in LaunchSessionInput, facts []domain.LaunchMachineFacts) (apiv3.LaunchOffersResponse, error) {
	out := apiv3.LaunchOffersResponse{
		Offers:         []apiv3.LaunchOffer{},
		OwnMachineOnly: actor.Kind == domain.ActorSession && !actor.LaunchesElsewhere,
	}
	in.Machine = ""
	// Quotas are not forecast: the launch still judges them.
	in.ConfirmExhausted = true
	prepared, err := s.launchPrepareActor(ctx, actor, in)
	if err != nil {
		return out, domain.ReadFailed(err)
	}
	// No thread is named to the selection: a refusal is never said anywhere.
	rc := launchRefusalContext{role: strings.TrimSpace(in.Role)}
	if err := s.launchCheckLiaison(ctx, actor, rc, prepared.sel); err != nil {
		return out, domain.ReadFailed(err)
	}
	if _, _, err := s.launchCheckTargetThread(ctx, actor, in, rc, prepared.sel); err != nil {
		return out, domain.ReadFailed(err)
	}
	if _, err := s.launchCheckRequest(ctx, actor, in, prepared, rc); err != nil {
		return out, domain.ReadFailed(err)
	}
	ctx = context.WithValue(ctx, offerKey{}, true)
	for _, f := range facts {
		if domain.CheckLaunchScope(actor, f.Name) != nil {
			continue
		}
		offer, err := s.launchOffer(ctx, actor, in, prepared, rc, f)
		if err != nil {
			return apiv3.LaunchOffersResponse{}, domain.ReadFailed(err)
		}
		out.Offers = append(out.Offers, offer)
	}
	domain.SortLaunchOffers(out.Offers)
	return out, nil
}

func (s *Service) launchOffer(ctx context.Context, actor domain.Actor, in LaunchSessionInput, prepared launchPrepared, rc launchRefusalContext, f domain.LaunchMachineFacts) (apiv3.LaunchOffer, error) {
	offer := apiv3.LaunchOffer{
		Machine:        f.Name,
		Load:           f.Load,
		SessionsAtWork: f.SessionsAtWork,
		Tools:          []string{},
		Missing:        []apiv3.LaunchMissing{},
	}
	mach, err := s.machines.GetMachineByOwnerAndName(ctx, actor.UserID, f.Name)
	if err != nil {
		return offer, fmt.Errorf("lookup machine %q: %w", f.Name, err)
	}
	snap, err := s.loadLaunchMachineSnapshot(ctx, actor.UserID, mach.ID)
	if err != nil {
		return offer, err
	}
	repo, folder := strings.TrimSpace(in.Repo), strings.TrimSpace(in.CWD)
	if folder == "" && repo != "" {
		repo, folder = resolveLaunchRepository(repo, snap.installations, nil, snap.choices)
	}
	marks, err := s.launchProjectMarks(ctx, actor.UserID, mach.ID, repo, folder, snap.installations)
	if err != nil {
		return offer, err
	}
	for _, inst := range domain.InstallationsForProject(snap.unsuspended, snap.ownerAccounts, marks) {
		if !slices.Contains(offer.Tools, inst.Tool) {
			offer.Tools = append(offer.Tools, inst.Tool)
		}
	}
	slices.Sort(offer.Tools)
	offer.Project = domain.LaunchProjectStateOf(prepared.normalizedTool, snap.installations, repo, folder, in.CWD, snap.choices)

	// A launch does not refuse these two: the machine could not run it.
	if f.Offline {
		offer.Missing = append(offer.Missing, apiv3.LaunchMissing{Code: apiv3.LaunchMissingOffline})
	}
	if offer.Project == apiv3.LaunchProjectAbsent {
		offer.Missing = append(offer.Missing, apiv3.LaunchMissing{Code: apiv3.LaunchMissingProjectAbsent})
	}
	in.Machine, prepared.machineName = mach.Name, mach.Name
	_, err = s.planLaunch(ctx, actor, in, prepared, rc, nil)
	var ref *domain.Refusal
	switch {
	case errors.As(err, &ref) && !errors.Is(err, domain.ErrUnavailable):
		offer.Missing = append(offer.Missing, domain.LaunchMissingFor(ref, len(snap.declared), len(snap.available)))
	case err != nil:
		return offer, err
	}
	return offer, nil
}
