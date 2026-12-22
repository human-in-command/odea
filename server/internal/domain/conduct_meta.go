package domain

// ConductMeta is the content-free detail stored with a conduct event, one
// struct per kind of event. Fields are listed in the order of their JSON names.
type ConductMeta interface{ conductMeta() }

// ConductBlockMeta details a blocked action.
type ConductBlockMeta struct {
	Action string `json:"action,omitempty"`
}

// ConductPostMeta details a reminder about a post that measures nothing more.
type ConductPostMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	Kind          string        `json:"kind"`
}

// ConductLongMeta details a too_long reminder.
type ConductLongMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	CharLen       int           `json:"char_len"`
	Kind          string        `json:"kind"`
}

// ConductQuestionMeta details a question_too_thin or open_question reminder.
type ConductQuestionMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	CharLen       int           `json:"char_len"`
	HasOptions    bool          `json:"has_options"`
	Kind          string        `json:"kind"`
	OpenQuestion  bool          `json:"open_question"`
}

// ConductJournalMeta details a journal reminder.
type ConductJournalMeta struct {
	AlsoTriggered []ConductRule `json:"also_triggered,omitempty"`
	GapSec        *int          `json:"gap_sec,omitempty"`
	IsQuestion    bool          `json:"is_question"`
	Kind          string        `json:"kind"`
	Run           int           `json:"run"`
}

// ConductBurstMeta details a burst reminder.
type ConductBurstMeta struct {
	AlsoTriggered        []ConductRule `json:"also_triggered,omitempty"`
	GapSec               *int          `json:"gap_sec,omitempty"`
	Kind                 string        `json:"kind"`
	PendingDeliveryTotal int           `json:"pending_delivery_total"`
	PrevChars            *int          `json:"prev_chars,omitempty"`
}

// ConductVolatileGoalMeta details a volatile_goal reminder.
type ConductVolatileGoalMeta struct {
	Origin   string   `json:"origin"`
	Triggers []string `json:"triggers"`
}

// ConductHandoffMeta details a handoff_missing_sections reminder.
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
