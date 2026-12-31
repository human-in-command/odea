package postgres

import (
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A few small OLTP queries have an estimated cost just above jit_above_cost (100000): PostgreSQL then compiles ~150-200 ms of code for a ~30 ms query (300 ms with JIT, 35 ms without, production-sized database).
// Set in code, not with ALTER DATABASE, so every installation benefits and the setting is versioned.
func disableJITUnlessSet(cfg *pgxpool.Config) {
	params := cfg.ConnConfig.RuntimeParams
	if params == nil {
		params = map[string]string{}
		cfg.ConnConfig.RuntimeParams = params
	}
	if _, set := params["jit"]; set {
		return
	}
	if strings.Contains(params["options"], "jit=") {
		return
	}
	params["jit"] = "off"
}
