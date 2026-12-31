package domain

import (
	"strings"

	"odea/shared/apiv3"
)

const (
	GuideStepConnect = "connect"
	GuideStepAgent   = "agent"
	GuideStepAsk     = "ask"
)

type GuideStepState string

const (
	GuideDone    GuideStepState = "done"
	GuideCurrent GuideStepState = "current"
	GuideTodo    GuideStepState = "todo"
)

func AllGuideStepStates() []GuideStepState {
	return []GuideStepState{GuideDone, GuideCurrent, GuideTodo}
}

func (s GuideStepState) Valid() bool { return inList(s, AllGuideStepStates()) }

type GuideAgentState string

const (
	GuideToolReady GuideAgentState = "ready"
	GuideToolFound GuideAgentState = "found"
)

func AllGuideAgentStates() []GuideAgentState {
	return []GuideAgentState{GuideToolReady, GuideToolFound}
}

func (s GuideAgentState) Valid() bool { return inList(s, AllGuideAgentStates()) }

type NewcomerTool struct {
	Tool         string
	Version      string
	Decision     string
	Absent       bool
	SpawnMissing bool
	SpawnReason  string
	SpawnKind    string
}

// A tool awaiting its owner's approval, or excluded, is also listed as missing the capability, but for now only:
// it stays offered.
func (t NewcomerTool) cannotSpawn() bool {
	if !t.SpawnMissing {
		return false
	}
	kind := apiv3.NormalizeCapabilityAbsenceKind(t.SpawnKind)
	if kind == "" {
		kind = InferMissingCapabilityKind(t.SpawnReason)
	}
	return kind == apiv3.CapabilityUnsupported
}

type NewcomerMachine struct {
	ID    int64
	Name  string
	Tools []NewcomerTool
}

const SpawnCapabilityKey = "odea/host.session.spawn"

type NewcomerFacts struct {
	Machines     []NewcomerMachine
	AgentReplied bool
}

type GuideStep struct {
	ID    string         `json:"id"`
	State GuideStepState `json:"state"`
}

type GuideAgent struct {
	MachineID int64           `json:"machine_id"`
	Machine   string          `json:"machine"`
	Tool      string          `json:"tool"`
	Name      string          `json:"name"`
	Version   string          `json:"version,omitempty"`
	State     GuideAgentState `json:"state"`
}

type GuideTool struct {
	Tool    string            `json:"tool"`
	Name    string            `json:"name"`
	Install map[string]string `json:"install"`
	DocURL  string            `json:"doc_url"`
}

type GuideTarget struct {
	Machine string `json:"machine"`
	Tool    string `json:"tool"`
	Name    string `json:"name"`
}

// Its absence means the guide is over for good: an agent has replied.
type NewcomerGuide struct {
	Steps       []GuideStep  `json:"steps"`
	Machine     string       `json:"machine"`
	Agents      []GuideAgent `json:"agents"`
	Recommended *GuideTool   `json:"recommended"`
	Others      []GuideTool  `json:"others"`
	Ask         *GuideTarget `json:"ask"`
}

func BuildNewcomerGuide(f NewcomerFacts, catalog ToolCatalog) *NewcomerGuide {
	if f.AgentReplied {
		return nil
	}
	g := &NewcomerGuide{Agents: []GuideAgent{}, Others: []GuideTool{}}
	var ready *GuideAgent
	for _, m := range f.Machines {
		for _, t := range m.Tools {
			if t.Absent || t.cannotSpawn() || t.Decision == "excluded" {
				continue
			}
			name := t.Tool
			if e, ok := catalog.Entry(t.Tool); ok {
				name = e.Name
			}
			a := GuideAgent{MachineID: m.ID, Machine: m.Name, Tool: t.Tool, Name: name, Version: t.Version, State: GuideToolFound}
			if t.Decision == "confirmed" {
				a.State = GuideToolReady
			}
			g.Agents = append(g.Agents, a)
		}
	}
	for i := range g.Agents {
		if g.Agents[i].State == GuideToolReady {
			ready = &g.Agents[i]
			break
		}
	}
	connected := len(f.Machines) > 0
	if connected {
		g.Machine = f.Machines[0].Name
	}
	done := []bool{connected, ready != nil, false}
	current := true
	for i, id := range []string{GuideStepConnect, GuideStepAgent, GuideStepAsk} {
		state := GuideTodo
		switch {
		case done[i]:
			state = GuideDone
		case current:
			state = GuideCurrent
			current = false
		}
		g.Steps = append(g.Steps, GuideStep{ID: id, State: state})
	}
	if ready != nil {
		g.Ask = &GuideTarget{Machine: ready.Machine, Tool: ready.Tool, Name: ready.Name}
	}
	if connected && len(g.Agents) == 0 {
		g.Recommended, g.Others = splitCatalog(catalog)
	}
	return g
}

func splitCatalog(catalog ToolCatalog) (*GuideTool, []GuideTool) {
	others := []GuideTool{}
	var rec *GuideTool
	for _, e := range catalog {
		t := GuideTool{Tool: e.Tool, Name: e.Name, Install: e.Install, DocURL: e.DocURL}
		if t.Install == nil {
			t.Install = map[string]string{}
		}
		if rec == nil && e.FreeNoAccount && strings.TrimSpace(e.Name) != "" {
			rec = &t
			continue
		}
		others = append(others, t)
	}
	return rec, others
}
