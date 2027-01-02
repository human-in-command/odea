package domain

type FigureKind string

const (
	FigureRequest FigureKind = "request"
	FigureAnswer  FigureKind = "answer"
	FigureLaunch  FigureKind = "launch"
	FigureRefusal FigureKind = "refusal"
	FigureAgent   FigureKind = "agent"
	FigureWaiting FigureKind = "waiting"
)
