package grpc

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	analyticsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/analytics/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/app"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/ports"
)

type statsRepo struct {
	ports.Repository
	query domain.StatsQuery
	stats domain.PharmacyStats
}

func (r *statsRepo) PharmacyStats(_ context.Context, q domain.StatsQuery) (domain.PharmacyStats, error) {
	r.query = q
	return r.stats, nil
}

var (
	from = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to   = time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)
)

func TestGetPharmacyStatsReturnsEveryCount(t *testing.T) {
	repo := &statsRepo{stats: domain.PharmacyStats{
		HoldsRequested: 10, HoldsConfirmed: 8, HoldsUnavailable: 2, HoldsCollected: 6, HoldsExpired: 1,
		FeedbackCount: 5, FeedbackInStockCount: 4, AverageRating: 4.2,
	}}
	h := NewHandler(app.NewService(repo, nil, nil, nil))

	got, err := h.GetPharmacyStats(context.Background(), &analyticsv1.GetPharmacyStatsRequest{
		PharmacyId: "ph-1",
		Range:      &analyticsv1.TimeRange{From: timestamppb.New(from), To: timestamppb.New(to)},
	})

	if err != nil {
		t.Fatal(err)
	}
	if got.GetHoldsRequested() != 10 || got.GetHoldsConfirmed() != 8 || got.GetHoldsUnavailable() != 2 ||
		got.GetHoldsCollected() != 6 || got.GetHoldsExpired() != 1 || got.GetFeedbackCount() != 5 ||
		got.GetFeedbackInStockCount() != 4 || got.GetAverageRating() != 4.2 {
		t.Errorf("response = %v", got)
	}
	if repo.query.PharmacyID != "ph-1" || !repo.query.From.Equal(from) || !repo.query.To.Equal(to) {
		t.Errorf("query = %+v", repo.query)
	}
}

func TestGetPharmacyStatsRefusesABadRequest(t *testing.T) {
	h := NewHandler(app.NewService(&statsRepo{}, nil, nil, nil))
	cases := map[string]*analyticsv1.GetPharmacyStatsRequest{
		"no range":    {PharmacyId: "ph-1"},
		"no end":      {PharmacyId: "ph-1", Range: &analyticsv1.TimeRange{From: timestamppb.New(from)}},
		"backwards":   {PharmacyId: "ph-1", Range: &analyticsv1.TimeRange{From: timestamppb.New(to), To: timestamppb.New(from)}},
		"no pharmacy": {Range: &analyticsv1.TimeRange{From: timestamppb.New(from), To: timestamppb.New(to)}},
	}
	for name, req := range cases {
		if _, err := h.GetPharmacyStats(context.Background(), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: code = %v, want InvalidArgument", name, status.Code(err))
		}
	}
}
