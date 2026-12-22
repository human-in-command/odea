// The launch consent of a tool (contract.AsksLaunchConsent): declared with the
// installation, checked again before each launch, recorded on the owner's
// action.
package connector

import (
	"fmt"
	"maps"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// launchConsent: what a launch of tool `name` in `folder` would find; nil when
// there is nothing to ask for or it cannot be told.
func (c *Connector) launchConsent(name, folder string) *apiv3.LaunchConsent {
	asks, ok := c.tool(name).(contract.AsksLaunchConsent)
	if !ok {
		return nil
	}
	return asks.LaunchConsent(c.LaunchPermission(name), c.toolConf(name).Env, folder)
}

// installationConsent: the consent declared for an installation, only for a
// tool that could otherwise be launched here.
func (c *Connector) installationConsent(name string) *apiv3.LaunchConsent {
	launches, ok := c.tool(name).(contract.Launches)
	if !ok {
		return nil
	}
	c.mu.Lock()
	inst := c.installations[name]
	c.mu.Unlock()
	if launches.LaunchCondition(inst) != "" {
		return nil
	}
	return c.launchConsent(name, "")
}

// consentRefusal: the rejection of a launch whose consent is still missing (the
// declaration Odea decided on may be stale), nil otherwise.
func (c *Connector) consentRefusal(name, folder string) *ActionResult {
	consent := c.launchConsent(name, folder)
	if consent == nil || consent.State != apiv3.LaunchConsentRequired {
		return nil
	}
	return refusalResult(&contract.Refusal{Code: apiv3.CodeToolConsentRequired,
		Reason: name + " waits for the consent of this machine's owner before it can be launched: give it in the Machines view"})
}

func (c *Connector) runConsentAction(idStr, name string, o contract.Tool) (*ActionResult, error) {
	asks, ok := o.(contract.AsksLaunchConsent)
	if !ok {
		return result("unsupported", name+" asks for no consent"), nil
	}
	detail, err := asks.GrantLaunchConsent(c.LaunchPermission(name), c.toolConf(name).Env)
	if err != nil {
		if res, ok := errorStatus(err); ok {
			return res, nil
		}
		return nil, err
	}
	// Odea shows the new state only once declared; if this fails, the loop
	// declares again (consentsChanged).
	if err := c.Declare(); err != nil {
		c.Journal(fmt.Sprintf("action %s: consent recorded, declaration failed (%v)", idStr, err))
	}
	return result("done", detail), nil
}

func consentStates(body *DeclarationBodyPayload) map[string]apiv3.LaunchConsentState {
	states := map[string]apiv3.LaunchConsentState{}
	for _, inst := range body.Installations {
		if inst.LaunchConsent != nil {
			states[inst.Tool] = inst.LaunchConsent.State
		}
	}
	return states
}

func (c *Connector) noteDeclaredConsents(body *DeclarationBodyPayload) {
	states := consentStates(body)
	c.mu.Lock()
	c.declaredConsents = states
	c.mu.Unlock()
}

// consentsChanged: a consent was given or withdrawn outside Odea since the last
// declaration, which is otherwise repeated only every RedeclareS.
func (c *Connector) consentsChanged() bool {
	c.mu.Lock()
	declared := c.declaredConsents
	var names []string
	if declared != nil {
		for _, name := range c.servedLocked() {
			if c.states[name] != "excluded" {
				names = append(names, name)
			}
		}
	}
	c.mu.Unlock()
	if declared == nil {
		return false
	}
	now := map[string]apiv3.LaunchConsentState{}
	for _, name := range names {
		if consent := c.installationConsent(name); consent != nil {
			now[name] = consent.State
		}
	}
	return !maps.Equal(declared, now)
}
