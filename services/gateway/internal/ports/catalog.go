package ports

import (
	"context"

	catalogv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/catalog/v1"
)

// ProductLookup reads one medicine from the Catalog (SCRUM-138).
type ProductLookup interface {
	GetProduct(context.Context, *catalogv1.GetProductRequest) (*catalogv1.GetProductResponse, error)
}

// ProductCatalog finds medicines by name and adds new ones (SCRUM-150).
type ProductCatalog interface {
	ResolveName(context.Context, *catalogv1.ResolveNameRequest) (*catalogv1.ResolveNameResponse, error)
	CreateProduct(context.Context, *catalogv1.CreateProductRequest) (*catalogv1.CreateProductResponse, error)
}
