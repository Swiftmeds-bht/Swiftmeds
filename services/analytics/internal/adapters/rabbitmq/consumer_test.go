package rabbitmq

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Swiftmeds-bht/Swiftmeds/pkg/messaging"
	eventsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/events/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/app"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
	amqp "github.com/rabbitmq/amqp091-go"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var at = time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)

type recordingRepo struct {
	holds    []domain.HoldEvent
	feedback []domain.FeedbackSubmitted
	searches []domain.SearchRecorded
}

func (r *recordingRepo) StoreSearchRecorded(_ context.Context, e domain.SearchRecorded) error {
	r.searches = append(r.searches, e)
	return nil
}
func (r *recordingRepo) StoreStockUnavailable(context.Context, domain.StockUnavailable) error {
	return nil
}
func (r *recordingRepo) StoreHoldEvent(_ context.Context, e domain.HoldEvent) error {
	r.holds = append(r.holds, e)
	return nil
}
func (r *recordingRepo) StoreFeedbackSubmitted(_ context.Context, e domain.FeedbackSubmitted) error {
	r.feedback = append(r.feedback, e)
	return nil
}
func (r *recordingRepo) UnmetDemand(context.Context, domain.DemandQuery) ([]domain.DemandItem, error) {
	return nil, nil
}
func (r *recordingRepo) PharmacyStats(context.Context, domain.StatsQuery) (domain.PharmacyStats, error) {
	return domain.PharmacyStats{}, nil
}

func newService() (*app.Service, *recordingRepo) {
	r := &recordingRepo{}
	return app.NewService(r, nil, nil, func() time.Time { return at.Add(time.Hour) }), r
}

func delivery(t *testing.T, key string, msg proto.Message) amqp.Delivery {
	t.Helper()
	body, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	return amqp.Delivery{RoutingKey: key, ContentType: messaging.ProtobufType, Body: body}
}

func md(id string) *eventsv1.EventMetadata {
	return &eventsv1.EventMetadata{EventId: id, OccurredAt: timestamppb.New(at)}
}

// Every event events.proto lists Analytics as a consumer of must be bound.
func TestQueueIsBoundToEveryEventAnalyticsCounts(t *testing.T) {
	for _, key := range []string{
		"search.recorded", "stock.unavailable", "hold.requested", "hold.confirmed",
		"hold.collected", "hold.expired", "feedback.submitted",
	} {
		if !slices.Contains(RoutingKeys, key) {
			t.Errorf("routing keys %v do not include %s", RoutingKeys, key)
		}
	}
}

func TestHoldEventsAreRecordedWithTheirKind(t *testing.T) {
	cases := []struct {
		key  string
		msg  proto.Message
		want domain.HoldKind
	}{
		{HoldRequestedKey, &eventsv1.HoldRequested{Metadata: md("e-1"), HoldId: "h-1", UserId: "u-1", PharmacyId: "ph-1", ProductId: "med-1"}, domain.HoldRequested},
		{HoldConfirmedKey, &eventsv1.HoldConfirmed{Metadata: md("e-1"), HoldId: "h-1", UserId: "u-1", PharmacyId: "ph-1", ProductId: "med-1", PickupCode: "ABC234"}, domain.HoldConfirmed},
		{HoldCollectedKey, &eventsv1.HoldCollected{Metadata: md("e-1"), HoldId: "h-1", PharmacyId: "ph-1", ProductId: "med-1"}, domain.HoldCollected},
		{HoldExpiredKey, &eventsv1.HoldExpired{Metadata: md("e-1"), HoldId: "h-1", UserId: "u-1", PharmacyId: "ph-1", ProductId: "med-1"}, domain.HoldExpired},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			svc, repo := newService()
			if err := Handle(context.Background(), svc, delivery(t, c.key, c.msg)); err != nil {
				t.Fatal(err)
			}
			want := domain.HoldEvent{EventID: "e-1", Kind: c.want, HoldID: "h-1", PharmacyID: "ph-1", ProductID: "med-1", OccurredAt: at}
			if len(repo.holds) != 1 || repo.holds[0] != want {
				t.Fatalf("stored %+v, want %+v", repo.holds, want)
			}
		})
	}
}

func TestFeedbackSubmittedIsRecorded(t *testing.T) {
	svc, repo := newService()
	msg := &eventsv1.FeedbackSubmitted{
		Metadata: md("e-9"), FeedbackId: "f-1", HoldId: "h-1", PharmacyId: "ph-1", ProductId: "med-1",
		WasInStock: true, Rating: 4,
	}
	if err := Handle(context.Background(), svc, delivery(t, FeedbackSubmittedKey, msg)); err != nil {
		t.Fatal(err)
	}
	want := domain.FeedbackSubmitted{EventID: "e-9", HoldID: "h-1", PharmacyID: "ph-1", ProductID: "med-1", WasInStock: true, Rating: 4, OccurredAt: at}
	if len(repo.feedback) != 1 || repo.feedback[0] != want {
		t.Fatalf("stored %+v, want %+v", repo.feedback, want)
	}
}

func TestAnEventWithoutATimeGetsTheServiceClock(t *testing.T) {
	svc, repo := newService()
	msg := &eventsv1.SearchRecorded{Metadata: &eventsv1.EventMetadata{EventId: "e-1"}, ProductId: "med-1"}
	if err := Handle(context.Background(), svc, delivery(t, SearchRecordedKey, msg)); err != nil {
		t.Fatal(err)
	}
	if len(repo.searches) != 1 || !repo.searches[0].OccurredAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("stored %+v, want the clock's time", repo.searches)
	}
}

func TestBadDeliveriesAreRefused(t *testing.T) {
	svc, repo := newService()
	cases := map[string]amqp.Delivery{
		"unknown key":    {RoutingKey: "hold.rejected", ContentType: messaging.ProtobufType},
		"wrong content":  {RoutingKey: HoldCollectedKey, ContentType: "application/json"},
		"garbage body":   {RoutingKey: HoldCollectedKey, ContentType: messaging.ProtobufType, Body: []byte{0xff, 0xff, 0xff}},
		"no pharmacy id": delivery(t, HoldCollectedKey, &eventsv1.HoldCollected{Metadata: md("e-1"), HoldId: "h-1", ProductId: "med-1"}),
		"bad rating":     delivery(t, FeedbackSubmittedKey, &eventsv1.FeedbackSubmitted{Metadata: md("e-2"), PharmacyId: "ph-1", ProductId: "med-1", Rating: 9}),
	}
	for name, d := range cases {
		if err := Handle(context.Background(), svc, d); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(repo.holds)+len(repo.feedback) != 0 {
		t.Errorf("stored holds %+v, feedback %+v; want nothing", repo.holds, repo.feedback)
	}
}
