package postgres

// toolOutageSQL selects the rows of tool_connections (alias tc, joined to its machine
// m) that are a real outage, for every reader of them: the tool says it is disconnected,
// its owner has not turned it off for the machine, and the machine's last declaration
// still has it installed. A removed or excluded tool stops being reported and keeps its
// last row. A machine that declared no inventory is not judged.
const toolOutageSQL = `tc.state = 'disconnected'
	AND NOT EXISTS (
		SELECT 1 FROM inventory_choices ic
		WHERE ic.machine_id = tc.machine_id AND ic.kind = 'tool' AND ic.key = tc.tool AND ic.state IN ('excluded', 'removed')
	)
	AND (
		jsonb_typeof(m.capabilities #> '{inventory,tools}') IS DISTINCT FROM 'array'
		OR m.capabilities #> '{inventory,tools}' @> jsonb_build_array(jsonb_build_object('tool', tc.tool, 'installed', TRUE))
	)`
