package apiv3

type SessionSeat struct {
	CrewID        int64  `json:"crew_id"`
	CrewName      string `json:"crew_name"`
	StructureID   int64  `json:"structure_id"`
	StructureName string `json:"structure_name"`
	Key           string `json:"key"`
	Name          string `json:"name"`
}
