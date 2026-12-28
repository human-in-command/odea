package connector

import (
	"testing"

	"odea/shared/apiv3"
)

func TestConnectorLocationFromConfig(t *testing.T) {
	conn := &Connector{}
	if got := conn.Location().String(); got != "Europe/Paris" {
		t.Fatalf("default location before config = %q, want Europe/Paris", got)
	}

	conn.ApplyConfig(apiv3.ConnectorConfigResponse{
		Machine:  "m1",
		Timezone: "America/New_York",
	})
	if got := conn.Location().String(); got != "America/New_York" {
		t.Fatalf("after America/New_York config = %q, want America/New_York", got)
	}

	conn.ApplyConfig(apiv3.ConnectorConfigResponse{
		Machine:  "m1",
		Timezone: "Asia/Tokyo",
	})
	if got := conn.Location().String(); got != "Asia/Tokyo" {
		t.Fatalf("after Asia/Tokyo config = %q, want Asia/Tokyo", got)
	}

	conn.ApplyConfig(apiv3.ConnectorConfigResponse{
		Machine: "m1",
	})
	if got := conn.Location().String(); got != "Europe/Paris" {
		t.Fatalf("after legacy empty timezone = %q, want Europe/Paris", got)
	}
}
