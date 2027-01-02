package connectorpub

type TargetEntry struct {
	File      string `json:"fichier"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"taille"`
	Signature string `json:"signature"`
}
