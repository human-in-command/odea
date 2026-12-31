package contract

type CredentialRefusal struct{ Reason string }

func (refusal *CredentialRefusal) Error() string { return refusal.Reason }
