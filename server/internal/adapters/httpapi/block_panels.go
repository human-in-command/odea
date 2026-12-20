package httpapi

import (
	"errors"

	"github.com/jackc/pgx/v5"
)

// isNoRows reports whether err is the pgx "no rows" sentinel. It lives in this
// file, one of the httpapi files allowed to import pgx, so the block and remark
// files stay free of the driver import.
func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
