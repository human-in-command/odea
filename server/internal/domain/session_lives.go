package domain

import "time"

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
}

type LifeHandoff struct {
	SessionID     int64
	Trigger       HandoffTrigger
	State         HandoffState
	DepositedAt   *time.Time
	DoneAt        *time.Time
	SuccessorCode string
}

type LifeResume struct {
	SessionID int64
	Code      string
	StartedAt time.Time
}

type LifeEffort struct {
	SessionID int64
	At        time.Time
	Effort    string
}

type SessionLife struct {
	Code          string
	StartedAt     time.Time
	EndedAt       *time.Time
	SuccessorCode string
	Succession    SessionSuccession
	HibernatedAt  *time.Time
	WokenAt       *time.Time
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
		life := SessionLife{Code: s.Code, StartedAt: s.StartedAt, EndedAt: s.EndedAt, Efforts: effortsOf[s.ID]}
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
		l.SuccessorCode, l.Succession = h.SuccessorCode, succession
	}
}

func (l *SessionLife) applyResume(r LifeResume) {
	if l.SuccessorCode != "" {
		return
	}
	l.SuccessorCode = r.Code
	if l.HibernatedAt != nil && l.WokenAt == nil && !r.StartedAt.Before(*l.HibernatedAt) {
		woken := r.StartedAt
		l.WokenAt, l.Succession = &woken, SessionSuccessionHibernation
	}
}
