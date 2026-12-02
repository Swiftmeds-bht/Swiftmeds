//go:build integration

package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/Swiftmeds-bht/Swiftmeds/pkg/migrate"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/migrations"
)

// Run against a throwaway database (the tests empty analytics_events):
//
//	ANALYTICS_TEST_DATABASE_URL=postgres://swiftmed:change-me@localhost:5432/analytics_test?sslmode=disable \
//	  go test -tags integration ./internal/adapters/postgres/
func openTestRepo(t *testing.T) *Repository {
	t.Helper()
	url := os.Getenv("ANALYTICS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ANALYTICS_TEST_DATABASE_URL to run the Postgres repository tests")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := migrate.Up(ctx, sqlDB, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE analytics_events`); err != nil {
		t.Fatal(err)
	}
	return NewRepository(pool)
}

var base = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

func hold(id string, kind domain.HoldKind, pharmacy string, at time.Time) domain.HoldEvent {
	return domain.HoldEvent{EventID: id, Kind: kind, HoldID: "h-" + id, PharmacyID: pharmacy, ProductID: "med-1", OccurredAt: at}
}

func TestPharmacyStatsCountsOnlyThePharmacyAndTheRange(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	in := base.Add(time.Hour)
	for _, e := range []domain.HoldEvent{
		hold("1", domain.HoldRequested, "ph-1", in),
		hold("2", domain.HoldRequested, "ph-1", in),
		hold("3", domain.HoldRequested, "ph-1", in),
		hold("4", domain.HoldConfirmed, "ph-1", in),
		hold("5", domain.HoldConfirmed, "ph-1", in),
		hold("6", domain.HoldCollected, "ph-1", in),
		hold("7", domain.HoldExpired, "ph-1", in),
		hold("8", domain.HoldRequested, "ph-2", in),                      // another pharmacy
		hold("9", domain.HoldRequested, "ph-1", base.Add(-time.Second)),  // before the range
		hold("10", domain.HoldRequested, "ph-1", base.Add(24*time.Hour)), // at the exclusive end
	} {
		if err := r.StoreHoldEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	// A redelivered event (same ID) is stored once.
	if err := r.StoreHoldEvent(ctx, hold("1", domain.HoldRequested, "ph-1", in)); err != nil {
		t.Fatal(err)
	}
	for _, f := range []domain.FeedbackSubmitted{
		{EventID: "f1", PharmacyID: "ph-1", ProductID: "med-1", WasInStock: true, Rating: 5, OccurredAt: in},
		{EventID: "f2", PharmacyID: "ph-1", ProductID: "med-1", WasInStock: true, Rating: 4, OccurredAt: in},
		{EventID: "f3", PharmacyID: "ph-1", ProductID: "med-1", WasInStock: false, Rating: 0, OccurredAt: in}, // no rating
	} {
		if err := r.StoreFeedbackSubmitted(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.StoreStockUnavailable(ctx, domain.StockUnavailable{
		EventID: "s1", PharmacyID: "ph-1", ProductID: "med-1", ProductName: "Paracetamol", Dzongkhag: "Paro", OccurredAt: in,
	}); err != nil {
		t.Fatal(err)
	}

	got, err := r.PharmacyStats(ctx, domain.StatsQuery{PharmacyID: "ph-1", From: base, To: base.Add(24 * time.Hour)})

	if err != nil {
		t.Fatal(err)
	}
	want := domain.PharmacyStats{
		HoldsRequested: 3, HoldsConfirmed: 2, HoldsUnavailable: 1, HoldsCollected: 1, HoldsExpired: 1,
		FeedbackCount: 3, FeedbackInStockCount: 2, AverageRating: 4.5,
	}
	if got != want {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
}

func TestPharmacyStatsOfAQuietPharmacyAreZero(t *testing.T) {
	r := openTestRepo(t)
	got, err := r.PharmacyStats(context.Background(), domain.StatsQuery{PharmacyID: "ph-1", From: base, To: base.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if got != (domain.PharmacyStats{}) {
		t.Errorf("stats = %+v, want all zero", got)
	}
}

// Hold and feedback rows have a product but no search: they must not show up
// in the unmet-demand report as zero rows.
func TestUnmetDemandIgnoresHoldAndFeedbackEvents(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	in := base.Add(time.Hour)
	if err := r.StoreSearchRecorded(ctx, domain.SearchRecorded{
		EventID: "s1", SearchID: "q1", ProductID: "med-1", ProductName: "Paracetamol", Dzongkhag: "Paro", OccurredAt: in,
	}); err != nil {
		t.Fatal(err)
	}
	other := hold("1", domain.HoldRequested, "ph-1", in)
	other.ProductID = "med-2"
	if err := r.StoreHoldEvent(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := r.StoreFeedbackSubmitted(ctx, domain.FeedbackSubmitted{
		EventID: "f1", PharmacyID: "ph-1", ProductID: "med-3", Rating: 3, OccurredAt: in,
	}); err != nil {
		t.Fatal(err)
	}

	items, err := r.UnmetDemand(ctx, domain.DemandQuery{From: base, To: base.Add(time.Hour * 2), Limit: 10})

	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ProductID != "med-1" || items[0].SearchCount != 1 || items[0].UnmetCount != 1 {
		t.Errorf("items = %+v, want only med-1 with one unmet search", items)
	}
}
