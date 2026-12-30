package contract

type JournalConsumer interface {
	WireJournal(journal func(string))
}
