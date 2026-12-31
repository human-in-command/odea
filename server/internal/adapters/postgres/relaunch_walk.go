package postgres

func relaunchAncestorsCTE(name, seed string) string {
	return name + `(sid) AS (
		` + seed + `
		UNION
		SELECT s.relaunch_of FROM ` + name + ` x
		JOIN sessions s ON s.id = x.sid
		WHERE s.relaunch_of IS NOT NULL
	)`
}
