package postgres

import "odea/server/internal/domain"

type gestureActorRow struct {
	actor                                       domain.GestureActor
	seat, countsFor, name, machine, code, login string
}

func (row *gestureActorRow) columns() []any {
	return []any{
		&row.actor.Asked.Agent, &row.actor.Asked.Session, &row.actor.Account, &row.actor.IsPerson, &row.actor.IsGuest, &row.actor.Lineage,
		&row.actor.Hold.CrewID, &row.seat, &row.countsFor, &row.name, &row.machine, &row.code, &row.login,
	}
}

func (row *gestureActorRow) read() domain.GestureActor {
	actor := row.actor
	actor.Session = actor.Asked.Session
	actor.Hold.Seat, actor.Hold.CountsFor = domain.SeatKey(row.seat), domain.SeatKey(row.countsFor)
	actor.Address = domain.GestureAddress(actor, row.name, row.machine, row.code, row.login)
	return actor
}

func gestureActorColumnsSQL(agent, session, machine, person, held string) string {
	return `COALESCE(` + agent + `.id, 0), COALESCE(` + session + `.id, 0), COALESCE(` + agent + `.user_id, ` + machine + `.owner_user_id, 0),
		COALESCE(` + agent + `.agent_type = 'human', FALSE), COALESCE(` + agent + `.agent_type = 'guest', FALSE),
		COALESCE(` + session + `.lineage_id, -` + session + `.id, 0),
		COALESCE(` + held + `.crew_id, 0), COALESCE(` + held + `.seat_key, ''), COALESCE(` + held + `.counts_for_key, ''),
		COALESCE(` + agent + `.name, ''), COALESCE(` + machine + `.name, ''), COALESCE(` + session + `.code, ''), COALESCE(` + person + `.login, '')`
}
