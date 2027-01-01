package domain

type SheetBlockKind string

const (
	SheetBlockSeat   SheetBlockKind = "seat"
	SheetBlockThread SheetBlockKind = "thread"
)

func AllSheetBlockKinds() []SheetBlockKind {
	return []SheetBlockKind{SheetBlockSeat, SheetBlockThread}
}

func (value SheetBlockKind) Valid() bool { return inList(value, AllSheetBlockKinds()) }
