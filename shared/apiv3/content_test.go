package apiv3

import (
	"encoding/json"
	"testing"
)

func TestContentClosedLists(t *testing.T) {
	check := func(name string, validOK, invalidOK bool) {
		t.Helper()
		if !validOK || invalidOK {
			t.Fatalf("%s.Valid check failed (valid=%v invalid=%v)", name, validOK, invalidOK)
		}
	}
	for _, s := range AllThreadStates() {
		check("ThreadState", s.Valid(), ThreadState("unknown").Valid())
	}
	for _, s := range AllRemarkAnchorStates() {
		check("RemarkAnchorState", s.Valid(), RemarkAnchorState("unknown").Valid())
	}
	for _, v := range AllBlockTypes() {
		check("BlockType", v.Valid(), BlockType("unknown").Valid())
	}
	for _, v := range AllBlockVersionOperations() {
		check("BlockVersionOperation", v.Valid(), BlockVersionOperation("unknown").Valid())
	}
	for _, v := range AllDeckNatures() {
		check("DeckNature", v.Valid(), DeckNature("unknown").Valid())
	}
	for _, v := range AllDeckStates() {
		check("DeckState", v.Valid(), DeckState("unknown").Valid())
	}
	for _, v := range AllDeckReaderStates() {
		check("DeckReaderState", v.Valid(), DeckReaderState("unknown").Valid())
	}
	for _, v := range AllDeckTurns() {
		check("DeckTurn", v.Valid(), DeckTurn("unknown").Valid())
	}
	for _, v := range AllDeckWarningCodes() {
		check("DeckWarningCode", v.Valid(), DeckWarningCode("unknown").Valid())
	}
	for _, v := range AllDocumentAudiences() {
		check("DocumentAudience", v.Valid(), DocumentAudience("unknown").Valid())
	}
	for _, v := range AllHumanReadStates() {
		check("HumanReadState", v.Valid(), HumanReadState("unknown").Valid())
	}
	for _, v := range AllGatewayStates() {
		check("GatewayState", v.Valid(), GatewayState("unknown").Valid())
	}
	for _, v := range AllGatewayPermissions() {
		check("GatewayPermission", v.Valid(), GatewayPermission("unknown").Valid())
	}
	for _, v := range AllGatewayHistoryScopes() {
		check("GatewayHistoryScope", v.Valid(), GatewayHistoryScope("unknown").Valid())
	}
	for _, v := range AllGatewayProposalActions() {
		check("GatewayProposalAction", v.Valid(), GatewayProposalAction("unknown").Valid())
	}
	for _, v := range AllGatewayProposalWireStates() {
		check("GatewayProposalWireState", v.Valid(), GatewayProposalWireState("unknown").Valid())
	}
}

func TestContentResponseRoundTrip(t *testing.T) {
	ts := "2026-12-20T10:00:00Z"
	content := "Body"
	who := ActorIdentity{Name: "agent-a", AgentType: "claude", SessionRole: "dev"}

	docList := DocumentListResponse{
		Items: []DocumentListItemResponse{{
			DocumentResponse: DocumentResponse{
				ID: 1, ThreadID: 10, Title: "Doc", Version: 1, Author: who,
				Audience: DocumentAudienceHuman, CreatedAt: ts, SecretLike: []string{},
			},
			HumanState:           DocumentHumanState{State: HumanReadStateNew},
			PreviewAttachmentIDs: []int64{},
		}},
		Total: 1,
	}
	raw, err := json.Marshal(docList)
	if err != nil {
		t.Fatal(err)
	}
	var gotDocList DocumentListResponse
	if err := json.Unmarshal(raw, &gotDocList); err != nil {
		t.Fatal(err)
	}
	if gotDocList.Total != 1 || len(gotDocList.Items) != 1 || gotDocList.Items[0].Title != "Doc" {
		t.Fatalf("unexpected DocumentListResponse round-trip: %+v", gotDocList)
	}

	blocks := []BlockResponse{{
		ID: 5, DocumentID: 2, DeckID: 2, ThreadID: 10, Position: 1, Round: 1,
		Type: BlockTypeText, Content: &content, Choices: []DeckChoice{{Key: "keep", Label: "Keep"}},
		Author: who, Owner: who, ModifiedBy: who, CreatedAt: ts, ModifiedAt: ts,
		Remarks: []RemarkResponse{}, OpenProposals: []int64{}, SecretLike: []string{}, Version: 1,
	}}
	deckList := DeckListResponse{
		Items: []DeckListItemResponse{{
			DeckResponse: DeckResponse{
				ID: 2, ThreadID: 10, OriginThreadID: 10, IsOrigin: true,
				AccessMode: DeckAccessModeEdit, EffectiveAccessMode: DeckAccessModeEdit,
				AttachedThreads: []DeckThreadLinkResponse{{
					ThreadID: 11, ThreadSubject: "Sub", ThreadState: ThreadStateOpen,
					AccessMode: DeckAccessModeRead, AttachedAt: ts,
				}},
				Title: "Deck", Nature: DeckNatureDecide, Choices: []DeckChoice{},
				Audience: DocumentAudienceHuman, State: DeckStateReady, Round: 1,
				Owner: who, CreatedAt: ts, BlockCount: 1, Blocks: &blocks,
			},
			ModifiedAt: ts, HumanState: DocumentHumanState{State: HumanReadStateOpen},
			PreviewAttachmentIDs: []int64{},
		}},
		Total: 1,
	}
	deckRaw, err := json.Marshal(deckList)
	if err != nil {
		t.Fatal(err)
	}
	var gotDeckList DeckListResponse
	if err := json.Unmarshal(deckRaw, &gotDeckList); err != nil {
		t.Fatal(err)
	}
	if gotDeckList.Total != 1 || gotDeckList.Items[0].Blocks == nil || len(*gotDeckList.Items[0].Blocks) != 1 {
		t.Fatalf("unexpected DeckListResponse round-trip: %+v", gotDeckList)
	}

	gwList := GatewayListResponse{
		Gateways: []GatewayResponse{{
			ID: 3, ThreadID: 10, Name: "Guest", State: GatewayStateToActivate,
			Permissions: GatewayPermissionReadOnly, HistoryScope: GatewayHistoryScopeSinceCreation,
			CreatedAt: ts, CreatedBy: "louis", ExpiresOn: ts,
			Code: OptValue("ABC"), DocLink: OptValue("https://x/gateway/doc"),
			Link: OptNull[string](),
		}},
	}
	gwRaw, err := json.Marshal(gwList)
	if err != nil {
		t.Fatal(err)
	}
	var gotGW GatewayListResponse
	if err := json.Unmarshal(gwRaw, &gotGW); err != nil {
		t.Fatal(err)
	}
	if len(gotGW.Gateways) != 1 || !gotGW.Gateways[0].Code.IsSet() || *gotGW.Gateways[0].Code.Ptr() != "ABC" || !gotGW.Gateways[0].Link.IsSet() || gotGW.Gateways[0].Link.Ptr() != nil {
		t.Fatalf("unexpected GatewayListResponse round-trip: %+v", gotGW)
	}

	sec := EntrustHumanSecretResponse{
		ID: 9, ThreadID: 10, Label: "API key", ForHuman: true, ExpiresAt: ts, TTLMinutes: 15, MessageID: 44,
	}
	secRaw, err := json.Marshal(sec)
	if err != nil {
		t.Fatal(err)
	}
	var gotSec EntrustHumanSecretResponse
	if err := json.Unmarshal(secRaw, &gotSec); err != nil {
		t.Fatal(err)
	}
	if gotSec != sec {
		t.Fatalf("unexpected EntrustHumanSecretResponse round-trip: %+v", gotSec)
	}

	refs := NewTextRefs()
	if !refs.Empty() {
		t.Fatalf("expected NewTextRefs to start empty")
	}
	refs.Threads["10"] = TextRefThread{Title: "Main"}
	if refs.Empty() {
		t.Fatalf("expected populated TextRefsResponse not to be empty")
	}

	docDetail := DocumentDetailResponse{
		DocumentResponse: docList.Items[0].DocumentResponse,
		HumanState:       DocumentHumanState{State: HumanReadStateNew},
		Refs:             refs,
	}
	docDetailRaw, err := json.Marshal(docDetail)
	if err != nil {
		t.Fatal(err)
	}
	var gotDocDetail DocumentDetailResponse
	if err := json.Unmarshal(docDetailRaw, &gotDocDetail); err != nil {
		t.Fatal(err)
	}
	if gotDocDetail.Refs == nil || gotDocDetail.Refs.Threads["10"].Title != "Main" {
		t.Fatalf("unexpected DocumentDetailResponse round-trip: %+v", gotDocDetail)
	}

	deckDetail := DeckDetailResponse{
		DeckResponse:  deckList.Items[0].DeckResponse,
		ModifiedAt:    ts,
		GlobalRemarks: []RemarkResponse{},
		HumanState:    DocumentHumanState{State: HumanReadStateOpen},
		Refs:          refs,
	}
	deckDetailRaw, err := json.Marshal(deckDetail)
	if err != nil {
		t.Fatal(err)
	}
	var gotDeckDetail DeckDetailResponse
	if err := json.Unmarshal(deckDetailRaw, &gotDeckDetail); err != nil {
		t.Fatal(err)
	}
	if gotDeckDetail.Refs == nil || gotDeckDetail.Refs.Threads["10"].Title != "Main" {
		t.Fatalf("unexpected DeckDetailResponse round-trip: %+v", gotDeckDetail)
	}
}
