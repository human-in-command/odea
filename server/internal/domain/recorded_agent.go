package domain

type RecordedAgent struct {
	ID       int64
	Account  int64
	IsPerson bool
	IsGuest  bool
}
