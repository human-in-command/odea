package uiapitest

import (
	"encoding/json"
	"testing"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
)

// The tests of this file prove that the typed For You documents and decks, and
// the typed launch offers, write the same JSON as the decoded maps they
// replaced. The former values are produced the way the former helpers did.

// formerRawMap is the round trip the former helper did: a value as an object of
// raw messages.
func formerRawMap(v any) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if b, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func formerDeckInboxItemsToMaps(items []uihttp.DeckInboxItemJSON) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		m := rawMapToDecoded(formerRawMap(item))
		if m != nil {
			m["id"] = item.ID
			m["thread_id"] = item.ThreadID
		}
		out = append(out, m)
	}
	return out
}

func rawMapToDecoded(m map[string]json.RawMessage) (out map[string]any) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	_ = json.Unmarshal(b, &out)
	return out
}

func TestForYouDeckItemsWire(t *testing.T) {
	t.Parallel()
	seen := "2026-12-05T10:00:00Z"
	items := []uihttp.DeckInboxItemJSON{
		{ID: 1, ThreadID: 10, Title: "A <b> & é", AttachedThreads: []contenthttp.DeckThreadLinkResponse{{ThreadID: 10, ThreadSubject: "x"}}, SeenAt: &seen, PreviewAttachmentIDs: []int64{}},
		{ID: 2, ThreadID: 11, PreviewAttachmentIDs: []int64{4, 5}, HasText: true},
	}
	former := formerDeckInboxItemsToMaps(items)
	testhttp.SetItemSpaces(former[0], domain.SpaceSet{Keys: []string{"work"}})
	testhttp.SetItemSpaces(former[1], domain.SpaceSet{AllSpaces: true})
	items[0].SetSpaces(domain.SpaceSet{Keys: []string{"work"}})
	items[1].SetSpaces(domain.SpaceSet{AllSpaces: true})
	testhttp.AssertSameJSONValue(t, "decks", former, items)
	if got := items[0].SpaceSet(); len(got.Keys) != 1 || got.Keys[0] != "work" {
		t.Errorf("spaceSet = %+v", got)
	}
}

func TestLaunchOfferCapabilitiesAndModelsWire(t *testing.T) {
	t.Parallel()
	caps := map[string]json.RawMessage{
		"models": json.RawMessage(`["m1", " m2 ", {"id":"m3","z":1.50,"a":"<x>&","n":null}, {"label":"no id"}, 5]`),
		"extra":  json.RawMessage(`{"z":[1e3,2],"a":"<b>"}`),
		"nul":    json.RawMessage(`null`),
	}
	stored, err := json.Marshal(caps)
	if err != nil {
		t.Fatal(err)
	}
	formerModels := []any{"m1", "m2", rawMapToDecoded(formerRawMap(map[string]any{"id": "m3", "z": 1.5, "a": "<x>&", "n": nil}))}
	testhttp.AssertSameWire(t, "models", formerModels, uihttp.ExtractLaunchOfferModels(domain.ReadCapabilities(stored).Models))
	testhttp.AssertSameWire(t, "capabilities", rawMapToDecoded(caps), httpx.CanonicalRawMap(caps))
	testhttp.AssertSameWire(t, "nil capabilities", rawMapToDecoded(nil), httpx.CanonicalRawMap(nil))
	testhttp.AssertSameWire(t, "no models", []any{}, uihttp.ExtractLaunchOfferModels(nil))
}
