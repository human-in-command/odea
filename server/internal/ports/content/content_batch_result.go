package content

type ContentBatchResult struct {
	Resealed   int
	Decrypted  int
	Current    int
	Unreadable int
	Gone       int
	Scanned    int
	NextCursor ContentBatchCursor
}
