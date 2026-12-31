package apiv3

type KeyEntrustmentRecorded struct {
	Entrustment KeyEntrustment `json:"entrustment"`
	Created     bool           `json:"created"`
}
