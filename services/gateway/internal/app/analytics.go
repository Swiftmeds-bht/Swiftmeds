package app

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	analyticsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/analytics/v1"
	authv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/auth/v1"
	pharmacyregistryv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/pharmacy-registry/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/ports"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func unmetDemandHandler(
	analytics ports.AnalyticsClient,
	registry ports.PharmacyRegistryClient,
	logger *slog.Logger,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity := identityFrom(r)
		if !pharmacyOnly(w, identity) {
			return
		}
		if identity.PharmacyID == "" {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		pharmacyResponse, err := registry.GetPharmacy(ctx, &pharmacyregistryv1.GetPharmacyRequest{
			PharmacyId: identity.PharmacyID,
		})
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}
		if pharmacyResponse == nil || pharmacyResponse.GetPharmacy() == nil {
			writeError(w, http.StatusBadGateway, "pharmacy registry returned no pharmacy")
			return
		}

		dzongkhag := strings.TrimSpace(pharmacyResponse.GetPharmacy().GetDzongkhag())
		if dzongkhag == "" {
			writeError(w, http.StatusConflict, "pharmacy dzongkhag is not configured")
			return
		}

		to := time.Now().UTC()
		from := to.Add(-7 * 24 * time.Hour)
		report, err := analytics.GetUnmetDemand(ctx, &analyticsv1.GetUnmetDemandRequest{
			Range: &analyticsv1.TimeRange{
				From: timestamppb.New(from),
				To:   timestamppb.New(to),
			},
			Dzongkhag: dzongkhag,
			Limit:     10,
		})
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}

		writeProtoStatus(w, http.StatusOK, report)
	}
}

const (
	// statsDefaultRange is the stats window when the caller gives no "from".
	statsDefaultRange = 30 * 24 * time.Hour
	// demandDefaultRange is the admin unmet-demand window when no "from" is given.
	demandDefaultRange = 7 * 24 * time.Hour
	demandDefaultLimit = 10
	demandMaxLimit     = 100
)

// pharmacyStatsHandler serves getPharmacyStats (SCRUM-149). Staff see only
// their own pharmacy; admins may see any.
func pharmacyStatsHandler(analytics ports.AnalyticsClient, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity := identityFrom(r)
		if identity.Role != authv1.Role_ROLE_ADMIN && !ownPharmacy(w, r, identity) {
			return
		}
		tr, ok := timeRange(r, statsDefaultRange)
		if !ok {
			writeError(w, http.StatusBadRequest, "from and to must be RFC 3339 times, from before to")
			return
		}
		ctx, cancel := callContext(r)
		defer cancel()
		stats, err := analytics.GetPharmacyStats(ctx, &analyticsv1.GetPharmacyStatsRequest{
			PharmacyId: r.PathValue("pharmacyId"), Range: tr,
		})
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}
		writeProtoStatus(w, http.StatusOK, stats)
	}
}

// adminUnmetDemandHandler serves getUnmetDemand (SCRUM-149): the whole country
// or one dzongkhag, for admins only.
func adminUnmetDemandHandler(analytics ports.AnalyticsClient, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if identityFrom(r).Role != authv1.Role_ROLE_ADMIN {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		tr, ok := timeRange(r, demandDefaultRange)
		if !ok {
			writeError(w, http.StatusBadRequest, "from and to must be RFC 3339 times, from before to")
			return
		}
		limit := demandDefaultLimit
		if value := r.URL.Query().Get("limit"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > demandMaxLimit {
				writeError(w, http.StatusBadRequest, "limit must be a whole number from 1 to 100")
				return
			}
			limit = n
		}
		ctx, cancel := callContext(r)
		defer cancel()
		report, err := analytics.GetUnmetDemand(ctx, &analyticsv1.GetUnmetDemandRequest{
			Range:     tr,
			Dzongkhag: strings.TrimSpace(r.URL.Query().Get("dzongkhag")),
			Limit:     int32(limit),
		})
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}
		writeProtoStatus(w, http.StatusOK, report)
	}
}

// timeRange reads the optional "from" and "to" query values (RFC 3339). "to"
// defaults to now and "from" to fallback before "to". ok is false when a value
// does not parse or from is not before to.
func timeRange(r *http.Request, fallback time.Duration) (*analyticsv1.TimeRange, bool) {
	to := time.Now().UTC()
	if value := r.URL.Query().Get("to"); value != "" {
		t, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return nil, false
		}
		to = t
	}
	from := to.Add(-fallback)
	if value := r.URL.Query().Get("from"); value != "" {
		t, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return nil, false
		}
		from = t
	}
	if !from.Before(to) {
		return nil, false
	}
	return &analyticsv1.TimeRange{From: timestamppb.New(from), To: timestamppb.New(to)}, true
}
