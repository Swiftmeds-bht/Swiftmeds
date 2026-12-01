package app

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/auth/v1"
	catalogv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/catalog/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/ports"
)

const (
	productQueryMinLen = 2
	productQueryMaxLen = 100
	productMaxLimit    = 100
)

// listProductsHandler is listProducts (SCRUM-150): medicines by name, best
// match first. Public, like getProduct: staff use it to find the product ID
// for a stock update, and the answer holds nothing private.
func listProductsHandler(client ports.ProductCatalog, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if n := utf8.RuneCountInString(q); n < productQueryMinLen || n > productQueryMaxLen {
			writeError(w, http.StatusBadRequest, "q must be 2 to 100 characters")
			return
		}
		var limit int32
		if value := r.URL.Query().Get("limit"); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > productMaxLimit {
				writeError(w, http.StatusBadRequest, "limit must be a whole number from 1 to 100")
				return
			}
			limit = int32(n)
		}
		ctx, cancel := callContext(r)
		defer cancel()
		resp, err := client.ResolveName(ctx, &catalogv1.ResolveNameRequest{Query: q, Limit: limit})
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}
		out := &catalogv1.ResolveNameResponse{Products: make([]*catalogv1.Product, 0, len(resp.GetProducts()))}
		for _, p := range resp.GetProducts() {
			if p.GetControlled() {
				continue // Catalog never returns them; this keeps it so if that changes.
			}
			out.Products = append(out.Products, p)
		}
		w.Header().Set("Cache-Control", lookupCacheControl)
		writeProtoStatus(w, http.StatusOK, out)
	}
}

// createProductBody is CreateProductRequest in docs/api/openapi.yaml.
type createProductBody struct {
	BrandName            string `json:"brandName"`
	GenericName          string `json:"genericName"`
	MoleculeID           string `json:"moleculeId"`
	MoleculeName         string `json:"moleculeName"`
	Strength             string `json:"strength"`
	DosageForm           string `json:"dosageForm"`
	PackSize             int32  `json:"packSize"`
	Manufacturer         string `json:"manufacturer"`
	RequiresPrescription bool   `json:"requiresPrescription"`
	Controlled           bool   `json:"controlled"`
}

// createProductHandler is createProduct (SCRUM-150): an admin adds a medicine,
// so a new pharmacy can stock something that is not in the seed data.
func createProductHandler(client ports.ProductCatalog, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if identityFrom(r).Role != authv1.Role_ROLE_ADMIN {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		var body createProductBody
		if !decodeBody(w, r, &body) {
			return
		}
		form, ok := catalogv1.DosageForm_value[body.DosageForm]
		if !ok || form == int32(catalogv1.DosageForm_DOSAGE_FORM_UNSPECIFIED) {
			writeError(w, http.StatusBadRequest, "dosageForm must be one of the DOSAGE_FORM_ values")
			return
		}
		ctx, cancel := callContext(r)
		defer cancel()
		resp, err := client.CreateProduct(ctx, &catalogv1.CreateProductRequest{
			BrandName: body.BrandName, GenericName: body.GenericName,
			MoleculeId: body.MoleculeID, MoleculeName: body.MoleculeName,
			Strength: body.Strength, DosageForm: catalogv1.DosageForm(form),
			PackSize: body.PackSize, Manufacturer: body.Manufacturer,
			RequiresPrescription: body.RequiresPrescription, Controlled: body.Controlled,
		})
		if status.Code(err) == codes.InvalidArgument {
			// Catalog's validation messages say which field is wrong.
			writeError(w, http.StatusBadRequest, status.Convert(err).Message())
			return
		}
		if err != nil {
			writeDownstreamError(w, logger, r, err)
			return
		}
		if resp.GetProduct() == nil {
			writeError(w, http.StatusBadGateway, "catalog returned no product")
			return
		}
		w.Header().Set("Location", "/api/v1/products/"+resp.GetProduct().GetProductId())
		writeProtoStatus(w, http.StatusCreated, resp.GetProduct())
	}
}
