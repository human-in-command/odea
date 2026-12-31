package domain

import (
	"strings"
	"time"
)

type SessionSuccession string

const (
	SessionSuccessionHandoff     SessionSuccession = "handoff"
	SessionSuccessionHibernation SessionSuccession = "hibernation"
)

type LifeSession struct {
	ID        int64
	Code      string
	StartedAt time.Time
	EndedAt   *time.Time
	AgentType string
	Model     *string
}

type LifeHandoff struct {
	SessionID     int64
	Trigger       HandoffTrigger
	State         HandoffState
	DepositedAt   *time.Time
	DoneAt        *time.Time
	SuccessorCode string
	SuccessorID   int64
}

type LifeResume struct {
	SessionID int64
	Code      string
	StartedAt time.Time
	ID        int64
}

type LifeEffort struct {
	SessionID int64
	At        time.Time
	Effort    string
	Level     string
}

type SessionLife struct {
	ID            int64
	SuccessorID   int64
	Code          string
	StartedAt     time.Time
	EndedAt       *time.Time
	SuccessorCode string
	Succession    SessionSuccession
	HibernatedAt  *time.Time
	WokenAt       *time.Time
	AgentType     string
	Model         *string
	Efforts       []LifeEffort
}

func BuildSessionLives(sessions []LifeSession, handoffs []LifeHandoff, resumes []LifeResume, efforts []LifeEffort) []SessionLife {
	handoffsOf := map[int64][]LifeHandoff{}
	for _, h := range handoffs {
		handoffsOf[h.SessionID] = append(handoffsOf[h.SessionID], h)
	}
	resumeOf := map[int64]LifeResume{}
	for _, r := range resumes {
		if _, ok := resumeOf[r.SessionID]; !ok {
			resumeOf[r.SessionID] = r
		}
	}
	effortsOf := map[int64][]LifeEffort{}
	for _, e := range efforts {
		effortsOf[e.SessionID] = append(effortsOf[e.SessionID], e)
	}
	out := make([]SessionLife, 0, len(sessions))
	for _, s := range sessions {
		life := SessionLife{ID: s.ID, Code: s.Code, StartedAt: s.StartedAt, EndedAt: s.EndedAt, AgentType: s.AgentType, Model: s.Model, Efforts: effortsOf[s.ID]}
		for _, h := range handoffsOf[s.ID] {
			life.applyHandoff(h)
		}
		if r, ok := resumeOf[s.ID]; ok {
			life.applyResume(r)
		}
		out = append(out, life)
	}
	return out
}

func (l *SessionLife) applyHandoff(h LifeHandoff) {
	if h.State == HandoffStateAbandoned {
		return
	}
	succession := SessionSuccessionHandoff
	if h.Trigger == HandoffTriggerHibernate {
		if h.DepositedAt == nil {
			return
		}
		succession = SessionSuccessionHibernation
		l.HibernatedAt, l.WokenAt = h.DepositedAt, nil
		if h.State == HandoffStateDone {
			l.WokenAt = h.DoneAt
		}
	}
	if h.State == HandoffStateDone && h.SuccessorCode != "" {
		l.SuccessorID, l.SuccessorCode, l.Succession = h.SuccessorID, h.SuccessorCode, succession
	}
}

func (l *SessionLife) applyResume(r LifeResume) {
	if l.SuccessorCode != "" {
		return
	}
	l.SuccessorID, l.SuccessorCode = r.ID, r.Code
	if l.HibernatedAt != nil && l.WokenAt == nil && !r.StartedAt.Before(*l.HibernatedAt) {
		woken := r.StartedAt
		l.WokenAt, l.Succession = &woken, SessionSuccessionHibernation
	}
}

func ResolveLifeEffortLevels(lives []SessionLife, choices []LevelModelChoice, legacy []UserLevelOverride) {
	for i := range lives {
		model := ""
		if lives[i].Model != nil {
			model = strings.TrimSpace(*lives[i].Model)
		}
		for j := range lives[i].Efforts {
			lives[i].Efforts[j].Level = ResolveSessionLevel(lives[i].AgentType, model, lives[i].Efforts[j].Effort, choices, legacy)
		}
	}
}
