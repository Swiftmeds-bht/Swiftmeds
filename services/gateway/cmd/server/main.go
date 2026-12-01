// Command server runs the REST API gateway.
// Run "server healthcheck" to check a running instance (used by the Docker HEALTHCHECK).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Swiftmeds-bht/Swiftmeds/pkg/config"
	"github.com/Swiftmeds-bht/Swiftmeds/pkg/logger"
	analyticsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/analytics/v1"
	authv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/auth/v1"
	catalogv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/catalog/v1"
	expiryv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/expiry/v1"
	feedbackv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/feedback/v1"
	freshnessv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/freshness/v1"
	geov1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/geo/v1"
	holdsv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/holds/v1"
	inventoryv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/inventory/v1"
	notificationv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/notification/v1"
	pharmacyregistryv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/pharmacy-registry/v1"
	pricingv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/pricing/v1"
	searchv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/search/v1"
	stocksyncv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/stock-sync/v1"
	substitutionv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/substitution/v1"
	userprofilev1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/user-profile/v1"
	watchlistv1 "github.com/Swiftmeds-bht/Swiftmeds/proto/gen/go/watchlist/v1"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/adapters/clients"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/app"
	"github.com/Swiftmeds-bht/Swiftmeds/services/gateway/internal/grpcx"
)

const serviceName = "gateway"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := app.LoadConfig()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	log := logger.New(serviceName, cfg.LogLevel)
	if cfg.WorkerSecret == "" {
		log.Warn("WORKER_SHARED_SECRET is not set: internal worker endpoints reject every call")
	}

	// gRPC connections to other services go through Traefik. They connect
	// lazily, so the gateway starts even when Freshness is not up yet.
	conns := grpcx.NewClientFactory(cfg.TraefikTarget)
	defer func() {
		if err := conns.Close(); err != nil {
			log.Error("closing gRPC connections failed", slog.String("error", err.Error()))
		}
	}()
	freshnessConn, err := conns.Connection(context.Background(), "freshness")
	if err != nil {
		return fmt.Errorf("freshness client: %w", err)
	}
	freshness := clients.NewFreshnessClient(freshnessv1.NewFreshnessServiceClient(freshnessConn))
	// A sweep calls Holds once per due hold, so Expiry gets a longer per-call limit.
	expiryConn, err := conns.ConnectionWithTimeout(context.Background(), "expiry", app.SweepCallTimeout)
	if err != nil {
		return fmt.Errorf("expiry client: %w", err)
	}
	expiry := clients.NewExpiryClient(expiryv1.NewExpiryServiceClient(expiryConn))
	// Register and Login run bcrypt, so Auth gets a longer per-call limit.
	authConn, err := conns.ConnectionWithTimeout(context.Background(), "auth", app.AuthCallTimeout)
	if err != nil {
		return fmt.Errorf("auth client: %w", err)
	}
	auth := clients.NewAuthClient(authv1.NewAuthServiceClient(authConn))
	searchConn, err := conns.ConnectionWithTimeout(context.Background(), "search", app.SearchCallTimeout)
	if err != nil {
		return fmt.Errorf("search client: %w", err)
	}
	geoConn, err := conns.Connection(context.Background(), "geo")
	if err != nil {
		return fmt.Errorf("geo client: %w", err)
	}
	substitutionConn, err := conns.Connection(context.Background(), "substitution")
	if err != nil {
		return fmt.Errorf("substitution client: %w", err)
	}
	holdsConn, err := conns.Connection(context.Background(), "holds")
	if err != nil {
		return fmt.Errorf("holds client: %w", err)
	}
	watchlistConn, err := conns.Connection(context.Background(), "watchlist")
	if err != nil {
		return fmt.Errorf("watchlist client: %w", err)
	}
	feedbackConn, err := conns.Connection(context.Background(), "feedback")
	if err != nil {
		return fmt.Errorf("feedback client: %w", err)
	}
	notificationConn, err := conns.Connection(context.Background(), "notification")
	if err != nil {
		return fmt.Errorf("notification client: %w", err)
	}
	profileConn, err := conns.Connection(context.Background(), "user-profile")
	if err != nil {
		return fmt.Errorf("user profile client: %w", err)
	}
	catalogConn, err := conns.Connection(context.Background(), "catalog")
	if err != nil {
		return fmt.Errorf("catalog client: %w", err)
	}
	pharmacyRegistryConn, err := conns.Connection(context.Background(), "pharmacy-registry")
	if err != nil {
		return fmt.Errorf("pharmacy registry client: %w", err)
	}

	analyticsConn, err := conns.Connection(context.Background(), "analytics")
	if err != nil {
		return fmt.Errorf("analytics client: %w", err)
	}
	inventoryConn, err := conns.Connection(context.Background(), "inventory")
	if err != nil {
		return fmt.Errorf("inventory client: %w", err)
	}
	// An upload is parsed and applied before Stock Sync answers, so it gets a
	// longer per-call limit than the default.
	stockSyncConn, err := conns.ConnectionWithTimeout(context.Background(), "stock-sync", app.StockSyncCallTimeout)
	if err != nil {
		return fmt.Errorf("stock sync client: %w", err)
	}
	pricingConn, err := conns.Connection(context.Background(), "pricing")
	if err != nil {
		return fmt.Errorf("pricing client: %w", err)
	}

	catalogClient := clients.NewCatalogClient(catalogv1.NewCatalogServiceClient(catalogConn))

	server := &http.Server{
		Addr: cfg.HTTPAddress(),
		Handler: app.NewRouter(cfg, log,
			app.WithFeedback(clients.NewFeedbackClient(feedbackv1.NewFeedbackServiceClient(feedbackConn))),
			app.WithPharmacyRegistry(clients.NewPharmacyRegistryClient(pharmacyregistryv1.NewPharmacyRegistryServiceClient(pharmacyRegistryConn))),
			app.WithPharmacyOnboarding(
				clients.NewPharmacyRegistryClient(pharmacyregistryv1.NewPharmacyRegistryServiceClient(pharmacyRegistryConn)),
				auth,
				clients.NewGeoClient(geov1.NewGeoServiceClient(geoConn)),
			),
			app.WithProducts(catalogClient),
			app.WithProductCatalog(catalogClient),
			app.WithAnalytics(clients.NewAnalyticsClient(analyticsv1.NewAnalyticsServiceClient(analyticsConn))),
			app.WithFreshness(freshness),
			app.WithExpiry(expiry),
			app.WithAuth(auth),
			app.WithSearch(clients.NewSearchClient(searchv1.NewSearchServiceClient(searchConn))),
			app.WithGeo(clients.NewGeoClient(geov1.NewGeoServiceClient(geoConn))),
			app.WithSubstitution(clients.NewSubstitutionClient(substitutionv1.NewSubstitutionServiceClient(substitutionConn))),
			app.WithHolds(clients.NewHoldsClient(holdsv1.NewHoldsServiceClient(holdsConn))),
			app.WithWatchlist(clients.NewWatchlistClient(watchlistv1.NewWatchlistServiceClient(watchlistConn))),
			app.WithNotifications(clients.NewNotificationClient(notificationv1.NewNotificationServiceClient(notificationConn))),
			app.WithProfile(clients.NewProfileClient(userprofilev1.NewUserProfileServiceClient(profileConn))),
			app.WithInventory(clients.NewInventoryClient(inventoryv1.NewInventoryServiceClient(inventoryConn))),
			app.WithStockSync(clients.NewStockSyncClient(stocksyncv1.NewStockSyncServiceClient(stockSyncConn))),
			app.WithPricing(clients.NewPricingClient(pricingv1.NewPricingServiceClient(pricingConn))),
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		// No WriteTimeout: it would cut off long-lived responses such as the
		// planned watchlist alert stream. Handlers bound their own gRPC calls.
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Error("gateway shutdown failed", slog.String("error", err.Error()))
		}
	}()

	log.Info("gateway listening", slog.String("addr", server.Addr))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("gateway stopped: %w", err)
	}
	log.Info("gateway stopped")
	return nil
}

func healthcheck() int {
	port := config.New().Int("GATEWAY_HTTP_PORT", app.DefaultHTTPPort)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	url := fmt.Sprintf("http://localhost:%d/healthz", port)
	if err := app.CheckHealth(ctx, http.DefaultClient, url); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
