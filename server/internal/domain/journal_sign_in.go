package domain

type JournalSignIn struct {
	OK      bool
	IP      string
	Origin  string
	Browser string
	Method  string
	NewIP   bool
}
