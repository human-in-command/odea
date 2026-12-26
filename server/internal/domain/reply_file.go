package domain

// ReplyTarget is the file a reply answers, the message that holds it, and how
// far one reader reads that thread.
type ReplyTarget struct {
	MessageID     int64
	ParentID      int64
	FileID        int64
	ReadsFrom     int64
	ParentDeleted bool
	ParentHidden  bool
}

// ReplyFile is that file as the reader sees it. Rank and Total count the files
// of the replied message that are still there: an erased one shifts those after.
type ReplyFile struct {
	ID           int64
	ThreadID     int64
	Name         string
	ContentType  string
	ContentKeyID *string
	Rank         int
	Total        int
}

// SeenReplyFile returns the answered file among the replied message's files, or
// nil when the reader may not learn anything about it: the message is deleted,
// hidden or before the reader's entry, or the file is erased or not one of its
// files.
func SeenReplyFile(t ReplyTarget, files []MessageFile) *ReplyFile {
	if t.ParentDeleted || t.ParentHidden || t.ParentID < t.ReadsFrom {
		return nil
	}
	var found *ReplyFile
	total := 0
	for _, f := range files {
		if f.Archived {
			continue
		}
		total++
		if f.ID == t.FileID {
			found = &ReplyFile{ID: f.ID, ThreadID: f.ThreadID, Name: f.Name, ContentType: f.ContentType, ContentKeyID: f.ContentKeyID, Rank: total}
		}
	}
	if found != nil {
		found.Total = total
	}
	return found
}
