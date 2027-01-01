package domain

type AgreementTarget struct {
	Asked     RecordedActor
	Address   string
	IsForeign bool
}
