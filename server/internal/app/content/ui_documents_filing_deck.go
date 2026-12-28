package content

type FilingDeck struct {
	DeckID       int64
	ThreadID     int64
	AlreadyFiled bool
	Audience     string
	ThreadState  string
	Archived     bool
	State        string
	Round        int
}

func (d FilingDeck) asksHuman() bool {
	return d.Audience == "human" && !d.Archived && d.ThreadState == "open"
}
