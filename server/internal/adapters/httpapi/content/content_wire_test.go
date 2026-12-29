package content

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestContentSharedWireParity(t *testing.T) {
	t.Parallel()
	ts := "2026-12-20T10:00:00Z"
	who := httpx.ActorIdentityResponse{Name: "agent-a", AgentType: "claude", SessionRole: "dev"}

	assertExact := func(t *testing.T, name string, v any, want string) {
		t.Helper()
		got, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		if string(got) != want {
			t.Fatalf("%s:\n got: %s\nwant: %s", name, got, want)
		}
	}

	t.Run("DocumentListResponse and DocumentReplaceResponse", func(t *testing.T) {
		doc := DocumentResponse{
			ID: 1, ThreadID: 10, Title: "Spec", Version: 1, Author: who,
			Audience: domain.DocumentAudienceHuman, CreatedAt: ts, SecretLike: []string{},
		}
		assertExact(t, "DocumentListResponse", documentListResponse{
			Items: []documentListItemResponse{{
				DocumentResponse:     doc,
				HumanState:           documentHumanState{State: domain.HumanReadStateNew},
				PreviewAttachmentIDs: []int64{},
				Excerpt:              "Summary",
				HasText:              true,
			}},
			Total: 1,
		}, `{"items":[{"id":1,"thread_id":10,"deck_id":null,"title":"Spec","version":1,"author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"audience":"human","pinned":false,"pinned_at":null,"pinned_by":null,"created_at":"2026-12-20T10:00:00Z","archived_at":null,"archived_by":null,"secret_like":[],"audience_human":null,"remarks":0,"human_state":{"human":null,"state":"new","comment":null,"opened_at":null,"filed_at":null},"preview_attachment_ids":[],"excerpt":"Summary","has_images":false,"has_text":true,"has_files":false}],"total":1,"has_more":false,"next_cursor":null}`)

		assertExact(t, "DocumentReplaceResponse", documentReplaceResponse{
			DocumentResponse: doc,
			Unchanged:        true,
			Line:             &documentMessageLine{ID: 44},
		}, `{"id":1,"thread_id":10,"deck_id":null,"title":"Spec","version":1,"author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"audience":"human","pinned":false,"pinned_at":null,"pinned_by":null,"created_at":"2026-12-20T10:00:00Z","archived_at":null,"archived_by":null,"secret_like":[],"unchanged":true,"line":{"id":44}}`)

		assertExact(t, "DocumentDetailResponse", documentDetailResponse{
			DocumentResponse: doc,
			HumanState:       documentHumanState{State: domain.HumanReadStateNew},
			Refs:             &httpx.TextRefsResponse{Threads: map[string]httpx.TextRefThread{"10": {Title: "Main"}}},
		}, `{"id":1,"thread_id":10,"deck_id":null,"title":"Spec","version":1,"author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"audience":"human","pinned":false,"pinned_at":null,"pinned_by":null,"created_at":"2026-12-20T10:00:00Z","archived_at":null,"archived_by":null,"secret_like":[],"human_state":{"human":null,"state":"new","comment":null,"opened_at":null,"filed_at":null},"refs":{"threads":{"10":{"title":"Main"}}}}`)
	})

	t.Run("DeckListResponse and deck operation responses", func(t *testing.T) {
		deck := DeckResponse{
			ID: 2, ThreadID: 10, OriginThreadID: 10, OriginThreadSubject: "Main", IsOrigin: true,
			AccessMode: domain.DeckAccessModeEdit, EffectiveAccessMode: domain.DeckAccessModeEdit,
			AttachedThreads: []DeckThreadLinkResponse{{
				ThreadID: 11, ThreadSubject: "Sub", ThreadState: domain.ThreadStateOpen,
				AccessMode: domain.DeckAccessModeRead, AttachedAt: ts,
			}},
			AttachedCount: 1,
			Title:         "Deck", Nature: domain.DeckNatureDecide,
			Choices:  []deckChoiceResponse{{Key: "keep", Label: "Keep", Resume: false}},
			Audience: domain.DocumentAudienceHuman, Turn: domain.DeckTurnNone, State: domain.DeckStateReady, Round: 1,
			Owner: who, CreatedAt: ts, BlockCount: 1,
		}
		assertExact(t, "DeckListResponse", deckListResponse{
			Items: []deckListItemResponse{{
				DeckResponse:         deck,
				ModifiedAt:           ts,
				HumanState:           deckHumanState{State: domain.HumanReadStateOpen},
				PreviewAttachmentIDs: []int64{},
			}},
			Total: 1,
		}, `{"items":[{"id":2,"thread_id":10,"origin_thread_id":10,"origin_thread_subject":"Main","is_origin":true,"access_mode":"edit","effective_access_mode":"edit","origin_has_active_gateway":false,"attached_threads":[{"thread_id":11,"thread_subject":"Sub","thread_state":"open","is_origin":false,"access_mode":"read","pinned":false,"pinned_at":null,"pinned_by":null,"attached_at":"2026-12-20T10:00:00Z"}],"attached_count":1,"title":"Deck","nature":"decide","choices":[{"key":"keep","label":"Keep","default":false,"resume":false}],"laid_out":false,"audience":"human","question":null,"turn":"none","state":"ready","round":1,"ready_at":null,"reviewed_at":null,"legacy_document_id":null,"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","archived":false,"archived_at":null,"archived_by":null,"pinned":false,"pinned_at":null,"pinned_by":null,"block_count":1,"audience_human":null,"modified_at":"2026-12-20T10:00:00Z","remarks":0,"to_review":0,"version_max":0,"human_state":{"human":null,"state":"open","comment":null,"opened_at":null,"filed_at":null},"preview_attachment_ids":[],"excerpt":"","has_images":false,"has_text":false,"has_files":false}],"total":1,"has_more":false,"next_cursor":null}`)

		assertExact(t, "DeckFeedbackLookup", deckFeedbackLookup{
			At: ts, New: []int64{30, 31},
		}, `{"at":"2026-12-20T10:00:00Z","new":[30,31]}`)

		assertExact(t, "DeckReadyResponse", deckReadyResponse{
			Deck: deck, Round: 2, Blocks: 3, Files: 1, Warnings: []domain.DeckWarning{},
		}, `{"deck":{"id":2,"thread_id":10,"origin_thread_id":10,"origin_thread_subject":"Main","is_origin":true,"access_mode":"edit","effective_access_mode":"edit","origin_has_active_gateway":false,"attached_threads":[{"thread_id":11,"thread_subject":"Sub","thread_state":"open","is_origin":false,"access_mode":"read","pinned":false,"pinned_at":null,"pinned_by":null,"attached_at":"2026-12-20T10:00:00Z"}],"attached_count":1,"title":"Deck","nature":"decide","choices":[{"key":"keep","label":"Keep","default":false,"resume":false}],"laid_out":false,"audience":"human","question":null,"turn":"none","state":"ready","round":1,"ready_at":null,"reviewed_at":null,"legacy_document_id":null,"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","archived":false,"archived_at":null,"archived_by":null,"pinned":false,"pinned_at":null,"pinned_by":null,"block_count":1},"human_sees_change_now":false,"round":2,"blocks":3,"files":1,"warnings":[]}`)

		assertExact(t, "DeckLifecycleResponse", deckLifecycleResponse{
			DeckResponse: deck, Woken: []string{"agent-b"},
		}, `{"id":2,"thread_id":10,"origin_thread_id":10,"origin_thread_subject":"Main","is_origin":true,"access_mode":"edit","effective_access_mode":"edit","origin_has_active_gateway":false,"attached_threads":[{"thread_id":11,"thread_subject":"Sub","thread_state":"open","is_origin":false,"access_mode":"read","pinned":false,"pinned_at":null,"pinned_by":null,"attached_at":"2026-12-20T10:00:00Z"}],"attached_count":1,"title":"Deck","nature":"decide","choices":[{"key":"keep","label":"Keep","default":false,"resume":false}],"laid_out":false,"audience":"human","question":null,"turn":"none","state":"ready","round":1,"ready_at":null,"reviewed_at":null,"legacy_document_id":null,"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","archived":false,"archived_at":null,"archived_by":null,"pinned":false,"pinned_at":null,"pinned_by":null,"block_count":1,"woken":["agent-b"]}`)

		assertExact(t, "DeckAttachResponse", apiv3.DeckAttachResponse{
			DocumentID: 2, DeckID: 2, Title: "Deck", OriginThreadID: 10, TargetThreadID: 11,
			AccessMode: domain.DeckAccessModeRead, EffectiveAccessMode: domain.DeckAccessModeRead,
			Audience: domain.DocumentAudienceHuman, MessageID: 88, AttachedThreads: []DeckThreadLinkResponse{},
		}, `{"document_id":2,"deck_id":2,"title":"Deck","origin_thread_id":10,"target_thread_id":11,"access_mode":"read","effective_access_mode":"read","audience":"human","already":false,"message_id":88,"attached_threads":[],"attached_count":0}`)

		assertExact(t, "DeckDetachResponse", apiv3.DeckDetachResponse{
			DocumentID: 2, DeckID: 2, Title: "Deck", OriginThreadID: 10, TargetThreadID: 11,
			Detached: true, MessageID: 89,
		}, `{"document_id":2,"deck_id":2,"title":"Deck","origin_thread_id":10,"target_thread_id":11,"detached":true,"message_id":89}`)

		assertExact(t, "DeckThreadsResponse", apiv3.DeckThreadsResponse{
			DocumentID: 2, OriginThreadID: 10,
			Threads:         []DeckThreadLinkResponse{},
			AttachedThreads: []DeckThreadLinkResponse{},
		}, `{"document_id":2,"origin_thread_id":10,"threads":[],"attached_threads":[],"attached_count":0}`)

		assertExact(t, "DeckAccessModeResponse", apiv3.DeckAccessModeResponse{
			DocumentID: 2, DeckID: 2, Title: "Deck", OriginThreadID: 10, TargetThreadID: 11,
			AccessMode: domain.DeckAccessModeRead, EffectiveAccessMode: domain.DeckAccessModeRead,
			Changed: true, MessageID: 90,
		}, `{"document_id":2,"deck_id":2,"title":"Deck","origin_thread_id":10,"target_thread_id":11,"access_mode":"read","effective_access_mode":"read","changed":true,"message_id":90}`)

		assertExact(t, "DeckDetailResponse", deckDetailResponse{
			DeckResponse:     deck,
			ModifiedAt:       ts,
			GlobalRemarks:    []remarkResponse{},
			HumanState:       deckHumanState{State: domain.HumanReadStateOpen},
			PendingRemarkIDs: []int64{},
		}, `{"id":2,"thread_id":10,"origin_thread_id":10,"origin_thread_subject":"Main","is_origin":true,"access_mode":"edit","effective_access_mode":"edit","origin_has_active_gateway":false,"attached_threads":[{"thread_id":11,"thread_subject":"Sub","thread_state":"open","is_origin":false,"access_mode":"read","pinned":false,"pinned_at":null,"pinned_by":null,"attached_at":"2026-12-20T10:00:00Z"}],"attached_count":1,"title":"Deck","nature":"decide","choices":[{"key":"keep","label":"Keep","default":false,"resume":false}],"laid_out":false,"audience":"human","question":null,"turn":"none","state":"ready","round":1,"ready_at":null,"reviewed_at":null,"legacy_document_id":null,"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","archived":false,"archived_at":null,"archived_by":null,"pinned":false,"pinned_at":null,"pinned_by":null,"block_count":1,"human_sees_change_now":false,"modified_at":"2026-12-20T10:00:00Z","global_remarks":[],"open_proposals":0,"to_review":0,"human_state":{"human":null,"state":"open","comment":null,"opened_at":null,"filed_at":null},"pending_remark_ids":[],"pending_remarks":0}`)
	})

	t.Run("Block and remark responses", func(t *testing.T) {
		txt := "Hello"
		blk := BlockResponse{
			ID: 5, DocumentID: 2, DeckID: 2, ThreadID: 10, Position: 1, Round: 1,
			Type: domain.BlockTypeText, Content: &txt, Choices: []deckChoiceResponse{},
			Author: who, Owner: who, ModifiedBy: who, CreatedAt: ts, ModifiedAt: ts,
			Remarks: []remarkResponse{}, OpenProposals: []int64{}, SecretLike: []string{}, Version: 1,
		}
		assertExact(t, "BlockCreatedResponse", blockCreatedResponse{
			Block: blk, DocumentID: 2, ID: 5, Position: 1, Round: 1, Type: domain.BlockTypeText, Version: 1, Warnings: []domain.DeckWarning{},
		}, `{"block":{"announced_at":null,"archived":false,"archived_at":null,"attachment":null,"author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"beside":null,"caption":null,"choices":[],"content":"Hello","created_at":"2026-12-20T10:00:00Z","deck_id":2,"description":null,"document_id":2,"heading":null,"heading_only":false,"id":5,"modified_at":"2026-12-20T10:00:00Z","modified_by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"open_proposals":[],"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"panel":null,"position":1,"progress":null,"recommended":null,"remarks":[],"round":1,"secret_like":[],"section":null,"status":null,"thread_id":10,"title":null,"type":"text","version":1,"writer":null,"writing_since":null},"document_id":2,"human_sees_change_now":false,"id":5,"position":1,"round":1,"type":"text","version":1,"warnings":[]}`)

		assertExact(t, "BlockVersionsResponse", blockVersionsResponse{
			Block: blk,
			Items: []blockVersionItem{{
				At: ts, By: who, Content: &txt, Operation: domain.BlockVersionAdd, Position: 1, Version: 1,
			}},
			Total: 1,
			Versions: []blockVersionItem{{
				At: ts, By: who, Content: &txt, Operation: domain.BlockVersionAdd, Position: 1, Version: 1,
			}},
		}, `{"block":{"announced_at":null,"archived":false,"archived_at":null,"attachment":null,"author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"beside":null,"caption":null,"choices":[],"content":"Hello","created_at":"2026-12-20T10:00:00Z","deck_id":2,"description":null,"document_id":2,"heading":null,"heading_only":false,"id":5,"modified_at":"2026-12-20T10:00:00Z","modified_by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"open_proposals":[],"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"panel":null,"position":1,"progress":null,"recommended":null,"remarks":[],"round":1,"secret_like":[],"section":null,"status":null,"thread_id":10,"title":null,"type":"text","version":1,"writer":null,"writing_since":null},"items":[{"archived":false,"at":"2026-12-20T10:00:00Z","attachment":null,"by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"caption":null,"content":"Hello","operation":"add","piece_id":null,"position":1,"proposal":null,"status":null,"version":1}],"total":1,"versions":[{"archived":false,"at":"2026-12-20T10:00:00Z","attachment":null,"by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"caption":null,"content":"Hello","operation":"add","piece_id":null,"position":1,"proposal":null,"status":null,"version":1}]}`)

		assertExact(t, "DeckFileResponse", deckFileResponse{
			Block: blk, Line: &deckFileLineResponse{Grouped: true, ID: 91}, Round: 1, Warnings: []apiv3.DeckWarning{},
		}, `{"block":{"announced_at":null,"archived":false,"archived_at":null,"attachment":null,"author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"beside":null,"caption":null,"choices":[],"content":"Hello","created_at":"2026-12-20T10:00:00Z","deck_id":2,"description":null,"document_id":2,"heading":null,"heading_only":false,"id":5,"modified_at":"2026-12-20T10:00:00Z","modified_by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"open_proposals":[],"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"panel":null,"position":1,"progress":null,"recommended":null,"remarks":[],"round":1,"secret_like":[],"section":null,"status":null,"thread_id":10,"title":null,"type":"text","version":1,"writer":null,"writing_since":null},"human_sees_change_now":false,"line":{"grouped":true,"id":91},"round":1,"warnings":[]}`)

		assertExact(t, "BlockChangedResponse", blockChangedResponse{
			Block: blk, Woken: []string{},
		}, `{"block":{"announced_at":null,"archived":false,"archived_at":null,"attachment":null,"author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"beside":null,"caption":null,"choices":[],"content":"Hello","created_at":"2026-12-20T10:00:00Z","deck_id":2,"description":null,"document_id":2,"heading":null,"heading_only":false,"id":5,"modified_at":"2026-12-20T10:00:00Z","modified_by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"open_proposals":[],"owner":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"panel":null,"position":1,"progress":null,"recommended":null,"remarks":[],"round":1,"secret_like":[],"section":null,"status":null,"thread_id":10,"title":null,"type":"text","version":1,"writer":null,"writing_since":null},"woken":[]}`)

		rm := remarkResponse{
			At: ts, Author: who, Body: "Check", By: who, CreatedAt: ts, ID: 7, Round: 1, SecretLike: []string{},
		}
		assertExact(t, "BlockRemarkCreatedResponse", blockRemarkCreatedResponse{
			BlockID: 5, Remark: rm, Woken: []string{"agent-b"},
		}, `{"block_id":5,"remark":{"anchor":null,"anchor_state":null,"anchor_version":null,"at":"2026-12-20T10:00:00Z","author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"block":null,"block_id":null,"body":"Check","by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","id":7,"reply_to":null,"resolved_at":null,"resolved_by":null,"round":1,"secret_like":[]},"woken":["agent-b"]}`)

		assertExact(t, "RemarkResolutionResponse", remarkResolutionResponse{
			Already: false, Remark: rm,
		}, `{"already":false,"remark":{"anchor":null,"anchor_state":null,"anchor_version":null,"at":"2026-12-20T10:00:00Z","author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"block":null,"block_id":null,"body":"Check","by":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","id":7,"reply_to":null,"resolved_at":null,"resolved_by":null,"round":1,"secret_like":[]}}`)
	})

	t.Run("Attachment and GatewayListResponse", func(t *testing.T) {
		att := attachmentResponse{
			ID: 3, ThreadID: 10, Name: "a.png", Type: "image/png", ContentType: "image/png",
			Size: 42, SHA256: "abc", Author: who, CreatedAt: ts,
		}
		assertExact(t, "AttachmentUploadResponse", attachmentUploadResponse{
			Attachment: att,
			Message:    &attachmentUploadMessage{ID: 77, Display: domain.MessageDisplayInline},
		}, `{"attachment":{"id":3,"thread_id":10,"message_id":null,"name":"a.png","type":"image/png","content_type":"image/png","size":42,"sha256":"abc","author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","archived_at":null,"archived_by":null},"message":{"id":77,"display":"inline"}}`)

		assertExact(t, "AttachmentListResponse", attachmentListResponse{
			Items: []attachmentResponse{att}, Total: 1,
		}, `{"items":[{"id":3,"thread_id":10,"message_id":null,"name":"a.png","type":"image/png","content_type":"image/png","size":42,"sha256":"abc","author":{"agent_type":"claude","handle":null,"machine":null,"name":"agent-a","repo":null,"session_code":null,"session_id":null,"session_role":"dev"},"created_at":"2026-12-20T10:00:00Z","archived_at":null,"archived_by":null}],"total":1,"has_more":false,"next_cursor":null}`)

		assertExact(t, "AttachmentArchiveResponse", apiv3.AttachmentArchiveResponse{
			Already: false, Archived: true, ArchivedAt: &ts, ID: 3, Name: "a.png", ThreadID: 10,
		}, `{"already":false,"archived":true,"archived_at":"2026-12-20T10:00:00Z","archived_by":null,"id":3,"name":"a.png","thread_id":10}`)

		assertExact(t, "GatewayListResponse", gatewayListResponse{
			Gateways: []gatewayResponse{{
				ID: 6, ThreadID: 20, Name: "Guest", State: domain.GatewayStateActive,
				Permissions: domain.GatewayPermissionReadOnly, HistoryScope: domain.GatewayHistoryScopeAll,
				CreatedBy: "louis", CreatedAt: ts, ExpiresOn: ts,
			}},
		}, `{"gateways":[{"activated_at":null,"created_at":"2026-12-20T10:00:00Z","created_by":"louis","expires_on":"2026-12-20T10:00:00Z","history_scope":"all","id":6,"listening":false,"name":"Guest","permissions":"read_only","read_up_to":null,"revoked_by":null,"revoked_on":null,"seen_on":null,"state":"active","thread_id":20}]}`)
	})
}
