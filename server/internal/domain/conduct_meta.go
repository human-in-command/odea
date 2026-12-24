package domain

// ConductMeta is the content-free detail stored with a conduct event, one
// struct per kind of event. Fields are listed in the order of their JSON names.
type ConductMeta interface{ conductMeta() }

type ConductBlockMeta struct {
	Action string `json:"action,omitempty"`
}

type ConductPostMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	Kind          string        `json:"kind"`
}

type ConductLongMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	CharLen       int           `json:"char_len"`
	Kind          string        `json:"kind"`
}

type ConductQuestionMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	CharLen       int           `json:"char_len"`
	HasOptions    bool          `json:"has_options"`
	Kind          string        `json:"kind"`
	OpenQuestion  bool          `json:"open_question"`
}

type ConductJournalMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	GapSec        *int          `json:"gap_sec,omitempty"`
	IsQuestion    bool          `json:"is_question"`
	Kind          string        `json:"kind"`
	Run           int           `json:"run"`
}

type ConductBurstMeta struct {
	AlsoTriggered        []ConductRule `json:"also_triggered,omitempty"`
	GapSec               *int          `json:"gap_sec,omitempty"`
	Kind                 string        `json:"kind"`
	PendingDeliveryTotal int           `json:"pending_delivery_total"`
	PrevChars            *int          `json:"prev_chars,omitempty"`
}

type ConductVolatileGoalMeta struct {
	Origin   string   `json:"origin"`
	Triggers []string `json:"triggers"`
}

type ConductHandoffMeta struct {
	MissingCount int `json:"missing_count"`
}

func (ConductBlockMeta) conductMeta()        {}
func (ConductPostMeta) conductMeta()         {}
func (ConductLongMeta) conductMeta()         {}
func (ConductQuestionMeta) conductMeta()     {}
func (ConductJournalMeta) conductMeta()      {}
func (ConductBurstMeta) conductMeta()        {}
func (ConductVolatileGoalMeta) conductMeta() {}
func (ConductHandoffMeta) conductMeta()      {}
