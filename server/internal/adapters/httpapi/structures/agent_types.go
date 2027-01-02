package structures

import (
	"cmp"
	"encoding/json"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type structureTextBody = domain.Structure

type agentCreateStructureBody struct {
	Structure json.RawMessage `json:"structure" api:"required,type=@structureTextBody"`
	Reason    string          `json:"reason" api:"max=500"`
}

type agentSaveStructureBody struct {
	agentCreateStructureBody
	BaseVersion int `json:"base_version" api:"required"`
}

type agentInstallCrewBody struct {
	Name         string `json:"name" api:"required,min=1,max=100"`
	Version      int    `json:"version" api:"required"`
	RepositoryID *int64 `json:"repository_id"`
	Reason       string `json:"reason" api:"max=500"`
}

type agentReasonBody struct {
	Reason string `json:"reason" api:"required,min=1,max=500"`
}

type agentArchiveStructureBody struct {
	Reason string `json:"reason" api:"max=500"`
}

type agentCrewModeBody struct {
	agentReasonBody
	Mode domain.CrewMode `json:"mode" api:"required"`
}

type agentReplaceCrewBody struct {
	agentReasonBody
	StructureID int64 `json:"structure_id" api:"required"`
}

type agentCrewReadyBody struct {
	Seat    domain.SeatKey `json:"seat" api:"max=40"`
	Confirm bool           `json:"confirm"`
}

type agentStructureListJSON struct {
	structureListJSON
	Text string `json:"text"`
}

type agentStructureJSON struct {
	ID               int64                                                  `json:"id"`
	Version          int                                                    `json:"version"`
	State            domain.StructureVersionState                           `json:"state"`
	ValidatedVersion int                                                    `json:"validated_version,omitempty"`
	Structure        domain.Structure                                       `json:"structure"`
	Documents        map[domain.PlanDocumentKey]httpx.StructureDocumentJSON `json:"documents"`
	Missing          *structureMissingJSON                                  `json:"missing,omitempty"`
	Crews            []agentCrewJSON                                        `json:"crews"`
	HiddenCrews      int                                                    `json:"hidden_crews"`
	ComparedWith     int                                                    `json:"compared_with,omitempty"`
	Comparison       *httpx.StructureComparisonJSON                         `json:"comparison,omitempty"`
	FollowedVersion  int                                                    `json:"followed_version"`
	Request          *structureChangeJSON                                   `json:"request,omitempty"`
	Text             string                                                 `json:"text"`
}

type agentCrewJSON struct {
	ID             int64                        `json:"id"`
	Name           string                       `json:"name"`
	RepositoryID   *int64                       `json:"repository_id,omitempty"`
	Version        int                          `json:"version"`
	Mode           domain.CrewMode              `json:"mode"`
	Holders        map[domain.SeatKey][]string  `json:"holders"`
	OwnSeat        domain.SeatKey               `json:"own_seat,omitempty"`
	Under          []agentSeatLoadJSON          `json:"seats_under,omitempty"`
	Waiting        *httpx.CrewWaitingChangeJSON `json:"waiting_change,omitempty"`
	Paused         bool                         `json:"paused,omitempty"`
	PausedManually bool                         `json:"paused_manually,omitempty"`
	PausedAt       *time.Time                   `json:"paused_at,omitempty"`
	PausedBySeat   domain.SeatKey               `json:"paused_by_seat,omitempty"`
	PausingSeats   []domain.SeatKey             `json:"pausing_seats,omitempty"`
}

type agentSeatLoadJSON struct {
	Seat    domain.SeatKey        `json:"seat"`
	Holders []agentHolderLoadJSON `json:"holders"`
}

type agentHolderLoadJSON struct {
	Session      string `json:"session"`
	OpenRequests int    `json:"open_requests"`
	Received     int    `json:"received"`
	Sent         int    `json:"sent"`
	Others       int    `json:"others"`
}

func sheetToJSON(sheet domain.StructureSheet, text string) agentStructureJSON {
	shown := agentStructureJSON{
		ID: sheet.Record.ID, Version: sheet.Version.Number, State: sheet.Version.State(), ValidatedVersion: sheet.Record.LastValidated,
		Structure: sheet.Version.Snapshot().Structure, Documents: httpx.StructureDocumentsOf(sheet.Version.Documents, sheet.DocumentTitles), Missing: missingToJSON(sheet.Missing),
		Crews: make([]agentCrewJSON, 0, len(sheet.Crews)), HiddenCrews: sheet.HiddenCrews, ComparedWith: sheet.ComparedWith, Text: text,
		FollowedVersion: sheet.Record.FollowedVersion(),
	}
	for _, crew := range sheet.Crews {
		shown.Crews = append(shown.Crews, agentCrewToJSON(crew))
	}
	if asked := cmp.Or(sheet.Request, sheet.VersionRequest); asked != nil {
		request := changeToJSON(*asked)
		shown.Request = &request
	}
	if sheet.Comparison != nil {
		comparison := httpx.StructureComparisonOf(*sheet.Comparison)
		shown.Comparison = &comparison
	}
	return shown
}

func agentCrewToJSON(crew domain.StructureSheetCrew) agentCrewJSON {
	shown := agentCrewJSON{
		ID: crew.Crew.ID, Name: crew.Crew.Name, RepositoryID: crew.Crew.RepositoryID, Version: crew.Crew.Version,
		Mode: crew.Crew.Mode, Holders: crew.Holders, OwnSeat: crew.OwnSeat, Waiting: httpx.CrewWaitingChangeOf(crew.Crew.Waiting),
		Paused: crew.Crew.IsPaused(), PausedManually: crew.Crew.PausedAt != nil, PausedAt: utcOrNil(crew.Crew.PausedAt),
		PausedBySeat: crew.Crew.PausedBySeat, PausingSeats: crew.Crew.PausingSeats(),
	}
	for _, seat := range crew.Under {
		load := agentSeatLoadJSON{Seat: seat.Seat, Holders: make([]agentHolderLoadJSON, 0, len(seat.Holders))}
		for _, holder := range seat.Holders {
			load.Holders = append(load.Holders, agentHolderLoadJSON{
				Session: holder.Session, OpenRequests: holder.OpenRequests,
				Received: holder.Load.Received, Sent: holder.Load.Sent, Others: holder.Load.Others,
			})
		}
		shown.Under = append(shown.Under, load)
	}
	return shown
}
