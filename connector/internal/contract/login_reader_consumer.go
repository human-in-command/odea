package contract

type LoginReaderConsumer interface {
	WireLoginReader(reader LoginReader)
}
