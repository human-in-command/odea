package apiv3

type ProjectColorName string

func AllProjectColorNames() []ProjectColorName {
	return []ProjectColorName{
		"cornflower", "lavender", "pink", "green", "cyan",
		"sky", "lime", "blue", "indigo", "orchid",
		"coral", "teal", "mint", "lilac", "blush",
		"ocean", "purple", "magenta", "raspberry", "red",
	}
}
func (n ProjectColorName) Valid() bool {
	_, ok := n.Slot()
	return ok
}
func (n ProjectColorName) Slot() (int, bool) {
	for i, name := range AllProjectColorNames() {
		if name == n {
			return i, true
		}
	}
	return 0, false
}
