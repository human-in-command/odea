package httpapi

import (
	"encoding/json"
	"testing"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	projectshttp "odea/server/internal/adapters/httpapi/projects"
	"odea/server/internal/domain"
)

func TestSrvAnyLotH2WireParity(t *testing.T) {
	t.Parallel()

	assertRawParity := func(t *testing.T, name string, newVal any, oldVal any) {
		t.Helper()
		got, err := json.Marshal(newVal)
		if err != nil {
			t.Fatalf("%s: marshal new: %v", name, err)
		}
		want, err := json.Marshal(oldVal)
		if err != nil {
			t.Fatalf("%s: marshal old: %v", name, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s raw bytes mismatch:\n got: %s\nwant: %s", name, got, want)
		}
	}

	t.Run("AttachmentPreviewState and AttachmentPreviewKind preserve unknown and pointer forms", func(t *testing.T) {
		newResp := contenthttp.AttachmentPreviewImageResponse{
			ID: 7, State: domain.AttachmentPreviewState("legacy_state"),
			Image:  contenthttp.AttachmentPreviewSize{Width: 10, Height: 20, Animated: false},
			Kind:   domain.AttachmentPreviewKind("legacy_kind"),
			Format: "png", Width: 10, Height: 20, ContentType: "image/png", Size: 123, Name: "a.png",
		}
		oldResp := struct {
			ID          int64                             `json:"id"`
			State       string                            `json:"state"`
			Image       contenthttp.AttachmentPreviewSize `json:"image"`
			Kind        string                            `json:"kind"`
			Format      string                            `json:"format"`
			Width       int                               `json:"width"`
			Height      int                               `json:"height"`
			Animated    bool                              `json:"animated"`
			ContentType string                            `json:"content_type"`
			Size        int64                             `json:"size"`
			Name        string                            `json:"name"`
		}{
			ID: 7, State: "legacy_state",
			Image: contenthttp.AttachmentPreviewSize{Width: 10, Height: 20, Animated: false},
			Kind:  "legacy_kind", Format: "png", Width: 10, Height: 20,
			ContentType: "image/png", Size: 123, Name: "a.png",
		}
		assertRawParity(t, "contenthttp.AttachmentPreviewImageResponse", newResp, oldResp)

		// Pointer field FormatPt on PDF preview: nil -> null.
		pdfNull := contenthttp.AttachmentPreviewPDF{Pages: 3, FormatPt: nil}
		oldPDFNull := struct {
			Pages    int     `json:"pages"`
			FormatPt *[2]int `json:"format_pt"`
		}{Pages: 3, FormatPt: nil}
		assertRawParity(t, "contenthttp.AttachmentPreviewPDF null", pdfNull, oldPDFNull)
	})

	t.Run("DeckState and HumanReadState preserve unknown and empty/null/absent pointers", func(t *testing.T) {
		deck := contenthttp.DeckToJSON(domain.Deck{
			ID: 1, ThreadID: 2, OriginThreadID: 2, Title: "D",
			Nature: "read", Audience: "human",
			State: "legacy_deck_state", Round: 1,
		}, false)
		if deck.State != domain.DeckState("legacy_deck_state") {
			t.Fatalf("contenthttp.DeckToJSON altered unknown state: got %q", deck.State)
		}
		reviewed := contenthttp.DeckToJSON(domain.Deck{
			ID: 2, ThreadID: 2, OriginThreadID: 2, Title: "D2",
			Nature: "read", Audience: "human",
			State: string(domain.DeckStateReviewed), Round: 1,
		}, false)
		if reviewed.State != domain.DeckStateReviewed {
			t.Fatalf("contenthttp.DeckToJSON reviewed state: got %q", reviewed.State)
		}

		empty := ""
		docStateNull := contenthttp.DocumentHumanState{
			Human: nil, State: domain.HumanReadState("legacy_read"), Comment: &empty, OpenedAt: nil, FiledAt: nil,
		}
		oldDocStateNull := struct {
			Human    *string `json:"human"`
			State    string  `json:"state"`
			Comment  *string `json:"comment"`
			OpenedAt *string `json:"opened_at"`
			FiledAt  *string `json:"filed_at"`
		}{
			Human: nil, State: "legacy_read", Comment: &empty, OpenedAt: nil, FiledAt: nil,
		}
		assertRawParity(t, "contenthttp.DocumentHumanState", docStateNull, oldDocStateNull)

		// Content *string with omitempty: absent when nil, present when &"".
		docAbsent := contenthttp.DocumentResponse{ID: 1, SecretLike: []string{}}
		docEmpty := contenthttp.DocumentResponse{ID: 1, SecretLike: []string{}, Content: &empty}
		bAbs, _ := json.Marshal(docAbsent)
		bEmp, _ := json.Marshal(docEmpty)
		var mAbs, mEmp map[string]any
		_ = json.Unmarshal(bAbs, &mAbs)
		_ = json.Unmarshal(bEmp, &mEmp)
		if _, has := mAbs["content"]; has {
			t.Fatalf("expected absent content when nil, got %s", bAbs)
		}
		if v, has := mEmp["content"]; !has || v != "" {
			t.Fatalf("expected empty string content when &\"\", got %s", bEmp)
		}
	})

	t.Run("ThreadMarkKind AuthFactorKind InviteStatus AnnouncementWireState GatewayPresenceState", func(t *testing.T) {
		empty := ""
		mark := forYouThreadMark{Kind: domain.ThreadMarkKind("legacy_mark"), Note: &empty, Since: "2026-12-20T00:00:00Z"}
		oldMark := struct {
			Kind  string  `json:"kind"`
			Note  *string `json:"note"`
			Since string  `json:"since"`
		}{Kind: "legacy_mark", Note: &empty, Since: "2026-12-20T00:00:00Z"}
		assertRawParity(t, "forYouThreadMark", mark, oldMark)

		factor := forYouFactorChangeJSON{
			Action: "added", At: "2026-12-20T00:00:00Z", Browser: nil, ID: 9, IP: &empty,
			Kind: domain.AuthFactorKind("legacy_factor"), Label: nil, Origin: nil, Text: "t",
		}
		oldFactor := struct {
			Action  string  `json:"action"`
			At      string  `json:"at"`
			Browser *string `json:"browser"`
			ID      int64   `json:"id"`
			IP      *string `json:"ip"`
			Kind    string  `json:"kind"`
			Label   *string `json:"label"`
			Origin  *string `json:"origin"`
			Text    string  `json:"text"`
		}{
			Action: "added", At: "2026-12-20T00:00:00Z", Browser: nil, ID: 9, IP: &empty,
			Kind: "legacy_factor", Label: nil, Origin: nil, Text: "t",
		}
		assertRawParity(t, "forYouFactorChangeJSON", factor, oldFactor)

		invite := invitePendingPayload{
			Pending: true, PendingInvitation: true, Status: domain.InviteStatus("legacy_status"),
			InviteID: 4, ThreadID: 5, Participant: pendingParticipantJSON{Name: "a", PublicNameSource: nil}, Message: "m",
		}
		oldInvite := struct {
			Pending           bool                   `json:"pending"`
			PendingInvitation bool                   `json:"pending_invitation"`
			Status            string                 `json:"status"`
			InviteID          int64                  `json:"invite_id"`
			ThreadID          int64                  `json:"thread_id"`
			Participant       pendingParticipantJSON `json:"participant"`
			Message           string                 `json:"message"`
		}{
			Pending: true, PendingInvitation: true, Status: "legacy_status",
			InviteID: 4, ThreadID: 5, Participant: pendingParticipantJSON{Name: "a", PublicNameSource: nil}, Message: "m",
		}
		assertRawParity(t, "invitePendingPayload", invite, oldInvite)

		ann := announcementResponse{
			Mine: false, State: domain.AnnouncementWireState("legacy_ann"),
			TakenAt: nil, TakenBy: nil, TakenByAgent: nil, TakenBySession: nil,
			Team: announcementTeamJSON{ID: 1, Name: "t"}, TeamID: 1,
		}
		oldAnn := struct {
			Mine           bool                 `json:"mine"`
			State          string               `json:"state"`
			TakenAt        *string              `json:"taken_at"`
			TakenBy        announcementTakenBy  `json:"taken_by"`
			TakenByAgent   *int64               `json:"taken_by_agent"`
			TakenBySession *int64               `json:"taken_by_session"`
			Team           announcementTeamJSON `json:"team"`
			TeamID         int64                `json:"team_id"`
		}{
			Mine: false, State: "legacy_ann", TakenAt: nil, TakenBy: nil,
			TakenByAgent: nil, TakenBySession: nil, Team: announcementTeamJSON{ID: 1, Name: "t"}, TeamID: 1,
		}
		assertRawParity(t, "announcementResponse", ann, oldAnn)

		gw := uiGatewayPresence{State: domain.GatewayPresenceState("legacy_gw"), SinceS: nil, PaceS: nil, ReadUpto: 10}
		oldGw := struct {
			State    string `json:"state"`
			SinceS   *int64 `json:"since_s"`
			PaceS    *int64 `json:"pace_s"`
			ReadUpto int64  `json:"read_up_to"`
		}{State: "legacy_gw", SinceS: nil, PaceS: nil, ReadUpto: 10}
		assertRawParity(t, "uiGatewayPresence", gw, oldGw)
	})

	t.Run("AvailabilityActivityState OrgAccountState WelcomeRepoQuestionKind GatewayAllowedAction", func(t *testing.T) {
		avail := uiAvailabilityActivityItemJSON{
			MessageID: 1, Role: domain.AvailabilityActivityRole("announcer"),
			State: domain.AvailabilityActivityState("legacy_avail"), At: "2026-12-20T00:00:00Z",
			Subject: "s", Excerpt: "e", Taker: nil, ThreadID: 2,
		}
		oldAvail := struct {
			MessageID int64                `json:"message_id"`
			Role      string               `json:"role"`
			State     string               `json:"state"`
			At        string               `json:"at"`
			Subject   string               `json:"subject"`
			Excerpt   string               `json:"excerpt"`
			Author    uiActivityPartyJSON  `json:"author"`
			Taker     *uiActivityPartyJSON `json:"taker"`
			ThreadID  int64                `json:"thread_id"`
		}{
			MessageID: 1, Role: "announcer", State: "legacy_avail", At: "2026-12-20T00:00:00Z",
			Subject: "s", Excerpt: "e", Taker: nil, ThreadID: 2,
		}
		assertRawParity(t, "uiAvailabilityActivityItemJSON", avail, oldAvail)

		org := orgAccountStateJSON{Login: "u", State: domain.OrgAccountState("legacy_org")}
		assertRawParity(t, "orgAccountStateJSON", org, map[string]any{"login": "u", "state": "legacy_org"})

		wq := domain.WelcomeRepoQuestion{Kind: domain.WelcomeRepoQuestionKind("legacy_wq"), Text: "q"}
		assertRawParity(t, "WelcomeRepoQuestion", wq, map[string]any{"kind": "legacy_wq", "text": "q"})

		allowed := []domain.GatewayAllowedAction{domain.GatewayAllowedRead, domain.GatewayAllowedAction("legacy_action")}
		assertRawParity(t, "GatewayAllowedAction", allowed, []string{"read", "legacy_action"})

		permCancelled := struct {
			State domain.PermissionRequestState `json:"state"`
		}{State: domain.PermissionRequestStateCancelled}
		assertRawParity(t, "PermissionRequestStateCancelled", permCancelled, struct {
			State string `json:"state"`
		}{State: "cancelled"})

		closedNoAgent := struct {
			ClosedReason domain.ThreadClosedReason `json:"closed_reason"`
		}{ClosedReason: domain.ThreadClosedReasonNoAgent}
		assertRawParity(t, "ThreadClosedReasonNoAgent", closedNoAgent, struct {
			ClosedReason string `json:"closed_reason"`
		}{ClosedReason: "no_agent"})
	})

	t.Run("ProjectStatus DriftKind RepositoryAlertKind PreflightIssueKind MachineKind SheetAuthorKind ThreadSheetState", func(t *testing.T) {
		empty := ""
		now := time.Date(2026, 12, 20, 1, 2, 3, 0, time.UTC)
		sv := projectshttp.SheetVersionToJSON(domain.RepositorySheetVersion{
			ID: 1, RepositoryID: 2, Version: 3, Title: "t", Mission: "m", Purpose: "p",
			WhatToAsk: []string{}, Responsibilities: "r", OutOfScope: []string{},
			Status: "legacy_project_status", AuthorKind: "legacy_author_kind",
			AuthorLabel: "a", Reason: "why", PreflightOK: false,
			PreflightIssues: []domain.PreflightIssue{{Field: "f", Kind: domain.PreflightIssueKind("legacy_pf"), Matched: "x", Message: "msg", Suggestion: "s"}},
			CreatedAt:       now,
		})
		bSV, err := json.Marshal(sv)
		if err != nil {
			t.Fatal(err)
		}
		var mSV map[string]any
		if err := json.Unmarshal(bSV, &mSV); err != nil {
			t.Fatal(err)
		}
		if mSV["status"] != "legacy_project_status" || mSV["author_kind"] != "legacy_author_kind" {
			t.Fatalf("unexpected status/author_kind in %s", bSV)
		}
		// AuthorMachine *string with omitempty must be absent when nil.
		if _, has := mSV["author_machine"]; has {
			t.Fatalf("expected absent author_machine when nil, got %s", bSV)
		}

		drift := httpx.DriftJSON{
			ID: 1, RepositoryID: 2, MachineID: 3, Machine: "m", Fingerprint: "fp",
			Kind: domain.DriftKind("legacy_drift"), Subject: "s", Summary: "sum",
			Details: json.RawMessage(`{}`), DetectedAt: "2026-12-20T00:00:00Z",
			ResolvedAt: nil, ResolvedBy: &empty, Resolution: nil,
		}
		oldDrift := struct {
			ID           int64           `json:"id"`
			RepositoryID int64           `json:"repository_id"`
			MachineID    int64           `json:"machine_id"`
			Machine      string          `json:"machine"`
			Fingerprint  string          `json:"fingerprint"`
			Kind         string          `json:"kind"`
			Subject      string          `json:"subject"`
			Summary      string          `json:"summary"`
			Details      json.RawMessage `json:"details"`
			DetectedAt   string          `json:"detected_at"`
			ResolvedAt   *string         `json:"resolved_at"`
			ResolvedBy   *string         `json:"resolved_by"`
			Resolution   *string         `json:"resolution"`
		}{
			ID: 1, RepositoryID: 2, MachineID: 3, Machine: "m", Fingerprint: "fp",
			Kind: "legacy_drift", Subject: "s", Summary: "sum",
			Details: json.RawMessage(`{}`), DetectedAt: "2026-12-20T00:00:00Z",
			ResolvedAt: nil, ResolvedBy: &empty, Resolution: nil,
		}
		assertRawParity(t, "driftJSON", drift, oldDrift)

		alert := forYouProjectAlertJSON{
			ID: 1, RepositoryID: 2, RepositoryKey: "k", RepositoryName: "n", DisplayName: "d",
			Kind: domain.RepositoryAlertKind("legacy_alert"), Diff: []httpx.SheetDiffEntryJSON{},
			ActorLabel: "a", Reason: "r", CreatedAt: "2026-12-20T00:00:00Z",
		}
		bAlert, _ := json.Marshal(alert)
		var mAlert map[string]any
		_ = json.Unmarshal(bAlert, &mAlert)
		if _, has := mAlert["base_author"]; has {
			t.Fatalf("expected absent omitempty base_author, got %s", bAlert)
		}
		if v, has := mAlert["base_version"]; !has || v != nil {
			t.Fatalf("expected null base_version, got %s", bAlert)
		}

		mach := httpx.MachineJSON{ID: 1, Name: "m", Kind: domain.MachineKind("legacy_mach"), Online: true}
		oldMach := struct {
			ID     int64  `json:"id"`
			Name   string `json:"name"`
			Kind   string `json:"kind"`
			Online bool   `json:"online"`
		}{ID: 1, Name: "m", Kind: "legacy_mach", Online: true}
		assertRawParity(t, "machineJSON", mach, oldMach)

		ts := httpx.ThreadSheetVisibilityPayload{
			ThreadID: 1, RepositoryID: 2, State: domain.ThreadSheetState("legacy_ts"),
			DecidedAt: "2026-12-20T00:00:00Z", DecidedBy: "u",
		}
		oldTS := struct {
			ThreadID     int64  `json:"thread_id"`
			RepositoryID int64  `json:"repository_id"`
			State        string `json:"state"`
			DecidedAt    string `json:"decided_at"`
			DecidedBy    string `json:"decided_by"`
		}{
			ThreadID: 1, RepositoryID: 2, State: "legacy_ts",
			DecidedAt: "2026-12-20T00:00:00Z", DecidedBy: "u",
		}
		assertRawParity(t, "threadSheetVisibilityPayload", ts, oldTS)
	})
}
