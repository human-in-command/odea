package content

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type documentedProperty struct {
	Type      string               `yaml:"type"`
	AnyOf     []documentedProperty `yaml:"anyOf"`
	Items     *documentedProperty  `yaml:"items"`
	Enum      []string             `yaml:"enum"`
	Default   any                  `yaml:"default"`
	MinLength int                  `yaml:"minLength"`
	MaxLength int                  `yaml:"maxLength"`
	MaxItems  int                  `yaml:"maxItems"`
}

type documentedBody struct {
	Properties map[string]documentedProperty `yaml:"properties"`
	Required   []string                      `yaml:"required"`
}

func loadDocumentedBody(t *testing.T, path string) documentedBody {
	t.Helper()
	raw, err := os.ReadFile("../../../../api/openapi.v3.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]struct {
			Post struct {
				RequestBody struct {
					Content map[string]struct {
						Schema struct {
							Ref string `yaml:"$ref"`
						} `yaml:"schema"`
					} `yaml:"content"`
				} `yaml:"requestBody"`
			} `yaml:"post"`
		} `yaml:"paths"`
		Components struct {
			Schemas map[string]yaml.Node `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	ref := doc.Paths[path].Post.RequestBody.Content["application/json"].Schema.Ref
	node, ok := doc.Components.Schemas[strings.TrimPrefix(ref, "#/components/schemas/")]
	if !ok {
		t.Fatalf("POST %s: no request body is described", path)
	}
	var body documentedBody
	if err := node.Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

// sample builds the largest value the property declares. An enumeration yields
// its first value that is not the default.
func (p documentedProperty) sample() any {
	if len(p.AnyOf) > 0 {
		return p.AnyOf[0].sample()
	}
	switch p.Type {
	case "string":
		for _, v := range p.Enum {
			if v != p.Default {
				return v
			}
		}
		return strings.Repeat("a", p.MaxLength)
	case "integer":
		return 2
	case "boolean":
		return p.Default != true
	case "array":
		return slices.Repeat([]any{p.Items.sample()}, p.MaxItems)
	}
	return nil
}

func (b documentedBody) full() map[string]any {
	out := map[string]any{}
	for name, p := range b.Properties {
		out[name] = p.sample()
	}
	return out
}

type requestStubTx struct{ ports.TxManager }

func (requestStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type requestStubStore struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.ThreadMessageRepository
	contentports.GatewayMessageRepository
	contentports.GatewayRuntimeRepository
	contentports.GatewayManageRepository

	content     string
	replyTo     *int64
	summary     string
	options     []string
	recommended *int
	created     domain.GatewayRecord
}

func (s *requestStubStore) GetThreadSummary(context.Context, int64) (domain.ThreadSummary, error) {
	last := int64(9)
	return domain.ThreadSummary{ID: 7, State: "open", LastMessageID: &last}, nil
}

func (s *requestStubStore) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (s *requestStubStore) GetGatewayByID(context.Context, int64) (domain.GatewayRecord, error) {
	return domain.GatewayRecord{
		ID: 1, ThreadID: 7, Permissions: domain.GatewayPermissionReadWrite,
		ExpiresAt: requestTestNow.Add(time.Hour),
	}, nil
}

func (s *requestStubStore) TouchGateway(context.Context, int64, time.Time) error { return nil }

func (r *requestStubStore) GatewayFileInReadableMessage(context.Context, int64, int64, *int64) (bool, error) {
	return false, nil
}

func (r *requestStubStore) ListGatewayFileDeckIDs(context.Context, int64, int64) ([]int64, error) {
	return nil, nil
}

func (s *requestStubStore) GatewayReplyTargetReadable(context.Context, int64, int64, *int64) (bool, error) {
	return true, nil
}

func (s *requestStubStore) AppendThreadMessageWithReply(
	_ context.Context, _ domain.ThreadSummary, _ string, _, _, _, _ *int64,
	content string, replyTo, _ *int64, _ *string, _ json.RawMessage, _ time.Time,
) (int64, error) {
	s.content, s.replyTo = content, replyTo
	return 501, nil
}

func (s *requestStubStore) ResolveThreadHumanAgentIDs(context.Context, domain.ThreadSummary, time.Time) ([]int64, error) {
	return []int64{3}, nil
}

func (s *requestStubStore) AppendThreadRequest(
	_ context.Context, _ domain.ThreadSummary, _ int64, content, summary string,
	options []byte, recommended *int, _ []int64, _ time.Time,
) (int64, error) {
	s.content, s.summary, s.recommended = content, summary, recommended
	if options == nil {
		return 502, nil
	}
	return 502, json.Unmarshal(options, &s.options)
}

func (s *requestStubStore) EnsureGuestAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 4, nil
}

func (s *requestStubStore) AddThreadParticipant(context.Context, int64, int64, *int64, string, time.Time) error {
	return nil
}

func (s *requestStubStore) CreateGateway(_ context.Context, gw domain.GatewayRecord, _ time.Time) (domain.GatewayRecord, error) {
	s.created = gw
	return gw, nil
}

var requestTestNow = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func postDocumented(
	t *testing.T, actor domain.Actor, body map[string]any,
	route func(*Handler) http.HandlerFunc,
) *requestStubStore {
	t.Helper()
	store := &requestStubStore{}
	clk := ports.NewFakeClock(requestTestNow)
	svc := contentapp.NewService(requestStubTx{}, contentapp.Stores{
		Threads:         store,
		ThreadAgents:    store,
		ThreadMessages:  store,
		GatewayMessages: store,
		GatewayRuntime:  store,
		GatewayManage:   store,
	}, nil, clk, domain.SecretKeyRing{})
	h := &Handler{deps: Deps{
		Content:                    svc,
		Clock:                      clk,
		PublishThreadMessageWakeup: func(context.Context, int64, int64, string) {},
	}}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "https://odea.example/", strings.NewReader(string(raw)))
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	req.SetPathValue("thread_id", "7")
	rec := httptest.NewRecorder()
	route(h)(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	return store
}

var requestGuest = domain.Actor{Kind: domain.ActorGateway, GatewayID: 1}

func TestDocumentedGatewayMessageBody(t *testing.T) {
	t.Parallel()
	body := loadDocumentedBody(t, "/api/v3/gateway/messages").full()
	got := postDocumented(t, requestGuest, body, func(h *Handler) http.HandlerFunc {
		return h.handlePostGatewayMessage
	})
	if got.replyTo == nil || *got.replyTo != 2 {
		t.Fatalf("reply link = %v, want 2 (body properties: %v)", got.replyTo, body)
	}
}

func TestDocumentedGatewayCreateBody(t *testing.T) {
	t.Parallel()
	doc := loadDocumentedBody(t, "/api/v3/threads/{thread_id}/gateways")
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 5}
	create := func(h *Handler) http.HandlerFunc { return h.handleCreateGateway }

	full := doc.full()
	got := postDocumented(t, operator, full, create).created
	if got.Permissions != full["permissions"] || got.IncludeHistory != full["history"] ||
		got.Name != full["name"] || got.ExpiresAt.Sub(requestTestNow) != 2*time.Hour {
		t.Fatalf("created = %+v from %v", got, full)
	}

	name := strings.Repeat("a", doc.Properties["name"].MinLength)
	got = postDocumented(t, operator, map[string]any{"name": name}, create).created
	hours := int(got.ExpiresAt.Sub(requestTestNow) / time.Hour)
	if got.Permissions != doc.Properties["permissions"].Default ||
		got.IncludeHistory != doc.Properties["history"].Default ||
		hours != doc.Properties["duration_h"].Default {
		t.Fatalf("created = %+v, want the documented defaults", got)
	}
}

func TestDocumentedGatewayAskBody(t *testing.T) {
	t.Parallel()
	doc := loadDocumentedBody(t, "/api/v3/gateway/ask")
	body := doc.full()
	got := postDocumented(t, requestGuest, body, func(h *Handler) http.HandlerFunc {
		return h.handlePostGatewayAsk
	})
	if got.content != body["content"] || got.summary != body["summary"] ||
		len(got.options) != doc.Properties["options"].MaxItems ||
		got.recommended == nil || *got.recommended != 2 {
		t.Fatalf("stored summary=%q options=%d recommended=%v", got.summary, len(got.options), got.recommended)
	}
}
