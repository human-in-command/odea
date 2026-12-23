package testhttp

import (
	"strconv"
)

func PathMerge(id int64) string {
	return "/api/v3/admin/machines/" + strconv.FormatInt(id, 10) + "/merge"
}
