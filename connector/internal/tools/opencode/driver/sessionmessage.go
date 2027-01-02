package driver

type SessionMessage struct {
	ID       string
	Role     string
	ParentID string
	Text     string
	Done     bool
}
