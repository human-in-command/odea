package connector

import (
	"encoding/json"
	"strings"
	"time"
	_ "time/tzdata"

	"odea/shared/apiv3"
)

var parisFallbackZone = func() *time.Location {
	loaded, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return time.Local
	}
	return loaded
}()

func decodeConnectorTimezone(raw []byte, cfg any) string {
	switch val := cfg.(type) {
	case *apiv3.ConnectorConfigResponse:
		if val != nil {
			return strings.TrimSpace(val.Timezone)
		}
		return ""
	case apiv3.ConnectorConfigResponse:
		return strings.TrimSpace(val.Timezone)
	}
	payload := marshalRawFallback(raw, cfg)
	if len(payload) == 0 {
		return ""
	}
	var resp struct {
		Timezone json.RawMessage `json:"timezone"`
	}
	if json.Unmarshal(payload, &resp) != nil {
		return ""
	}
	return strings.TrimSpace(rawStrOrEmpty(resp.Timezone))
}

func (c *Connector) setTimezone(zone string) {
	zone = strings.TrimSpace(zone)
	var loc *time.Location
	if zone != "" {
		if loaded, err := time.LoadLocation(zone); err == nil {
			loc = loaded
		}
	}
	c.mu.Lock()
	c.timezone = zone
	c.location = loc
	c.mu.Unlock()
}

func (c *Connector) Location() *time.Location {
	c.mu.Lock()
	loc := c.location
	c.mu.Unlock()
	if loc != nil {
		return loc
	}
	return parisFallbackZone
}
