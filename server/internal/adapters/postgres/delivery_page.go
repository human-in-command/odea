package postgres

import (
	"context"

	"odea/server/internal/domain"
)

const deliveryPageWithHeldMessages = 200

type deliveryRange struct {
	afterMsgID int64
	afterBCID  int64
	limit      int
}

type deliveryPage struct {
	messages    []domain.DeliveryItem
	systemMeta  map[int64]deliverySystemMeta
	breadcrumbs []domain.DeliveryItem
	limit       int
}

func (page deliveryPage) merged() []domain.DeliveryItem {
	return domain.MergeDeliveryStreams(page.messages, page.breadcrumbs, page.limit)
}

func (r *OrchestrationRepo) readDeliveryPage(ctx context.Context, querier Querier, state domain.DeliverySessionState, span deliveryRange) (deliveryPage, error) {
	calls, err := r.readQuietCalls(ctx, querier, state)
	if err != nil {
		return deliveryPage{}, err
	}
	page, err := r.selectDeliveryPage(ctx, querier, state, span, calls)
	if err != nil {
		return deliveryPage{}, err
	}
	if len(domain.WithoutLoneQuietItems(page.merged())) == 0 {
		return deliveryPage{}, nil
	}
	if !calls.holdOthers {
		return page, nil
	}
	span.limit = deliveryPageWithHeldMessages
	return r.selectDeliveryPage(ctx, querier, state, span, quietCalls{})
}

func (r *OrchestrationRepo) selectDeliveryPage(ctx context.Context, querier Querier, state domain.DeliverySessionState, span deliveryRange, calls quietCalls) (deliveryPage, error) {
	var (
		messages   []domain.DeliveryItem
		systemMeta map[int64]deliverySystemMeta
	)
	if !state.HandedOver {
		var err error
		messages, systemMeta, err = r.fetchUndeliveredMessages(ctx, querier, state, span.afterMsgID, span.limit, calls)
		if err != nil {
			return deliveryPage{}, err
		}
		announcements, err := r.fetchAnnouncementItems(ctx, querier, state, span.afterMsgID, span.limit)
		if err != nil {
			return deliveryPage{}, err
		}
		messages = domain.WithAnnouncements(messages, announcements, span.limit)
		if err := quietFeedbackForOthers(ctx, querier, state, messages, systemMeta); err != nil {
			return deliveryPage{}, err
		}
	}
	breadcrumbs, err := r.fetchUndeliveredBreadcrumbs(ctx, querier, state, span.afterBCID, span.limit)
	if err != nil {
		return deliveryPage{}, err
	}
	return deliveryPage{messages: messages, systemMeta: systemMeta, breadcrumbs: breadcrumbs, limit: span.limit}, nil
}
