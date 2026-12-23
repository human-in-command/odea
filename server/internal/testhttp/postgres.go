package testhttp

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/testpg"
)

func StartParityPG(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testpg.NewDatabase(t)
}
