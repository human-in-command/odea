package contract

type Updates interface {
	AvailableVersion(inst *Installation) (string, error)
	AvailableVersionCondition(inst *Installation) string
	Update(inst *Installation) (string, error)
	UpdateCondition(inst *Installation) string
}
