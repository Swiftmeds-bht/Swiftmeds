package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/ports"
)

const DefaultLimit = 10

type Service struct {
	repo     ports.Repository
	registry ports.PharmacyRegistry
	catalog  ports.Catalog
	now      ports.Clock
}

func NewService(repo ports.Repository, registry ports.PharmacyRegistry, catalog ports.Catalog, now ports.Clock) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{repo: repo, registry: registry, catalog: catalog, now: now}
}

func (s *Service) RecordSearch(ctx context.Context, e domain.SearchRecorded) error {
	if e.ProductID == "" {
		return domain.ErrMissingProduct
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = s.now()
	}
	return s.repo.StoreSearchRecorded(ctx, e)
}

func (s *Service) RecordStockUnavailable(ctx context.Context, e domain.StockUnavailable) error {
	if e.ProductID == "" {
		return domain.ErrMissingProduct
	}
	if s.registry == nil || s.catalog == nil {
		return fmt.Errorf("lookup clients are unavailable")
	}
	dzongkhag, err := s.registry.GetPharmacy(ctx, e.PharmacyID)
	if err != nil {
		return fmt.Errorf("get pharmacy: %w", err)
	}
	productName, err := s.catalog.GetProduct(ctx, e.ProductID)
	if err != nil {
		return fmt.Errorf("get product: %w", err)
	}
	e.Dzongkhag = strings.TrimSpace(dzongkhag)
	e.ProductName = productName
	if e.OccurredAt.IsZero() {
		e.OccurredAt = s.now()
	}
	return s.repo.StoreStockUnavailable(ctx, e)
}

// RecordHoldEvent stores one hold lifecycle event for the pharmacy's stats.
func (s *Service) RecordHoldEvent(ctx context.Context, e domain.HoldEvent) error {
	if !e.Kind.Valid() {
		return domain.ErrUnknownHoldKind
	}
	if e.PharmacyID == "" {
		return domain.ErrMissingPharmacy
	}
	if e.ProductID == "" {
		return domain.ErrMissingProduct
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = s.now()
	}
	return s.repo.StoreHoldEvent(ctx, e)
}

// RecordFeedback stores one feedback.submitted event for the pharmacy's stats.
func (s *Service) RecordFeedback(ctx context.Context, e domain.FeedbackSubmitted) error {
	if e.PharmacyID == "" {
		return domain.ErrMissingPharmacy
	}
	if e.ProductID == "" {
		return domain.ErrMissingProduct
	}
	if e.Rating < 0 || e.Rating > domain.MaxRating {
		return domain.ErrInvalidRating
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = s.now()
	}
	return s.repo.StoreFeedbackSubmitted(ctx, e)
}

// GetPharmacyStats counts one pharmacy's hold and feedback events in [From, To).
func (s *Service) GetPharmacyStats(ctx context.Context, q domain.StatsQuery) (domain.PharmacyStats, error) {
	q.PharmacyID = strings.TrimSpace(q.PharmacyID)
	if err := q.Validate(); err != nil {
		return domain.PharmacyStats{}, err
	}
	return s.repo.PharmacyStats(ctx, q)
}

func (s *Service) GetUnmetDemand(ctx context.Context, q domain.DemandQuery) ([]domain.DemandItem, error) {
	if q.Limit <= 0 {
		q.Limit = DefaultLimit
	}
	q.Dzongkhag = strings.TrimSpace(q.Dzongkhag)
	if err := q.Validate(); err != nil {
		return nil, err
	}
	return s.repo.UnmetDemand(ctx, q)
}
