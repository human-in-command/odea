package postgres

const wakeupOwnerUserIDSQL = `COALESCE(m.owner_user_id, (
	SELECT st.owner_user_id FROM crew_wakeups cw JOIN structures st ON st.id = cw.structure_id WHERE cw.wakeup_id = w.id
), t.owner_user_id)`
