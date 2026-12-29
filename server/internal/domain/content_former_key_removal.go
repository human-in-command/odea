package domain

type FormerKeyRemovalState string

const (
	FormerKeyRemovalNone FormerKeyRemovalState = "none"
	FormerKeyRemovalSafe FormerKeyRemovalState = "safe"
	FormerKeyRemovalKeep FormerKeyRemovalState = "keep"
)
