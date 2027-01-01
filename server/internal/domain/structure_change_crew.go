package domain

type StructureChangeCrew struct {
	CrewID            int64
	CrewName          string
	FormerStructureID int64
	FormerVersion     int
	FormerMode        CrewMode
	Mode              CrewMode
	State             CrewChangeState
}
