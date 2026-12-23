package domain

// UIMeasureState is the state of a usage counter as the screens read it. Unlike
// apiv3.MeasureState, which the public API carries, it says when the counter
// could not be read at all.
type UIMeasureState string

const (
	UIMeasureMeasured    UIMeasureState = "measured"
	UIMeasureNotReported UIMeasureState = "not_reported"
	// UIMeasureUnreadable: the read failed; the value stored beside it says
	// nothing and is never added up.
	UIMeasureUnreadable UIMeasureState = "unreadable"
)

// UIMeasureStateOf is the state of a counter: whether it was read, then whether
// the tool reported it.
func UIMeasureStateOf(read, reported bool) UIMeasureState {
	switch {
	case !read:
		return UIMeasureUnreadable
	case reported:
		return UIMeasureMeasured
	}
	return UIMeasureNotReported
}
