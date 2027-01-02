package domain

type ThreadItemKind string

const (
	ThreadItemDeck     ThreadItemKind = "deck"
	ThreadItemDocument ThreadItemKind = "document"
	ThreadItemPanel    ThreadItemKind = "panel"
	ThreadItemFile     ThreadItemKind = "file"
	ThreadItemRemark   ThreadItemKind = "remark"
	ThreadItemProposal ThreadItemKind = "proposal"
)
