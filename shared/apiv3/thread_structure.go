package apiv3

type ThreadStructure struct {
	StructureID   int64  `json:"structure_id"`
	StructureName string `json:"structure_name"`
	CrewID        int64  `json:"crew_id"`
	CrewName      string `json:"crew_name"`
}
