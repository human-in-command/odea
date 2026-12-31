package ports

import (
	"context"
)

// Nothing sets the tags any more: a team is judged on its threads and availabilities (domain.TeamContextVisible).
type TeamContextRepository interface {
	TeamContextTagsByIDs(ctx context.Context, teamIDs []int64) (map[int64][]string, error)
}
