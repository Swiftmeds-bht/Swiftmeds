package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/auth/v1"
	catalogv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/catalog/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/ports"
)

type fakeProductCatalog struct {
	resolve   *catalogv1.ResolveNameRequest
	found     []*catalogv1.Product
	create    *catalogv1.CreateProductRequest
	createErr error
}

func (f *fakeProductCatalog) ResolveName(_ context.Context, req *catalogv1.ResolveNameRequest) (*catalogv1.ResolveNameResponse, error) {
	f.resolve = req
	return &catalogv1.ResolveNameResponse{Products: f.found}, nil
}

func (f *fakeProductCatalog) CreateProduct(_ context.Context, req *catalogv1.CreateProductRequest) (*catalogv1.CreateProductResponse, error) {
	f.create = req
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &catalogv1.CreateProductResponse{Product: &catalogv1.Product{
		ProductId: "new-1", BrandName: req.GetBrandName(), GenericName: req.GetGenericName(),
		Strength: req.GetStrength(), DosageForm: req.GetDosageForm(), PackSize: req.GetPackSize(),
	}}, nil
}

// admin is declared in pharmacy_onboarding_test.go.

const validProduct = `{"brandName":"Napa","genericName":"Paracetamol","moleculeId":"m-para",
	"moleculeName":"paracetamol","strength":"500 mg","dosageForm":"DOSAGE_FORM_TABLET","packSize":10}`

func TestListProductsPassesTheQueryAndLimit(t *testing.T) {
	catalog := &fakeProductCatalog{found: []*catalogv1.Product{{ProductId: "p-1", BrandName: "Napa"}}}
	rec := httptest.NewRecorder()

	listProductsHandler(catalog, testLogger())(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products?q=%20nap%20&limit=5", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	if catalog.resolve.GetQuery() != "nap" || catalog.resolve.GetLimit() != 5 {
		t.Errorf("request = %v, want query nap and limit 5", catalog.resolve)
	}
	if !strings.Contains(rec.Body.String(), `"brandName":"Napa"`) {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestListProductsNeverShowsControlledMedicines(t *testing.T) {
	catalog := &fakeProductCatalog{found: []*catalogv1.Product{
		{ProductId: "p-1", BrandName: "Napa"},
		{ProductId: "p-2", BrandName: "Morphine", Controlled: true},
	}}
	rec := httptest.NewRecorder()

	listProductsHandler(catalog, testLogger())(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products?q=na", nil))

	if strings.Contains(rec.Body.String(), "Morphine") || !strings.Contains(rec.Body.String(), "Napa") {
		t.Errorf("body = %s, want only the uncontrolled medicine", rec.Body.String())
	}
}

func TestListProductsRefusesABadQuery(t *testing.T) {
	for _, query := range []string{"", "?q=a", "?q=%20a%20", "?q=" + strings.Repeat("x", 101), "?q=nap&limit=0", "?q=nap&limit=101", "?q=nap&limit=many"} {
		catalog := &fakeProductCatalog{}
		rec := httptest.NewRecorder()
		listProductsHandler(catalog, testLogger())(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products"+query, nil))
		if rec.Code != http.StatusBadRequest || catalog.resolve != nil {
			t.Errorf("%q: status = %d, called = %v; want 400 and no call", query, rec.Code, catalog.resolve != nil)
		}
	}
}

func createRequest(body string, identity ports.Identity) *http.Request {
	return withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/products", strings.NewReader(body)), identity)
}

func TestAdminCreatesAProduct(t *testing.T) {
	catalog := &fakeProductCatalog{}
	rec := httptest.NewRecorder()

	createProductHandler(catalog, testLogger())(rec, createRequest(validProduct, admin))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body.String())
	}
	req := catalog.create
	if req.GetBrandName() != "Napa" || req.GetMoleculeId() != "m-para" || req.GetDosageForm() != catalogv1.DosageForm_DOSAGE_FORM_TABLET ||
		req.GetPackSize() != 10 || req.GetStrength() != "500 mg" {
		t.Errorf("request = %v", req)
	}
	if rec.Header().Get("Location") != "/api/v1/products/new-1" || !strings.Contains(rec.Body.String(), `"productId":"new-1"`) {
		t.Errorf("location = %q, body = %s", rec.Header().Get("Location"), rec.Body.String())
	}
}

func TestOnlyAdminsCreateProducts(t *testing.T) {
	for _, identity := range []ports.Identity{staffOfPharmacy1, {UserID: "u-1", Role: authv1.Role_ROLE_PATIENT}} {
		catalog := &fakeProductCatalog{}
		rec := httptest.NewRecorder()
		createProductHandler(catalog, testLogger())(rec, createRequest(validProduct, identity))
		if rec.Code != http.StatusForbidden || catalog.create != nil {
			t.Errorf("%v: status = %d, called = %v; want 403 and no call", identity.Role, rec.Code, catalog.create != nil)
		}
	}
}

func TestCreateProductRefusesABadBody(t *testing.T) {
	cases := map[string]string{
		"not JSON":               `{`,
		"unknown field":          strings.Replace(validProduct, `"packSize":10`, `"packSize":10,"price":5`, 1),
		"unknown form":           strings.Replace(validProduct, "DOSAGE_FORM_TABLET", "DOSAGE_FORM_PILL", 1),
		"unspecified form":       strings.Replace(validProduct, "DOSAGE_FORM_TABLET", "DOSAGE_FORM_UNSPECIFIED", 1),
		"missing form":           strings.Replace(validProduct, `"dosageForm":"DOSAGE_FORM_TABLET",`, "", 1),
		"pack size not a number": strings.Replace(validProduct, `"packSize":10`, `"packSize":"ten"`, 1),
	}
	for name, body := range cases {
		catalog := &fakeProductCatalog{}
		rec := httptest.NewRecorder()
		createProductHandler(catalog, testLogger())(rec, createRequest(body, admin))
		if rec.Code != http.StatusBadRequest || catalog.create != nil {
			t.Errorf("%s: status = %d, called = %v; want 400 and no call", name, rec.Code, catalog.create != nil)
		}
	}
}

// Catalog checks the fields; its message tells the admin which one is wrong.
func TestCreateProductPassesCatalogValidationMessages(t *testing.T) {
	catalog := &fakeProductCatalog{createErr: status.Error(codes.InvalidArgument, "validate product: pack size must be greater than zero")}
	rec := httptest.NewRecorder()

	createProductHandler(catalog, testLogger())(rec, createRequest(strings.Replace(validProduct, `"packSize":10`, `"packSize":0`, 1), admin))

	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "pack size must be greater than zero") {
		t.Errorf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestCreateProductHidesOtherCatalogErrors(t *testing.T) {
	catalog := &fakeProductCatalog{createErr: status.Error(codes.Internal, "pq: connection refused at 10.0.0.5")}
	rec := httptest.NewRecorder()

	createProductHandler(catalog, testLogger())(rec, createRequest(validProduct, admin))

	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Errorf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

// The real router: listProducts needs no token, createProduct does, and the
// new stock route sits next to the existing ones.
func TestRouterServesTheCatalogAndStockRoutes(t *testing.T) {
	catalog := &fakeProductCatalog{}
	inventory := &fakeInventoryClient{}
	router := pharmacyRouter(t, WithProductCatalog(catalog), WithInventory(inventory))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/products?q=napa", nil) // no Authorization header
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || catalog.resolve == nil {
		t.Fatalf("anonymous listProducts: status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/products", strings.NewReader(validProduct)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous createProduct: status = %d, want 401", rec.Code)
	}
	if rec := serve(router, http.MethodPost, "/api/v1/products", validProduct); rec.Code != http.StatusForbidden {
		t.Fatalf("staff createProduct: status = %d, want 403", rec.Code)
	}

	if rec := serve(router, http.MethodGet, "/api/v1/pharmacies/ph-1/stock/p-9", ""); rec.Code != http.StatusOK ||
		inventory.get.GetProductId() != "p-9" || !strings.Contains(rec.Body.String(), `"quantityAvailable":7`) {
		t.Fatalf("getStock: status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
