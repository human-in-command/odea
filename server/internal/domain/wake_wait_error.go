package domain

type WakeWaitError struct {
	Cause  WakeWaitCause
	Detail string
	Err    error
}

func (e *WakeWaitError) Error() string {
	if e == nil {
		return "<nil wake wait>"
	}
	if e.Detail != "" {
		return e.Detail
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return string(e.Cause)
}

func (e *WakeWaitError) Unwrap() []error {
	if e == nil {
		return nil
	}
	if e.Err != nil {
		return []error{ErrConflict, e.Err}
	}
	return []error{ErrConflict}
}
