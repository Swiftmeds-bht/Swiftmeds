package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Swiftmeds-bht/Swiftmeds/pkg/messaging"
	eventsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/events/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/app"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
	amqp "github.com/rabbitmq/amqp091-go"
	"google.golang.org/protobuf/proto"
)

const Queue = "analytics.events"

const (
	SearchRecordedKey    = "search.recorded"
	StockUnavailableKey  = "stock.unavailable"
	HoldRequestedKey     = "hold.requested"
	HoldConfirmedKey     = "hold.confirmed"
	HoldCollectedKey     = "hold.collected"
	HoldExpiredKey       = "hold.expired"
	FeedbackSubmittedKey = "feedback.submitted"
)

// RoutingKeys are every event Analytics binds its queue to (events.proto).
var RoutingKeys = []string{
	SearchRecordedKey, StockUnavailableKey,
	HoldRequestedKey, HoldConfirmedKey, HoldCollectedKey, HoldExpiredKey,
	FeedbackSubmittedKey,
}

type channel interface {
	ExchangeDeclare(string, string, bool, bool, bool, bool, amqp.Table) error
	QueueDeclare(string, bool, bool, bool, bool, amqp.Table) (amqp.Queue, error)
	QueueBind(string, string, string, bool, amqp.Table) error
	Qos(int, int, bool) error
	ConsumeWithContext(context.Context, string, string, bool, bool, bool, bool, amqp.Table) (<-chan amqp.Delivery, error)
}

type Consumer struct{ inner *messaging.Consumer }

func NewConsumer(ch channel, deduper messaging.Deduper, svc *app.Service, log *slog.Logger) (*Consumer, error) {
	if svc == nil {
		return nil, errors.New("analytics service is nil")
	}
	if log == nil {
		log = slog.Default()
	}
	inner, err := messaging.NewConsumer(ch, messaging.ConsumerConfig{
		Queue: Queue, RoutingKeys: RoutingKeys,
		Prefetch: 10, MaxAttempts: 3, RetryDelay: time.Second,
	}, deduper, func(ctx context.Context, d amqp.Delivery) error {
		if err := Handle(ctx, svc, d); err != nil {
			return err
		}
		log.InfoContext(ctx, "analytics event recorded", "routing_key", d.RoutingKey)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("create analytics consumer: %w", err)
	}
	return &Consumer{inner: inner}, nil
}

func (c *Consumer) Start(ctx context.Context) error { return c.inner.Start(ctx) }

// Handle decodes one delivery and records it. It is the consumer's handler
// without the RabbitMQ plumbing, so tests can call it directly.
func Handle(ctx context.Context, svc *app.Service, d amqp.Delivery) error {
	if d.ContentType != messaging.ProtobufType {
		return fmt.Errorf("unexpected content type %q", d.ContentType)
	}
	var err error
	switch d.RoutingKey {
	case SearchRecordedKey:
		ev := &eventsv1.SearchRecorded{}
		if err = proto.Unmarshal(d.Body, ev); err == nil {
			err = svc.RecordSearch(ctx, domain.SearchRecorded{
				EventID: ev.GetMetadata().GetEventId(), SearchID: ev.GetSearchId(),
				ProductID: ev.GetProductId(), ProductName: ev.GetProductName(),
				Dzongkhag: ev.GetDzongkhag(), OccurredAt: occurredAt(ev.GetMetadata()), HasStock: ev.GetHasStock(),
			})
		}
	case StockUnavailableKey:
		ev := &eventsv1.StockUnavailable{}
		if err = proto.Unmarshal(d.Body, ev); err == nil {
			err = svc.RecordStockUnavailable(ctx, domain.StockUnavailable{
				EventID: ev.GetMetadata().GetEventId(), PharmacyID: ev.GetPharmacyId(),
				ProductID: ev.GetProductId(), OccurredAt: occurredAt(ev.GetMetadata()),
			})
		}
	case HoldRequestedKey:
		ev := &eventsv1.HoldRequested{}
		if err = proto.Unmarshal(d.Body, ev); err == nil {
			err = recordHold(ctx, svc, domain.HoldRequested, ev.GetMetadata(), ev.GetHoldId(), ev.GetPharmacyId(), ev.GetProductId())
		}
	case HoldConfirmedKey:
		ev := &eventsv1.HoldConfirmed{}
		if err = proto.Unmarshal(d.Body, ev); err == nil {
			err = recordHold(ctx, svc, domain.HoldConfirmed, ev.GetMetadata(), ev.GetHoldId(), ev.GetPharmacyId(), ev.GetProductId())
		}
	case HoldCollectedKey:
		ev := &eventsv1.HoldCollected{}
		if err = proto.Unmarshal(d.Body, ev); err == nil {
			err = recordHold(ctx, svc, domain.HoldCollected, ev.GetMetadata(), ev.GetHoldId(), ev.GetPharmacyId(), ev.GetProductId())
		}
	case HoldExpiredKey:
		ev := &eventsv1.HoldExpired{}
		if err = proto.Unmarshal(d.Body, ev); err == nil {
			err = recordHold(ctx, svc, domain.HoldExpired, ev.GetMetadata(), ev.GetHoldId(), ev.GetPharmacyId(), ev.GetProductId())
		}
	case FeedbackSubmittedKey:
		ev := &eventsv1.FeedbackSubmitted{}
		if err = proto.Unmarshal(d.Body, ev); err == nil {
			err = svc.RecordFeedback(ctx, domain.FeedbackSubmitted{
				EventID: ev.GetMetadata().GetEventId(), HoldID: ev.GetHoldId(),
				PharmacyID: ev.GetPharmacyId(), ProductID: ev.GetProductId(),
				WasInStock: ev.GetWasInStock(), Rating: int(ev.GetRating()),
				OccurredAt: occurredAt(ev.GetMetadata()),
			})
		}
	default:
		return fmt.Errorf("unexpected routing key %q", d.RoutingKey)
	}
	if err != nil {
		return fmt.Errorf("handle %s: %w", d.RoutingKey, err)
	}
	return nil
}

func recordHold(ctx context.Context, svc *app.Service, kind domain.HoldKind, md *eventsv1.EventMetadata, holdID, pharmacyID, productID string) error {
	return svc.RecordHoldEvent(ctx, domain.HoldEvent{
		EventID: md.GetEventId(), Kind: kind, HoldID: holdID,
		PharmacyID: pharmacyID, ProductID: productID, OccurredAt: occurredAt(md),
	})
}

// occurredAt is the event's own time, or zero (the service then uses its clock).
func occurredAt(md *eventsv1.EventMetadata) time.Time {
	if ts := md.GetOccurredAt(); ts != nil {
		return ts.AsTime()
	}
	return time.Time{}
}
