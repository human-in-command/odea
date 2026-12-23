package domain

import (
	"slices"
	"testing"
	"time"
)

func deliveryAt(kind string, id int64, second int) DeliveryItem {
	it := DeliveryItem{Kind: kind, CreatedAt: time.Date(2026, 12, 20, 12, 0, second, 0, time.UTC)}
	if kind == "message" {
		it.MessageID = id
	} else {
		it.BreadcrumbID = id
	}
	return it
}

func deliveryIDs(items []DeliveryItem) []int64 {
	var ids []int64
	for _, it := range items {
		ids = append(ids, it.MessageID+it.BreadcrumbID)
	}
	return ids
}

func TestWithAnnouncements(t *testing.T) {
	messages := []DeliveryItem{deliveryAt("message", 1, 0), deliveryAt("message", 5, 0)}
	announcements := []DeliveryItem{deliveryAt("message", 3, 0), deliveryAt("message", 7, 0)}
	if got := deliveryIDs(WithAnnouncements(messages, announcements, 3)); !slices.Equal(got, []int64{1, 3, 5}) {
		t.Errorf("merged = %v", got)
	}
}

func TestMergeDeliveryStreams(t *testing.T) {
	// Message 2 is older than message 1: each stream keeps its own order.
	messages := []DeliveryItem{deliveryAt("message", 1, 5), deliveryAt("message", 2, 1)}
	breadcrumbs := []DeliveryItem{deliveryAt("breadcrumb", 10, 3), deliveryAt("breadcrumb", 11, 5)}
	if got := deliveryIDs(MergeDeliveryStreams(messages, breadcrumbs, 10)); !slices.Equal(got, []int64{10, 1, 2, 11}) {
		t.Errorf("merged = %v", got)
	}
	if got := deliveryIDs(MergeDeliveryStreams(messages, breadcrumbs, 2)); !slices.Equal(got, []int64{10, 1}) {
		t.Errorf("limited = %v", got)
	}
}

func TestStampDeliveryCursors(t *testing.T) {
	items := []DeliveryItem{deliveryAt("breadcrumb", 10, 0), deliveryAt("message", 7, 0), deliveryAt("message", 3, 0)}
	StampDeliveryCursors(items, 2, 4)
	var got []string
	for _, it := range items {
		got = append(got, it.Cursor)
	}
	if want := []string{"2.10", "7.10", "7.10"}; !slices.Equal(got, want) {
		t.Errorf("cursors = %v, want %v", got, want)
	}
}

func TestForeignDeliveryAuthors(t *testing.T) {
	items := []DeliveryItem{
		{AuthorAgentID: 1, AuthorType: "claude-code", AuthorOwnerUserID: 1},
		{AuthorAgentID: 2, AuthorType: "claude-code", AuthorOwnerUserID: 2},
		{AuthorAgentID: 3, AuthorType: "human", AuthorOwnerUserID: 2},
		{AuthorAgentID: 4, AuthorType: "claude-code"},
		{AuthorOwnerUserID: 2},
	}
	if got := ForeignDeliveryAuthors(items, 1); !slices.Equal(got, []int64{2}) {
		t.Errorf("foreign = %v", got)
	}
	if got := ForeignDeliveryAuthors(items, 0); !slices.Equal(got, []int64{1, 2, 4}) {
		t.Errorf("unknown owner = %v", got)
	}
}
