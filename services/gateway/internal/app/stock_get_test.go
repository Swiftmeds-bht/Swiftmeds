package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGetStockOfOwnPharmacy(t *testing.T) {
	inventory := &fakeInventoryClient{}
	rec := httptest.NewRecorder()

	stockHandler(inventory, testLogger())(rec, stockRequest(http.MethodGet, "/api/v1/pharmacies/ph-1/stock/p-9", "ph-1", "p-9", "", staffOfPharmacy1))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	if inventory.get.GetPharmacyId() != "ph-1" || inventory.get.GetProductId() != "p-9" {
		t.Errorf("request = %v", inventory.get)
	}
}

func TestGetStockOfAnotherPharmacyIsForbidden(t *testing.T) {
	inventory := &fakeInventoryClient{}
	rec := httptest.NewRecorder()

	stockHandler(inventory, testLogger())(rec, stockRequest(http.MethodGet, "/api/v1/pharmacies/ph-2/stock/p-9", "ph-2", "p-9", "", staffOfPharmacy1))

	if rec.Code != http.StatusForbidden || inventory.get != nil {
		t.Fatalf("status = %d, called = %v; want 403 and no call", rec.Code, inventory.get != nil)
	}
}

func TestGetStockErrors(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{status.Error(codes.NotFound, "stock not found"), http.StatusNotFound},
		{status.Error(codes.Unavailable, "down"), http.StatusServiceUnavailable},
	}
	for _, c := range cases {
		inventory := &fakeInventoryClient{err: c.err}
		rec := httptest.NewRecorder()
		stockHandler(inventory, testLogger())(rec, stockRequest(http.MethodGet, "/api/v1/pharmacies/ph-1/stock/p-9", "ph-1", "p-9", "", staffOfPharmacy1))
		if rec.Code != c.want {
			t.Errorf("%v: status = %d, want %d", status.Code(c.err), rec.Code, c.want)
		}
	}
}
