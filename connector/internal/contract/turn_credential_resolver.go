package contract

type TurnCredentialResolver func(request CredentialRequest) (LeasedCredential, error)
