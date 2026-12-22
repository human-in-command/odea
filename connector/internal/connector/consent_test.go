package connector

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// consentTool: a launcher that waits for consent until it is granted.
type consentTool struct {
	launcherTool
	state  apiv3.LaunchConsentState
	grants int
	refuse bool
}

func (o *consentTool) LaunchConsent(string, map[string]string, string) *apiv3.LaunchConsent {
	if o.state == "" {
		return nil
	}
	return &apiv3.LaunchConsent{Kind: apiv3.LaunchConsentUnpromptedActions, State: o.state}
}

func (o *consentTool) GrantLaunchConsent(string, map[string]string) (string, error) {
	o.grants++
	if o.refuse {
		return "", contract.NewRefusal("settings invalid: nothing written")
	}
	o.state = apiv3.LaunchConsentGiven
	return "consent recorded", nil
}

func consentConnector(t *testing.T, o *consentTool, state string) (*Connector, string) {
	t.Helper()
	root := machine.RealPath(t.TempDir())
	folder := filepath.Join(root, "ws")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	return &Connector{Conf: &config.MachineConfig{}, Machine: machine.LocalePath(), Tools: []contract.Tool{o},
		Journal:       func(string) {},
		states:        map[string]string{o.Name(): state},
		installations: map[string]*contract.Installation{o.Name(): {Binary: "/nowhere/tool"}},
		repos:         map[string]repos{},
		rules:         &contract.Rules{Roots: []string{root}}}, folder
}

func TestLaunchRejectedWhileConsentIsMissing(t *testing.T) {
	for state, rejected := range map[apiv3.LaunchConsentState]bool{
		apiv3.LaunchConsentRequired: true, apiv3.LaunchConsentGiven: false, "": false,
	} {
		o := &consentTool{state: state}
		c, folder := consentConnector(t, o, "confirmed")
		res, err := c.Run(servedAction(pyjson.O("id", int64(3), "type", CapLaunch, "parameters",
			pyjson.O("tool", o.Name(), "folder", folder, "name", "n", "instruction", "hello"))))
		if err != nil {
			t.Fatal(err)
		}
		if rejected {
			if res.Status != "rejected" || res.ReasonCode != string(apiv3.CodeToolConsentRequired) || o.received != nil {
				t.Errorf("%q: %+v, launched %v", state, res, o.received != nil)
			}
		} else if res.Status != "done" || o.received == nil {
			t.Errorf("%q: %+v", state, res)
		}
	}
}

func TestInstallationConsentDeclaredAndWatched(t *testing.T) {
	o := &consentTool{state: apiv3.LaunchConsentRequired}
	c, _ := consentConnector(t, o, "detected")
	body := &DeclarationBodyPayload{Installations: []DeclarationInstallation{
		c.buildDeclarationInstallation(o.Name(), false, nil, nil, nil),
	}}
	if got := body.Installations[0].LaunchConsent; got == nil || got.State != apiv3.LaunchConsentRequired {
		t.Fatalf("declared %+v", got)
	}
	if excluded := c.buildDeclarationInstallation(o.Name(), true, nil, nil, nil); excluded.LaunchConsent != nil {
		t.Errorf("excluded tool declares %+v", excluded.LaunchConsent)
	}
	if c.consentsChanged() {
		t.Error("changed before any declaration")
	}
	c.noteDeclaredConsents(body)
	if c.consentsChanged() {
		t.Error("changed with the same state")
	}
	o.state = apiv3.LaunchConsentGiven
	if !c.consentsChanged() {
		t.Error("consent given outside Odea not seen")
	}
}

func TestConsentActionRefusals(t *testing.T) {
	run := func(c *Connector, tool string) *ActionResult {
		t.Helper()
		res, err := c.Run(servedAction(pyjson.O("id", int64(4), "type", apiv3.ActionLaunchConsentGive,
			"parameters", pyjson.O("tool", tool))))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	o := &consentTool{state: apiv3.LaunchConsentRequired, refuse: true}
	c, _ := consentConnector(t, o, "confirmed")
	if res := run(c, o.Name()); res.Status != "rejected" || o.grants != 1 {
		t.Errorf("refusal: %+v", res)
	}
	// Recorded, then the declaration fails (no server): still done, and the
	// loop will declare again.
	o = &consentTool{state: apiv3.LaunchConsentRequired}
	c, _ = consentConnector(t, o, "detected")
	c.noteDeclaredConsents(&DeclarationBodyPayload{Installations: []DeclarationInstallation{
		c.buildDeclarationInstallation(o.Name(), false, nil, nil, nil),
	}})
	c.URL = "http://127.0.0.1:1"
	if res := run(c, o.Name()); res.Status != "done" || !c.consentsChanged() {
		t.Errorf("grant: %+v", res)
	}
	o = &consentTool{state: apiv3.LaunchConsentRequired}
	c, _ = consentConnector(t, o, "excluded")
	if res := run(c, o.Name()); res.Status != "rejected" || o.grants != 0 {
		t.Errorf("excluded tool: %+v, grants %d", res, o.grants)
	}
}
