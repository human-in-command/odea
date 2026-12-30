package contract

type LoginReader interface {
	Providers() []string
	LoginPaths() (credentials, config string)
	ReadLoginIdentity(configPath string) (LoginIdentity, bool)
	ReadStoredLogin(credentialsPath string) (StoredLogin, bool)
	LoginToRedoReason(credentialsPath string) string
}
