package structures

import "odea/server/internal/domain"

type periodFiguresJSON struct {
	Requests            int    `json:"requests"`
	Answers             int    `json:"answers"`
	Launches            int    `json:"launches"`
	Refusals            int    `json:"refusals"`
	MedianAnswerSeconds *int64 `json:"median_answer_seconds,omitempty"`
}

type figureLineJSON struct {
	Agents   int               `json:"agents"`
	Waiting  int               `json:"waiting_requests"`
	Current  periodFiguresJSON `json:"current"`
	Previous periodFiguresJSON `json:"previous"`
}

type seatFiguresJSON struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	figureLineJSON
}

type structureFiguresJSON struct {
	Days  int               `json:"days"`
	Total figureLineJSON    `json:"total"`
	Seats []seatFiguresJSON `json:"seats"`
}

func figuresToJSON(figures domain.StructureFigures) structureFiguresJSON {
	shown := structureFiguresJSON{Days: figures.Days, Total: figureLine(figures.Total), Seats: []seatFiguresJSON{}}
	for _, seat := range figures.Seats {
		shown.Seats = append(shown.Seats, seatFiguresJSON{Key: string(seat.Key), Name: seat.Name, figureLineJSON: figureLine(seat)})
	}
	return shown
}

func figureLine(seat domain.SeatFigures) figureLineJSON {
	return figureLineJSON{
		Agents: seat.Agents, Waiting: seat.Waiting,
		Current: periodFiguresJSON(seat.Current), Previous: periodFiguresJSON(seat.Previous),
	}
}
