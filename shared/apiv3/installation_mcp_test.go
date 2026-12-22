package apiv3

import (
	"reflect"
	"testing"
)

func TestInstallationMCPNormalized(t *testing.T) {
	if (*InstallationMCP)(nil).Normalized() != nil {
		t.Fatal("nil stays nil")
	}
	if (&InstallationMCP{ProjectMode: "bogus", GlobalScope: GlobalMCPAuditable}).Normalized() != nil {
		t.Fatal("unknown mode is dropped")
	}
	if (&InstallationMCP{ProjectMode: ProjectMCPNative, GlobalScope: "bogus"}).Normalized() != nil {
		t.Fatal("unknown scope is dropped")
	}
	got := (&InstallationMCP{ProjectMode: ProjectMCPInjected, GlobalScope: GlobalMCPAuditable,
		DetectedGlobalMCPs: []string{"b", "a", "b"}}).Normalized()
	if !reflect.DeepEqual(got.DetectedGlobalMCPs, []string{"a", "b"}) {
		t.Fatalf("names sorted and deduplicated: %v", got.DetectedGlobalMCPs)
	}
	got = (&InstallationMCP{ProjectMode: ProjectMCPUnsupported, GlobalScope: GlobalMCPUnauditable,
		DetectedGlobalMCPs: []string{"a"}}).Normalized()
	if got.DetectedGlobalMCPs != nil {
		t.Fatal("names are kept only for an auditable scope")
	}
}

func TestMCPClosedLists(t *testing.T) {
	if len(AllProjectMCPModes()) != 4 || len(AllGlobalMCPScopes()) != 3 {
		t.Fatal("closed lists changed")
	}
	if ProjectMCPMode("x").Valid() || GlobalMCPScope("x").Valid() {
		t.Fatal("unknown value valid")
	}
}
