package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	analyticsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/analytics/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/app"
	"github.com/Swiftmeds-bht/Swiftmeds/services/analytics/internal/domain"
)

type Handler struct {
	analyticsv1.UnimplementedAnalyticsServiceServer
	svc *app.Service
}

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) GetUnmetDemand(ctx context.Context, req *analyticsv1.GetUnmetDemandRequest) (*analyticsv1.GetUnmetDemandResponse, error) {
	tr := req.GetRange()
	if tr == nil || tr.GetFrom() == nil || tr.GetTo() == nil {
		return nil, status.Error(codes.InvalidArgument, domain.ErrInvalidRange.Error())
	}
	items, err := h.svc.GetUnmetDemand(ctx, domain.DemandQuery{
		From: tr.GetFrom().AsTime(), To: tr.GetTo().AsTime(),
		Dzongkhag: req.GetDzongkhag(), Limit: int(req.GetLimit()),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*analyticsv1.UnmetDemandItem, 0, len(items))
	for _, item := range items {
		out = append(out, &analyticsv1.UnmetDemandItem{
			ProductId: item.ProductID, ProductName: item.ProductName,
			SearchCount: item.SearchCount, UnmetCount: item.UnmetCount,
		})
	}
	return &analyticsv1.GetUnmetDemandResponse{Items: out}, nil
}

func (h *Handler) GetPharmacyStats(ctx context.Context, req *analyticsv1.GetPharmacyStatsRequest) (*analyticsv1.GetPharmacyStatsResponse, error) {
	tr := req.GetRange()
	if tr == nil || tr.GetFrom() == nil || tr.GetTo() == nil {
		return nil, status.Error(codes.InvalidArgument, domain.ErrInvalidRange.Error())
	}
	s, err := h.svc.GetPharmacyStats(ctx, domain.StatsQuery{
		PharmacyID: req.GetPharmacyId(), From: tr.GetFrom().AsTime(), To: tr.GetTo().AsTime(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &analyticsv1.GetPharmacyStatsResponse{
		HoldsRequested: s.HoldsRequested, HoldsConfirmed: s.HoldsConfirmed,
		HoldsUnavailable: s.HoldsUnavailable, HoldsCollected: s.HoldsCollected,
		HoldsExpired: s.HoldsExpired, FeedbackCount: s.FeedbackCount,
		FeedbackInStockCount: s.FeedbackInStockCount, AverageRating: s.AverageRating,
	}, nil
}

func toStatus(err error) error {
	if errors.Is(err, domain.ErrInvalidRange) || errors.Is(err, domain.ErrMissingProduct) ||
		errors.Is(err, domain.ErrMissingPharmacy) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, "internal error")
}
