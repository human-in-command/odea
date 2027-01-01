package postgres

// The single definition of a real tool outage, so every reader agrees (alias tc, machine joined as m).
const toolOutageSQL = `tc.state = 'disconnected'
	AND NOT EXISTS (
		SELECT 1 FROM inventory_choices ic
		WHERE ic.machine_id = tc.machine_id AND ic.kind = 'tool' AND ic.key = tc.tool AND ic.state IN ('excluded', 'removed')
	)
	AND (
		jsonb_typeof(m.capabilities #> '{inventory,tools}') IS DISTINCT FROM 'array'
		OR m.capabilities #> '{inventory,tools}' @> jsonb_build_array(jsonb_build_object('tool', tc.tool, 'installed', TRUE))
	)`
