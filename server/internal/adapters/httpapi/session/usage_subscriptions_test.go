package session

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func TestUsageSubscriptionsAccessControl(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	handler := NewHandler(Deps{
		Clock: ports.NewFakeClock(now),
		ComputeUsageSubscriptions: func(_ context.Context, userID int64, nowAt time.Time) (apiv3.UsageSubscriptionsResponse, error) {
			return apiv3.UsageSubscriptionsResponse{
				Now: nowAt.UTC().Format(time.RFC3339Nano),
				Subscriptions: []apiv3.UsageSubscriptionItem{
					{
						ID:          userID,
						Name:        "Alice Plan",
						Provider:    "anthropic",
						BillingTier: apiv3.BillingTierPaid,
						Availability: apiv3.UsageSubscriptionAvailability{
							Available: true,
							Reason:    domain.AvailabilityReady,
						},
						Windows: []apiv3.UsageSubscriptionWindow{},
						Credits: []apiv3.UsageSubscriptionCredit{},
					},
				},
			}, nil
		},
	})

	t.Run("unauthenticated_refused", func(t *testing.T) {
		rec := callRouterHandler(t, handler.handleUsageSubscriptions, domain.Actor{Kind: domain.ActorAnonymous}, "/api/v3/usage/subscriptions")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("gateway_refused", func(t *testing.T) {
		rec := callRouterHandler(t, handler.handleUsageSubscriptions, domain.Actor{Kind: domain.ActorGateway, GatewayID: 9, GatewayThreadID: 55}, "/api/v3/usage/subscriptions")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("guest_refused", func(t *testing.T) {
		rec := callRouterHandler(t, handler.handleUsageSubscriptions, domain.Actor{
			Kind:      domain.ActorSession,
			UserID:    7,
			SessionID: 88,
			AgentType: "guest",
		}, "/api/v3/usage/subscriptions")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("owner_agent_session_allowed", func(t *testing.T) {
		actor := domain.Actor{Kind: domain.ActorSession, UserID: 7, SessionID: 42, AgentType: "claude-code"}
		for idx := 0; idx < 10; idx++ {
			rec := callRouterHandler(t, handler.handleUsageSubscriptions, actor, "/api/v3/usage/subscriptions")
			if rec.Code != http.StatusOK {
				t.Fatalf("read %d status = %d, want 200: %s", idx, rec.Code, rec.Body.String())
			}
			var got apiv3.UsageSubscriptionsResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if len(got.Subscriptions) != 1 || got.Subscriptions[0].ID != 7 {
				t.Fatalf("unexpected subscriptions = %+v", got.Subscriptions)
			}
		}
	})
}
