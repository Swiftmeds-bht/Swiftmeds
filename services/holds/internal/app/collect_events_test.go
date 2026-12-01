package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Swiftmeds-bht/Swiftmeds/services/holds/internal/domain"
)

func TestCollectingPublishesHoldCollected(t *testing.T) {
	svc, _, ev, _ := sagaService(t)
	h := activeHold(t, svc)

	got, err := svc.CollectHold(context.Background(), h.ID, "ph-1", testCode)

	if err != nil || got.Status != domain.Collected {
		t.Fatalf("got (%+v, %v), want a COLLECTED hold", got, err)
	}
	if len(ev.collected) != 1 || ev.collected[0].ID != h.ID || ev.collected[0].Status != domain.Collected {
		t.Fatalf("hold.collected events = %+v, want one for %s", ev.collected, h.ID)
	}
}

// The medicine is already handed over when the event is sent, so a broken
// publisher must not turn a finished collection into an error.
func TestCollectSucceedsWhenHoldCollectedCannotBePublished(t *testing.T) {
	svc, _, ev, _ := sagaService(t)
	h := activeHold(t, svc)
	ev.errCollected = errors.New("rabbitmq is down")

	got, err := svc.CollectHold(context.Background(), h.ID, "ph-1", testCode)

	if err != nil || got.Status != domain.Collected {
		t.Fatalf("got (%+v, %v), want a COLLECTED hold and no error", got, err)
	}
	if mustGet(t, svc, h.ID).Status != domain.Collected {
		t.Error("the stored hold is not COLLECTED")
	}
}

func TestARefusedCollectPublishesNothing(t *testing.T) {
	svc, _, ev, _ := sagaService(t)
	h := activeHold(t, svc)

	if _, err := svc.CollectHold(context.Background(), h.ID, "ph-1", "ZZZ999"); !errors.Is(err, domain.ErrWrongPickupCode) {
		t.Fatalf("err = %v, want ErrWrongPickupCode", err)
	}
	if len(ev.collected) != 0 {
		t.Errorf("hold.collected events = %+v, want none", ev.collected)
	}
}
