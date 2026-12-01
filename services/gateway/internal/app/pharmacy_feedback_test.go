package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	authv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/auth/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/ports"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Tests for GET /api/v1/pharmacies/{pharmacyId}/feedback (SCRUM-152).

func feedbackListRequest(path, pharmacyID string, identity ports.Identity) *http.Request {
	req := withIdentity(httptest.NewRequest(http.MethodGet, path, nil), identity)
	req.SetPathValue("pharmacyId", pharmacyID)
	return req
}

func TestPharmacyFeedbackListsOwnPharmacyPage(t *testing.T) {
	fake := &fakeFeedbackClient{}
	req := feedbackListRequest("/api/v1/pharmacies/ph-1/feedback?pageSize=20&pageToken=t1", "ph-1", staffOfPharmacy1)

	rec := httptest.NewRecorder()
	pharmacyFeedbackHandler(fake, testLogger())(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	// The pharmacy and the paging reach Feedback unchanged.
	if fake.list.GetPharmacyId() != "ph-1" || fake.list.GetPage().GetPageSize() != 20 || fake.list.GetPage().GetPageToken() != "t1" {
		t.Fatalf("unexpected downstream request: %v", fake.list)
	}
	// The body follows FeedbackList in docs/api/openapi.yaml: feedback[] and page.nextPageToken.
	var body struct {
		Feedback []struct {
			FeedbackID string `json:"feedbackId"`
			HoldID     string `json:"holdId"`
			PharmacyID string `json:"pharmacyId"`
			Rating     int    `json:"rating"`
			Comment    string `json:"comment"`
		} `json:"feedback"`
		Page struct {
			NextPageToken string `json:"nextPageToken"`
		} `json:"page"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v: %s", err, rec.Body.String())
	}
	if len(body.Feedback) != 2 || body.Feedback[0].FeedbackID != "f-2" || body.Feedback[0].Comment != "Shelf was empty" ||
		body.Feedback[0].PharmacyID != "ph-1" || body.Page.NextPageToken != "next-1" {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestPharmacyFeedbackDefaultsToFirstPage(t *testing.T) {
	fake := &fakeFeedbackClient{}
	rec := httptest.NewRecorder()
	pharmacyFeedbackHandler(fake, testLogger())(rec, feedbackListRequest("/api/v1/pharmacies/ph-1/feedback", "ph-1", staffOfPharmacy1))

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
	// No pageSize or pageToken: Feedback picks its default page size and starts at the newest.
	if fake.list.GetPage().GetPageSize() != 0 || fake.list.GetPage().GetPageToken() != "" {
		t.Fatalf("unexpected paging: %v", fake.list.GetPage())
	}
}

func TestPharmacyFeedbackAllowsAdminOfThePharmacy(t *testing.T) {
	fake := &fakeFeedbackClient{}
	admin := ports.Identity{UserID: "admin-1", PharmacyID: "ph-1", Role: authv1.Role_ROLE_ADMIN}
	rec := httptest.NewRecorder()
	pharmacyFeedbackHandler(fake, testLogger())(rec, feedbackListRequest("/api/v1/pharmacies/ph-1/feedback", "ph-1", admin))

	if rec.Code != http.StatusOK || fake.list == nil {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}

func TestPharmacyFeedbackRefusesOthers(t *testing.T) {
	cases := []struct {
		name       string
		identity   ports.Identity
		pharmacyID string
	}{
		{"staff of another pharmacy", staffOfPharmacy1, "ph-2"},
		{"patient", ports.Identity{UserID: "patient-1", Role: authv1.Role_ROLE_PATIENT}, "ph-1"},
		{"staff with no pharmacy", ports.Identity{UserID: "staff-9", Role: authv1.Role_ROLE_PHARMACY_STAFF}, "ph-1"},
		{"admin of another pharmacy", ports.Identity{UserID: "admin-2", PharmacyID: "ph-2", Role: authv1.Role_ROLE_ADMIN}, "ph-1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeFeedbackClient{}
			rec := httptest.NewRecorder()
			pharmacyFeedbackHandler(fake, testLogger())(rec, feedbackListRequest("/api/v1/pharmacies/"+tc.pharmacyID+"/feedback", tc.pharmacyID, tc.identity))

			if rec.Code != http.StatusForbidden {
				t.Fatalf("got %d, want 403", rec.Code)
			}
			if fake.list != nil {
				t.Fatalf("Feedback was called for a refused request: %v", fake.list)
			}
		})
	}
}

func TestPharmacyFeedbackRejectsBadPageSize(t *testing.T) {
	for _, query := range []string{"pageSize=-1", "pageSize=101", "pageSize=ten"} {
		t.Run(query, func(t *testing.T) {
			fake := &fakeFeedbackClient{}
			rec := httptest.NewRecorder()
			pharmacyFeedbackHandler(fake, testLogger())(rec, feedbackListRequest("/api/v1/pharmacies/ph-1/feedback?"+query, "ph-1", staffOfPharmacy1))

			if rec.Code != http.StatusBadRequest || fake.list != nil {
				t.Fatalf("got %d (called Feedback: %v), want 400 without a call", rec.Code, fake.list != nil)
			}
		})
	}
}

func TestPharmacyFeedbackMapsDownstreamErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		// Feedback answers a page token it did not issue with InvalidArgument.
		{"bad page token", status.Error(codes.InvalidArgument, "invalid page token"), http.StatusBadRequest},
		{"feedback down", status.Error(codes.Unavailable, "connection refused"), http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeFeedbackClient{listErr: tc.err}
			rec := httptest.NewRecorder()
			pharmacyFeedbackHandler(fake, testLogger())(rec, feedbackListRequest("/api/v1/pharmacies/ph-1/feedback?pageToken=bogus", "ph-1", staffOfPharmacy1))

			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestRouterServesPharmacyFeedback(t *testing.T) {
	fake := &fakeFeedbackClient{}
	router := pharmacyRouter(t, WithFeedback(fake))

	if rec := serve(router, http.MethodGet, "/api/v1/pharmacies/ph-1/feedback?pageSize=10", ""); rec.Code != http.StatusOK {
		t.Fatalf("list feedback: got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if fake.list.GetPharmacyId() != "ph-1" || fake.list.GetPage().GetPageSize() != 10 {
		t.Fatalf("the request did not reach Feedback as sent: %v", fake.list)
	}
	// Reading is the only method on this path; other methods never reach Feedback.
	fake.list = nil
	if rec := serve(router, http.MethodPost, "/api/v1/pharmacies/ph-1/feedback", `{}`); rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: got %d, want 404 or 405", rec.Code)
	}
	if fake.list != nil {
		t.Fatal("POST reached Feedback")
	}
}

func TestRouterRefusesPatientTokenForPharmacyFeedback(t *testing.T) {
	fake := &fakeFeedbackClient{}
	patient := ports.Identity{UserID: "patient-1", Role: authv1.Role_ROLE_PATIENT}
	router := pharmacyRouter(t, WithAuth(staticAuthenticator{identity: patient}), WithFeedback(fake))

	if rec := serve(router, http.MethodGet, "/api/v1/pharmacies/ph-1/feedback", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rec.Code)
	}
	if fake.list != nil {
		t.Fatal("Feedback was called for a patient token")
	}
}
