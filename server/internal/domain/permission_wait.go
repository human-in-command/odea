package domain

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// The rules below are pure: no database, clock or network.
const (
	// Cards live in the actions table but are never claimed by connectors and never expired by the orphan-action sweeper.
	ActionTypePermissionWait = "permission_wait"

	PermissionWaitDefaultThreshold = 10 * time.Minute

	PermissionToolMaxRunes        = 60
	PermissionDescriptionMaxRunes = 500
)

var PermissionDetails = []string{"permission prompt", "sandbox request"}

var permissionControlChars = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f]`)

// It is conversation content: it only serves the card, shown to the session owner, and is erased when the card closes.
type PermissionBlock struct {
	Tool        string
	Description string
}

func (p *PermissionBlock) IsEmpty() bool {
	return p == nil || (p.Tool == "" && p.Description == "")
}

func cleanPermissionText(v string, max int) string {
	v = strings.TrimSpace(permissionControlChars.ReplaceAllString(v, " "))
	if v == "" {
		return ""
	}
	if utf8.RuneCountInString(v) <= max {
		return v
	}
	r := []rune(v)
	return string(r[:max-1]) + "…"
}

func NewPermissionBlock(tool, description string) *PermissionBlock {
	p := &PermissionBlock{
		Tool:        cleanPermissionText(tool, PermissionToolMaxRunes),
		Description: cleanPermissionText(description, PermissionDescriptionMaxRunes),
	}
	if p.IsEmpty() {
		return nil
	}
	return p
}

func PermissionBlockKey(state, detail string, since *time.Time, perm *PermissionBlock) string {
	if state != "waiting" || since == nil || since.IsZero() {
		return ""
	}
	isPermission := !perm.IsEmpty()
	for _, d := range PermissionDetails {
		if strings.EqualFold(strings.TrimSpace(detail), d) {
			isPermission = true
		}
	}
	if !isPermission {
		return ""
	}
	return since.UTC().Format(time.RFC3339Nano)
}

func IsPermissionWaitActivity(state, detail string) bool {
	if state != "waiting" {
		return false
	}
	for _, d := range PermissionDetails {
		if strings.EqualFold(strings.TrimSpace(detail), d) {
			return true
		}
	}
	return false
}

type OpenPermissionWait struct {
	ID             int64
	Key            string
	HasDescription bool
}

func PermissionWaitLongEnough(key string, now time.Time, threshold time.Duration) bool {
	t, err := time.Parse(time.RFC3339Nano, key)
	if err != nil {
		return false
	}
	return now.Sub(t) >= threshold
}

func DecidePermissionWait(state, key string, open []OpenPermissionWait, existingForKey bool, now time.Time, threshold time.Duration) (closeIDs []int64, create bool) {
	if state == "unknown" {
		return nil, false
	}
	hasOpenForKey := false
	for _, o := range open {
		if key == "" || o.Key != key {
			closeIDs = append(closeIDs, o.ID)
		} else {
			hasOpenForKey = true
		}
	}
	create = threshold > 0 && key != "" && !existingForKey && !hasOpenForKey &&
		PermissionWaitLongEnough(key, now, threshold)
	return closeIDs, create
}

type PermissionWaitResult struct {
	By       string `json:"by"`
	Observed string `json:"observed"`
}
