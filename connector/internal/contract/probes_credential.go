package contract

type ProbesCredential interface {
	ProbeCredential(secret AccountSecret) CredentialProbe
}
