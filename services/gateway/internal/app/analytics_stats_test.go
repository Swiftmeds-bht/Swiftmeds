package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	analyticsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/analytics/v1"
	authv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/auth/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/ports"
)

// staffOfPharmacy1 (pharmacy ph-1) is declared in stock_test.go.
var (
	anAdmin  = ports.Identity{UserID: "admin-1", Role: authv1.Role_ROLE_ADMIN}
	aPatient = ports.Identity{UserID: "patient-1", Role: authv1.Role_ROLE_PATIENT}
)

// The routes are registered in the real router and reach the handlers.
func TestRouterServesTheAnalyticsRoutes(t *testing.T) {
	analytics := &fakeAnalyticsClient{response: &analyticsv1.GetUnmetDemandResponse{}}
	staff := pharmacyRouter(t, WithAnalytics(analytics))
	if rec := serve(staff, http.MethodGet, "/api/v1/pharmacies/ph-1/stats", ""); rec.Code != http.StatusOK || analytics.statsRequest == nil {
		t.Fatalf("stats: status = %d, called = %v", rec.Code, analytics.statsRequest != nil)
	}
	if rec := serve(staff, http.MethodGet, "/api/v1/analytics/unmet-demand", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("staff unmet demand: status = %d, want 403", rec.Code)
	}

	admin := NewRouter(Config{}, testLogger(), WithAuth(staticAuthenticator{identity: anAdmin}), WithAnalytics(analytics))
	if rec := serve(admin, http.MethodGet, "/api/v1/analytics/unmet-demand?dzongkhag=Paro", ""); rec.Code != http.StatusOK ||
		analytics.request.GetDzongkhag() != "Paro" {
		t.Fatalf("admin unmet demand: status = %d, request = %v", rec.Code, analytics.request)
	}
}

func statsRequest(pharmacyID, query string, identity ports.Identity) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/pharmacies/"+pharmacyID+"/stats"+query, nil)
	r.SetPathValue("pharmacyId", pharmacyID)
	return withIdentity(r, identity)
}

func TestPharmacyStatsForOwnPharmacyUsesTheLast30DaysByDefault(t *testing.T) {
	fake := &fakeAnalyticsClient{statsResponse: &analyticsv1.GetPharmacyStatsResponse{HoldsCollected: 7, AverageRating: 4.5}}
	rec := httptest.NewRecorder()

	pharmacyStatsHandler(fake, nil)(rec, statsRequest("ph-1", "", staffOfPharmacy1))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	if fake.statsRequest.GetPharmacyId() != "ph-1" {
		t.Errorf("pharmacy = %q, want ph-1", fake.statsRequest.GetPharmacyId())
	}
	tr := fake.statsRequest.GetRange()
	if got := tr.GetTo().AsTime().Sub(tr.GetFrom().AsTime()); got != 30*24*time.Hour {
		t.Errorf("range = %v, want 30 days", got)
	}
	if !strings.Contains(rec.Body.String(), `"holdsCollected":7`) || !strings.Contains(rec.Body.String(), `"averageRating":4.5`) {
		t.Errorf("body = %s, want the counts in camelCase", rec.Body.String())
	}
}

func TestPharmacyStatsPassesTheRequestedRange(t *testing.T) {
	fake := &fakeAnalyticsClient{}
	rec := httptest.NewRecorder()

	pharmacyStatsHandler(fake, nil)(rec, statsRequest("ph-1", "?from=2026-11-01T00:00:00Z&to=2026-11-08T00:00:00Z", staffOfPharmacy1))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	tr := fake.statsRequest.GetRange()
	if !tr.GetFrom().AsTime().Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) ||
		!tr.GetTo().AsTime().Equal(time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("range = %v", tr)
	}
}

func TestPharmacyStatsAccess(t *testing.T) {
	cases := []struct {
		name     string
		pharmacy string
		identity ports.Identity
		want     int
	}{
		{"staff of another pharmacy", "ph-2", staffOfPharmacy1, http.StatusForbidden},
		{"patient", "ph-1", aPatient, http.StatusForbidden},
		{"admin, any pharmacy", "ph-2", anAdmin, http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeAnalyticsClient{}
			rec := httptest.NewRecorder()
			pharmacyStatsHandler(fake, nil)(rec, statsRequest(c.pharmacy, "", c.identity))
			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d", rec.Code, c.want)
			}
			if (fake.statsRequest != nil) != (c.want == http.StatusOK) {
				t.Errorf("Analytics called = %v, want %v", fake.statsRequest != nil, c.want == http.StatusOK)
			}
		})
	}
}

func TestPharmacyStatsRefusesABadRange(t *testing.T) {
	for _, query := range []string{
		"?from=yesterday",
		"?to=2026-13-01T00:00:00Z",
		"?from=2026-11-08T00:00:00Z&to=2026-11-01T00:00:00Z",
		"?from=2026-11-08T00:00:00Z&to=2026-11-08T00:00:00Z",
	} {
		fake := &fakeAnalyticsClient{}
		rec := httptest.NewRecorder()
		pharmacyStatsHandler(fake, nil)(rec, statsRequest("ph-1", query, staffOfPharmacy1))
		if rec.Code != http.StatusBadRequest || fake.statsRequest != nil {
			t.Errorf("%s: status = %d, called = %v; want 400 and no call", query, rec.Code, fake.statsRequest != nil)
		}
	}
}

func adminDemandRequest(query string, identity ports.Identity) *http.Request {
	return withIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/analytics/unmet-demand"+query, nil), identity)
}

func TestAdminUnmetDemandDefaultsToTheCountryLast7DaysAndTop10(t *testing.T) {
	fake := &fakeAnalyticsClient{response: &analyticsv1.GetUnmetDemandResponse{}}
	rec := httptest.NewRecorder()

	adminUnmetDemandHandler(fake, nil)(rec, adminDemandRequest("", anAdmin))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	req := fake.request
	if req.GetDzongkhag() != "" || req.GetLimit() != 10 {
		t.Errorf("request = %v, want whole country and limit 10", req)
	}
	if got := req.GetRange().GetTo().AsTime().Sub(req.GetRange().GetFrom().AsTime()); got != 7*24*time.Hour {
		t.Errorf("range = %v, want 7 days", got)
	}
}

func TestAdminUnmetDemandPassesTheFilters(t *testing.T) {
	fake := &fakeAnalyticsClient{response: &analyticsv1.GetUnmetDemandResponse{}}
	rec := httptest.NewRecorder()

	adminUnmetDemandHandler(fake, nil)(rec, adminDemandRequest("?dzongkhag=%20Paro%20&limit=25", anAdmin))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	if fake.request.GetDzongkhag() != "Paro" || fake.request.GetLimit() != 25 {
		t.Errorf("request = %v, want Paro and limit 25", fake.request)
	}
}

func TestAdminUnmetDemandIsForAdminsOnly(t *testing.T) {
	for _, identity := range []ports.Identity{staffOfPharmacy1, aPatient} {
		fake := &fakeAnalyticsClient{}
		rec := httptest.NewRecorder()
		adminUnmetDemandHandler(fake, nil)(rec, adminDemandRequest("", identity))
		if rec.Code != http.StatusForbidden || fake.request != nil {
			t.Errorf("%v: status = %d, called = %v; want 403 and no call", identity.Role, rec.Code, fake.request != nil)
		}
	}
}

func TestAdminUnmetDemandRefusesABadLimit(t *testing.T) {
	for _, limit := range []string{"0", "101", "ten"} {
		fake := &fakeAnalyticsClient{}
		rec := httptest.NewRecorder()
		adminUnmetDemandHandler(fake, nil)(rec, adminDemandRequest("?limit="+limit, anAdmin))
		if rec.Code != http.StatusBadRequest || fake.request != nil {
			t.Errorf("limit %s: status = %d; want 400 and no call", limit, rec.Code)
		}
	}
}
