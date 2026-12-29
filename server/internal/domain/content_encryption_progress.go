package domain

type ContentEncryptionProgressState string

const (
	ContentEncryptionStatePlain      ContentEncryptionProgressState = "plain"
	ContentEncryptionStateEncrypted  ContentEncryptionProgressState = "encrypted"
	ContentEncryptionStateEncrypting ContentEncryptionProgressState = "encrypting"
	ContentEncryptionStateRotating   ContentEncryptionProgressState = "rotating"
	ContentEncryptionStateDecrypting ContentEncryptionProgressState = "decrypting"
	ContentEncryptionStateUnknownKey ContentEncryptionProgressState = "unknown_key"
)

func AllContentEncryptionProgressStates() []ContentEncryptionProgressState {
	return []ContentEncryptionProgressState{
		ContentEncryptionStatePlain,
		ContentEncryptionStateEncrypted,
		ContentEncryptionStateEncrypting,
		ContentEncryptionStateRotating,
		ContentEncryptionStateDecrypting,
		ContentEncryptionStateUnknownKey,
	}
}
