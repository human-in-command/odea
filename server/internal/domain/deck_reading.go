package domain

type DeckReading struct {
	Wait        DeckWait
	Reader      DeckReader
	Preparation *DeckPreparation
}
