package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

var _ messagingports.SeatAddressRepository = (*CrewRepo)(nil)

func sharingTeamsSQL(writerUserSQL, ownerUserSQL string) string {
	return `
		SELECT team.id
		FROM teams team
		JOIN team_members writer_tm ON writer_tm.team_id = team.id AND writer_tm.user_id = ` + writerUserSQL + `
		JOIN team_members owner_tm ON owner_tm.team_id = team.id AND owner_tm.user_id = ` + ownerUserSQL + `
		LEFT JOIN memberships writer_mb ON writer_mb.organization_id = team.organization_id AND writer_mb.user_id = writer_tm.user_id
		LEFT JOIN memberships owner_mb ON owner_mb.organization_id = team.organization_id AND owner_mb.user_id = owner_tm.user_id
		WHERE COALESCE(writer_mb.role, 'member') <> 'guest'
		  AND COALESCE(owner_mb.role, 'member') <> 'guest'
		  AND EXISTS (
			SELECT 1 FROM availabilities shared
			JOIN agents shared_agent ON shared_agent.id = shared.agent_id
			JOIN machines shared_machine ON shared_machine.id = shared_agent.machine_id
			WHERE shared.team_id = team.id AND shared_machine.owner_user_id = owner_tm.user_id
			  AND shared.revoked_at IS NULL AND (shared.expires_at IS NULL OR shared.expires_at > now())
		  )`
}

func (r *CrewRepo) FindCrewOwner(ctx context.Context, crewID int64) (int64, bool, error) {
	var ownerUserID int64
	err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT st.owner_user_id FROM crews c JOIN structures st ON st.id = c.structure_id
		WHERE c.id = $1 AND c.removed_at IS NULL
	`, crewID).Scan(&ownerUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find the owner of crew %d: %w", crewID, err)
	}
	return ownerUserID, true, nil
}

func (r *CrewRepo) ListSharingTeams(ctx context.Context, writerUserID, ownerUserID int64) ([]int64, error) {
	var teams []int64
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var teamID int64
		if err := rows.Scan(&teamID); err != nil {
			return err
		}
		teams = append(teams, teamID)
		return nil
	}, sharingTeamsSQL("$1", "$2")+`
		ORDER BY team.id
	`, writerUserID, ownerUserID); err != nil {
		return nil, fmt.Errorf("list the teams where account %d shares an agent with account %d: %w", ownerUserID, writerUserID, err)
	}
	return teams, nil
}

func (r *CrewRepo) FindAddressedCrew(ctx context.Context, crewID, ownerUserID, writerSessionID int64) (domain.SeatedOpener, bool, error) {
	opener, err := r.lockSeatedCrew(ctx, domain.SeatedOpener{SessionID: writerSessionID, OwnerUserID: ownerUserID}, crewID)
	if errors.Is(err, domain.ErrNotFound) {
		return opener, false, nil
	}
	if err != nil {
		return opener, false, err
	}
	if err := QuerierFromContext(ctx, r.pool).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM sessions s JOIN seat_holds h ON h.lineage_id = s.lineage_id
			WHERE s.id = $2 AND h.crew_id = $1 AND h.ended_at IS NULL
		)
	`, crewID, writerSessionID).Scan(&opener.IsInside); err != nil {
		return opener, false, fmt.Errorf("read whether session %d works in crew %d: %w", writerSessionID, crewID, err)
	}
	return opener, true, nil
}
