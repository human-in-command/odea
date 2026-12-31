package domain

// Unlike apiv3.MeasureState, which the public API carries, it says when the counter could not be read at all.
type UIMeasureState string

const (
	UIMeasureMeasured    UIMeasureState = "measured"
	UIMeasureNotReported UIMeasureState = "not_reported"
	// The value stored beside it says nothing and is never added up.
	UIMeasureUnreadable UIMeasureState = "unreadable"
)

func UIMeasureStateOf(read, reported bool) UIMeasureState {
	switch {
	case !read:
		return UIMeasureUnreadable
	case reported:
		return UIMeasureMeasured
	}
	return UIMeasureNotReported
}
