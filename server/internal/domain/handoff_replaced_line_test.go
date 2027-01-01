package domain

import "testing"

func TestReplacedLineIsQuietForEveryone(t *testing.T) {
	replaced := []byte(`{"cause":"handoff","handoff":{"stage":"replaced","predecessor":"old","successor":"new"}}`)
	if IsSilentSystemEvent("invited", replaced) {
		t.Error("a silent line is never delivered to the replaced session")
	}
	if !IsQuietSystemEvent("invited", replaced) {
		t.Error("the line would wake the replaced session")
	}
	if got := WithoutLoneQuietItems([]DeliveryItem{{Quiet: true}}); len(got) != 0 {
		t.Errorf("alone, it is delivered: %+v", got)
	}
}
