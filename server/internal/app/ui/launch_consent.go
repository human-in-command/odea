package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// consentState is an installation awaiting consent with its last request.
type consentState struct {
	row     uiports.ConsentInstallationRow
	request *apiv3.LaunchConsentRequest
}

func (s *Service) consentStates(ctx context.Context, ownerUserID int64) ([]consentState, error) {
	rows, err := s.stores.LaunchConsent.ListConsentAwaitingInstallations(ctx, ownerUserID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.Installation.ID
	}
	actions, err := s.stores.LaunchConsent.ListLastConsentActions(ctx, ids)
	if err != nil {
		return nil, err
	}
	last := make(map[int64]uiports.ConsentActionRow, len(actions))
	for _, a := range actions {
		last[a.InstallationID] = a
	}
	out := make([]consentState, len(rows))
	for i, row := range rows {
		out[i].row = row
		if a, ok := last[row.Installation.ID]; ok {
			out[i].request = domain.LaunchConsentRequestOf(a.ActionID, a.State, a.FinishedAt, row.Installation.MeasuredAt, a.Result)
		}
	}
	return out, nil
}

// LaunchConsentRequests returns, by installation, what became of the consent
// the owner gave where it is still awaited.
func (s *Service) LaunchConsentRequests(ctx context.Context, ownerUserID int64) (map[int64]*apiv3.LaunchConsentRequest, error) {
	states, err := s.consentStates(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]*apiv3.LaunchConsentRequest, len(states))
	for _, st := range states {
		if st.request != nil {
			out[st.row.Installation.ID] = st.request
		}
	}
	return out, nil
}

// LaunchConsentCards returns one card per machine and tool that wait for the
// owner: the machine connected and the tool not excluded.
func (s *Service) LaunchConsentCards(ctx context.Context, ownerUserID int64) ([]apiv3.LaunchConsentCard, error) {
	out := make([]apiv3.LaunchConsentCard, 0)
	states, err := s.consentStates(ctx, ownerUserID)
	if err != nil || len(states) == 0 {
		return out, err
	}
	excluded, err := s.excludedTools(ctx, ownerUserID)
	if err != nil {
		return out, err
	}
	now := s.clock.Now().UTC()
	for _, st := range states {
		inst := st.row.Installation
		alive := domain.IsMachineOnline(domain.MachineLiveness{ConnectorSeenAt: st.row.LastActivityAt}, now, domain.MachineConnectorWindow, domain.MachineSessionWindow)
		if !alive || excluded(inst) {
			continue
		}
		out = append(out, apiv3.LaunchConsentCard{
			MachineID: inst.MachineID,
			Machine:   inst.MachineName,
			Tool:      inst.Tool,
			Kind:      domain.ReadCapabilities(inst.Capabilities).LaunchConsent.Kind,
			Request:   st.request,
		})
	}
	return out, nil
}

// excludedTools reads the owner's decisions and reports whether one keeps an
// installation's tool out.
func (s *Service) excludedTools(ctx context.Context, ownerUserID int64) (func(domain.Installation) bool, error) {
	choices, err := s.stores.Launch.ListLaunchInventoryChoices(ctx, ownerUserID)
	if err != nil {
		return nil, fmt.Errorf("list inventory choices: %w", err)
	}
	byMachine := make(map[int64][]domain.InventoryChoice)
	for _, c := range choices {
		byMachine[c.MachineID] = append(byMachine[c.MachineID], domain.InventoryChoice{Kind: c.Kind, Key: c.Key, State: c.State})
	}
	return func(inst domain.Installation) bool {
		state := domain.ToolDecisionsOf(byMachine[inst.MachineID]).StateOf(inst.Tool)
		if state == "" {
			state = string(domain.ReadCapabilities(inst.Capabilities).State)
		}
		return strings.EqualFold(strings.TrimSpace(state), "excluded")
	}, nil
}

// LaunchConsentGiven is the consent recorded for the connector to carry out.
type LaunchConsentGiven struct {
	MachineID int64
	Request   apiv3.LaunchConsentRequest
}

// GiveLaunchConsent records that the signed-in owner of the machine consents to
// what `tool` waits for there. Only that human may: no agent, machine or session
// credential passes requireUIActor. A consent still on its way is not doubled.
func (s *Service) GiveLaunchConsent(ctx context.Context, actor domain.Actor, machineID int64, tool string) (LaunchConsentGiven, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return LaunchConsentGiven{}, err
	}
	machine, err := s.ownedActiveMachine(ctx, userID, machineID)
	if err != nil {
		return LaunchConsentGiven{}, err
	}
	states, err := s.consentStates(ctx, userID)
	if err != nil {
		return LaunchConsentGiven{}, err
	}
	var target *consentState
	for i := range states {
		if inst := states[i].row.Installation; inst.MachineID == machine.ID && inst.Tool == tool {
			target = &states[i]
			break
		}
	}
	if target == nil {
		return LaunchConsentGiven{}, domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Tool %q on machine %q does not wait for a consent.", tool, machine.Name),
			"Reload the Machines page.",
		)
	}
	given := LaunchConsentGiven{MachineID: machine.ID}
	if target.request != nil && target.request.State == apiv3.LaunchConsentRequestPending {
		given.Request = *target.request
		return given, nil
	}
	excluded, err := s.excludedTools(ctx, userID)
	if err != nil {
		return LaunchConsentGiven{}, err
	}
	if excluded(target.row.Installation) {
		return LaunchConsentGiven{}, domain.Conflict(
			apiv3.CodeToolExcluded,
			fmt.Sprintf("Tool %q on machine %q is excluded by its owner.", tool, machine.Name),
			"Include it again on the Machines page (Use), then give the consent.",
		)
	}
	parameters, err := json.Marshal(struct {
		MachineID int64  `json:"machine_id"`
		Tool      string `json:"tool"`
	}{machine.ID, target.row.Installation.Tool})
	if err != nil {
		return LaunchConsentGiven{}, fmt.Errorf("encode consent parameters: %w", err)
	}
	handle := actor.Handle()
	if handle == "" {
		handle = "operator"
	}
	actionID, err := s.stores.LaunchConsent.CreateConsentAction(ctx, target.row.Installation.ID, handle, parameters, s.clock.Now().UTC())
	if err != nil {
		return LaunchConsentGiven{}, err
	}
	given.Request = apiv3.LaunchConsentRequest{ActionID: actionID, State: apiv3.LaunchConsentRequestPending}
	return given, nil
}
