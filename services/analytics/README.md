# Analytics

Aggregated, anonymised reports built from events. Analytics never reads another
service's database and stores no user IDs.

## Contract

[`proto/analytics/v1/analytics.proto`](../../proto/analytics/v1/analytics.proto)

| RPC | What it does | Gateway route |
|---|---|---|
| `GetUnmetDemand` | Medicines searched for and not found, most unmet first, for one dzongkhag or the whole country | `GET /api/v1/pharmacies/me/analytics/unmet-demand` (staff, their area, last 7 days), `GET /api/v1/analytics/unmet-demand` (admins) |
| `GetPharmacyStats` | One pharmacy's hold and feedback counts and average rating over a time range | `GET /api/v1/pharmacies/{pharmacyId}/stats` (staff of that pharmacy, admins) |

Both answer `INVALID_ARGUMENT` for a missing or backwards time range (and for a missing
pharmacy ID in `GetPharmacyStats`).

## Events consumed

One queue, `analytics.events`, bound to these routing keys on `swiftmed.events`
([`events.proto`](../../proto/events/v1/events.proto)):

| Routing key | Stored as | Used for |
|---|---|---|
| `search.recorded` | `SEARCH_RECORDED` | unmet demand (search count; unmet when `has_stock` is false) |
| `stock.unavailable` | `STOCK_UNAVAILABLE` | unmet demand, and `holdsUnavailable` in the stats |
| `hold.requested` | `HOLD_REQUESTED` | `holdsRequested` |
| `hold.confirmed` | `HOLD_CONFIRMED` | `holdsConfirmed` |
| `hold.collected` | `HOLD_COLLECTED` | `holdsCollected` |
| `hold.expired` | `HOLD_EXPIRED` | `holdsExpired` |
| `feedback.submitted` | `FEEDBACK_SUBMITTED` | `feedbackCount`, `feedbackInStockCount`, `averageRating` |

`hold.rejected` is not consumed: rejections for lack of stock are already counted from
`stock.unavailable`, and the other reasons (timeouts, a request that could not be sent)
are system faults, not demand.

Every event is one row in `analytics_events`, keyed by its `event_id`. A redelivered
event is dropped twice over: by `pkg/messaging`'s deduplication and by
`ON CONFLICT (event_id) DO NOTHING`. `stock.unavailable` looks up the pharmacy's
dzongkhag and the product name (Pharmacy Registry, Catalog) before it is stored; if a
lookup fails the event is retried by RabbitMQ. An event without `occurred_at` gets the
time it was received.

The stats count events, not holds: a hold confirmed on Monday and collected on Tuesday
adds to `holdsConfirmed` in a range that covers Monday and to `holdsCollected` in one
that covers Tuesday. Ratings of 0 (no rating given) are left out of `averageRating`.

## Layout

```
cmd/server/main.go           wiring: config -> postgres + migrations -> RabbitMQ + lookup clients -> gRPC server and consumer
internal/domain/             events, queries, validation (no outside imports)
internal/ports/              Repository, PharmacyRegistry, Catalog
internal/app/                RecordSearch, RecordStockUnavailable, RecordHoldEvent, RecordFeedback, GetUnmetDemand, GetPharmacyStats
internal/adapters/grpc/      gRPC handler
internal/adapters/rabbitmq/  consumer for the events above
internal/adapters/postgres/  analytics_events storage and the report queries
internal/adapters/clients/   Pharmacy Registry and Catalog clients
migrations/                  SQL, applied at startup
```

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `ANALYTICS_GRPC_PORT` | `50059` | gRPC listen port |
| `ANALYTICS_DATABASE_URL` | required | Postgres URL for `analytics_db` |
| `RABBITMQ_URL` | required | RabbitMQ URL |
| `ANALYTICS_UPSTREAM` | `traefik:50051` | where Catalog and Pharmacy Registry calls go |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

## Test

```bash
go test ./...

# Repository tests against Postgres (use a throwaway database; they empty analytics_events):
ANALYTICS_TEST_DATABASE_URL=postgres://swiftmed:change-me@localhost:5432/analytics_test?sslmode=disable \
  go test -tags integration ./internal/adapters/postgres/
```
