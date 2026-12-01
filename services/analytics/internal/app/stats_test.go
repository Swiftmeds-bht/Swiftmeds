package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
)

var fixedNow = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

func statsService() (*Service, *repoStub) {
	r := &repoStub{}
	return NewService(r, registryStub{}, catalogStub{}, func() time.Time { return fixedNow }), r
}

func TestRecordHoldEventStoresTheEventAndFillsAMissingTime(t *testing.T) {
	s, r := statsService()
	err := s.RecordHoldEvent(context.Background(), domain.HoldEvent{
		EventID: "e-1", Kind: domain.HoldCollected, HoldID: "h-1", PharmacyID: "ph-1", ProductID: "med-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.holds) != 1 || r.holds[0].Kind != domain.HoldCollected || r.holds[0].PharmacyID != "ph-1" ||
		!r.holds[0].OccurredAt.Equal(fixedNow) {
		t.Fatalf("stored = %+v, want one HOLD_COLLECTED for ph-1 at the clock's time", r.holds)
	}
}

func TestRecordHoldEventRefusesIncompleteEvents(t *testing.T) {
	cases := []struct {
		name string
		e    domain.HoldEvent
		want error
	}{
		{"unknown kind", domain.HoldEvent{Kind: "HOLD_REJECTED", PharmacyID: "ph-1", ProductID: "med-1"}, domain.ErrUnknownHoldKind},
		{"no pharmacy", domain.HoldEvent{Kind: domain.HoldRequested, ProductID: "med-1"}, domain.ErrMissingPharmacy},
		{"no product", domain.HoldEvent{Kind: domain.HoldRequested, PharmacyID: "ph-1"}, domain.ErrMissingProduct},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, r := statsService()
			if err := s.RecordHoldEvent(context.Background(), c.e); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if len(r.holds) != 0 {
				t.Errorf("stored %+v, want nothing", r.holds)
			}
		})
	}
}

func TestRecordFeedbackValidatesTheRating(t *testing.T) {
	for _, rating := range []int{0, 1, 5} {
		s, r := statsService()
		if err := s.RecordFeedback(context.Background(), domain.FeedbackSubmitted{
			EventID: "e-1", PharmacyID: "ph-1", ProductID: "med-1", Rating: rating,
		}); err != nil {
			t.Fatalf("rating %d: %v", rating, err)
		}
		if len(r.feedback) != 1 || !r.feedback[0].OccurredAt.Equal(fixedNow) {
			t.Fatalf("rating %d: stored %+v", rating, r.feedback)
		}
	}
	for _, rating := range []int{-1, 6} {
		s, r := statsService()
		err := s.RecordFeedback(context.Background(), domain.FeedbackSubmitted{PharmacyID: "ph-1", ProductID: "med-1", Rating: rating})
		if !errors.Is(err, domain.ErrInvalidRating) || len(r.feedback) != 0 {
			t.Fatalf("rating %d: err = %v, stored %+v; want ErrInvalidRating and nothing stored", rating, err, r.feedback)
		}
	}
}

func TestRecordFeedbackNeedsAPharmacy(t *testing.T) {
	s, _ := statsService()
	err := s.RecordFeedback(context.Background(), domain.FeedbackSubmitted{ProductID: "med-1", Rating: 4})
	if !errors.Is(err, domain.ErrMissingPharmacy) {
		t.Fatalf("err = %v, want ErrMissingPharmacy", err)
	}
}

func TestGetPharmacyStatsTrimsThePharmacyAndReturnsTheCounts(t *testing.T) {
	s, r := statsService()
	r.stats = domain.PharmacyStats{HoldsRequested: 4, HoldsCollected: 2, AverageRating: 4.5}
	from, to := fixedNow.Add(-time.Hour), fixedNow

	got, err := s.GetPharmacyStats(context.Background(), domain.StatsQuery{PharmacyID: " ph-1 ", From: from, To: to})

	if err != nil {
		t.Fatal(err)
	}
	if got != r.stats {
		t.Errorf("stats = %+v, want %+v", got, r.stats)
	}
	if r.statsQuery.PharmacyID != "ph-1" || !r.statsQuery.From.Equal(from) || !r.statsQuery.To.Equal(to) {
		t.Errorf("query = %+v", r.statsQuery)
	}
}

func TestGetPharmacyStatsRefusesABadQuery(t *testing.T) {
	cases := []struct {
		name string
		q    domain.StatsQuery
		want error
	}{
		{"no pharmacy", domain.StatsQuery{PharmacyID: "  ", From: fixedNow.Add(-time.Hour), To: fixedNow}, domain.ErrMissingPharmacy},
		{"empty range", domain.StatsQuery{PharmacyID: "ph-1", From: fixedNow, To: fixedNow}, domain.ErrInvalidRange},
		{"backwards range", domain.StatsQuery{PharmacyID: "ph-1", From: fixedNow, To: fixedNow.Add(-time.Hour)}, domain.ErrInvalidRange},
		{"no start", domain.StatsQuery{PharmacyID: "ph-1", To: fixedNow}, domain.ErrInvalidRange},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, r := statsService()
			if _, err := s.GetPharmacyStats(context.Background(), c.q); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if r.statsQuery != (domain.StatsQuery{}) {
				t.Error("the repository was asked anyway")
			}
		})
	}
}

func TestRecordSearchFillsAMissingTime(t *testing.T) {
	s, r := statsService()
	if err := s.RecordSearch(context.Background(), domain.SearchRecorded{EventID: "e-1", ProductID: "med-1"}); err != nil {
		t.Fatal(err)
	}
	if !r.search.OccurredAt.Equal(fixedNow) {
		t.Errorf("occurred_at = %v, want %v", r.search.OccurredAt, fixedNow)
	}
}
