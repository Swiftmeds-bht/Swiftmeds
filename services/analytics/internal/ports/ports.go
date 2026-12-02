package ports

import (
	"context"
	"time"

	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
)

// Repository stores events (once per event ID) and answers the reports.
type Repository interface {
	StoreSearchRecorded(context.Context, domain.SearchRecorded) error
	StoreStockUnavailable(context.Context, domain.StockUnavailable) error
	StoreHoldEvent(context.Context, domain.HoldEvent) error
	StoreFeedbackSubmitted(context.Context, domain.FeedbackSubmitted) error
	UnmetDemand(context.Context, domain.DemandQuery) ([]domain.DemandItem, error)
	PharmacyStats(context.Context, domain.StatsQuery) (domain.PharmacyStats, error)
}

type PharmacyRegistry interface {
	GetPharmacy(context.Context, string) (string, error)
}

type Catalog interface {
	GetProduct(context.Context, string) (string, error)
}

type Clock func() time.Time
