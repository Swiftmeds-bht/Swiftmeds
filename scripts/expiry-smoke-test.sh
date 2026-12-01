#!/usr/bin/env bash
# Expiry smoke check (SCRUM-151): an uncollected hold turns EXPIRED, and its
# stock goes back on sale, with no Cloudflare Worker and without this script
# ever calling the sweep. Only the stack's own sweeper can expire it: the
# hold-expiry-sweeper service in Docker Compose, or the hold-expiry-sweep
# CronJob in Kubernetes. Then it sweeps twice by hand to show that repeating a
# sweep changes nothing.
#
# Holds last 2 hours by default, too long to wait for, so start the stack with
# short holds first:
#   HOLDS_HOLD_DURATION=60s EXPIRY_HOLD_DURATION=60s \
#     docker compose -f deploy/docker-compose.yml --env-file .env up -d --wait
#   make expiry-smoke            or            ./scripts/expiry-smoke-test.sh
# On Windows without bash: scripts/expiry-smoke-test.ps1.
#
# Uses the demo data and accounts that `make up` seeds. Needs bash, curl and GNU date.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GATEWAY="${GATEWAY:-http://localhost:${GATEWAY_HTTP_PORT:-8080}}"
PASSWORD="${DEMO_PASSWORD:-swiftmeds-demo}"
PATIENT="${DEMO_PATIENT:-patient@demo.swiftmeds.test}"
# Pharmacist of Demo Pharmacy Thimphu 02, which stocks the product below (deploy/seed).
PHARMACIST="${DEMO_PHARMACIST:-demo-tim-002@demo.swiftmeds.test}"
PHARMACY_ID="${DEMO_PHARMACY_ID:-40000000-0000-4000-8000-000000000002}"
PRODUCT_ID="${DEMO_PRODUCT_ID:-10000000-0000-4000-8000-000000000003}"
# Longest hold this script is willing to wait out, and how long after the
# deadline the sweeper may take (it runs once a minute).
MAX_HOLD_SECONDS="${MAX_HOLD_SECONDS:-300}"
SWEEP_GRACE_SECONDS="${SWEEP_GRACE_SECONDS:-150}"
# The secret is only needed for the last step (two manual sweeps).
SECRET="${WORKER_SHARED_SECRET:-}"
if [ -z "$SECRET" ] && [ -f "$ROOT/.env" ]; then
  SECRET="$(sed -n 's/^WORKER_SHARED_SECRET=//p' "$ROOT/.env" | tail -n 1 | tr -d '\r')"
fi

step() { printf '\n==> %s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
field() { sed -n "s/.*\"$1\": *\"\\([^\"]*\\)\".*/\\1/p" | head -n 1; }
epoch() { date -u -d "$1" +%s; }

login() {
  curl -sS -X POST "$GATEWAY/api/v1/auth/login" -H 'content-type: application/json' \
    -d "{\"email\":\"$1\",\"password\":\"$PASSWORD\"}" | field accessToken
}

available() {
  # Units of the product the pharmacy can still sell, from its stock list.
  # One row per product; protobuf JSON leaves a 0 out, hence the default.
  local rows n
  rows=$(curl -sS "$GATEWAY/api/v1/pharmacies/$PHARMACY_ID/stock" -H "authorization: Bearer $pharmacist_token" \
    | tr -d '\n' | sed 's/{/\n{/g' | grep "\"productId\": *\"$PRODUCT_ID\"" || true)
  [ -n "$rows" ] || fail "product $PRODUCT_ID is not in pharmacy $PHARMACY_ID's stock (run 'make seed')"
  n=$(printf '%s' "$rows" | sed -n 's/.*"quantityAvailable": *"\{0,1\}\([0-9]*\).*/\1/p' | head -n 1)
  printf '%s\n' "${n:-0}"
}

sweep() {
  curl -sS -w '\n%{http_code}' -X POST "$GATEWAY/api/v1/internal/expiry/sweep" \
    -H "X-Worker-Secret: $SECRET" -H 'content-type: application/json' \
    -d "{\"asOf\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}"
}

step "Gateway health"
curl -sSf "$GATEWAY/healthz" >/dev/null || fail "gateway is not reachable at $GATEWAY (is the stack running?)"
echo "ok"

step "Reserve 1 unit as the demo patient"
pharmacist_token=$(login "$PHARMACIST")
[ -n "$pharmacist_token" ] || fail "pharmacist sign-in failed (run 'make seed' to create the demo accounts)"
token=$(login "$PATIENT")
[ -n "$token" ] || fail "patient sign-in failed (run 'make seed' to create the demo accounts)"
auth=(-H "authorization: Bearer $token")
hold=$(curl -sS -X POST "$GATEWAY/api/v1/holds" "${auth[@]}" -H 'content-type: application/json' \
  -d "{\"pharmacyId\":\"$PHARMACY_ID\",\"productId\":\"$PRODUCT_ID\",\"quantity\":1}")
hold_id=$(printf '%s' "$hold" | field holdId)
[ -n "$hold_id" ] || fail "reserve failed: $hold"

expires=""
for _ in $(seq 1 20); do
  current=$(curl -sS "$GATEWAY/api/v1/holds/$hold_id" "${auth[@]}")
  case "$(printf '%s' "$current" | field status)" in
    HOLD_STATUS_ACTIVE) expires=$(printf '%s' "$current" | field expiresAt); break ;;
    HOLD_STATUS_REJECTED) fail "hold was rejected (no stock left? run 'make seed' to reset it)" ;;
  esac
  sleep 1
done
[ -n "$expires" ] || fail "hold $hold_id did not become ACTIVE within 20 s"
created=$(printf '%s' "$current" | field createdAt)
hold_seconds=$(( $(epoch "$expires") - $(epoch "$created") ))
if [ "$hold_seconds" -gt "$MAX_HOLD_SECONDS" ]; then
  # Do not leave a unit reserved for hours.
  curl -sS -o /dev/null -X POST "$GATEWAY/api/v1/holds/$hold_id/cancel" "${auth[@]}" || true
  fail "holds last ${hold_seconds}s here, too long to wait. Start the stack with short holds:
  HOLDS_HOLD_DURATION=60s EXPIRY_HOLD_DURATION=60s docker compose -f deploy/docker-compose.yml --env-file .env up -d --wait"
fi
reserved_available=$(available)
echo "ok: hold $hold_id is ACTIVE until $expires (${hold_seconds}s holds); $reserved_available available"

step "Wait for the stack's sweeper to expire it (this script does not call the sweep)"
deadline=$(( $(epoch "$expires") + SWEEP_GRACE_SECONDS ))
status=""
while [ "$(date -u +%s)" -le "$deadline" ]; do
  status=$(curl -sS "$GATEWAY/api/v1/holds/$hold_id" "${auth[@]}" | field status)
  [ "$status" = "HOLD_STATUS_EXPIRED" ] && break
  sleep 5
done
[ "$status" = "HOLD_STATUS_EXPIRED" ] || fail "hold $hold_id is still ${status:-unknown} ${SWEEP_GRACE_SECONDS}s after it ran out.
Is the sweeper running? docker compose -f deploy/docker-compose.yml --env-file .env logs --tail 20 hold-expiry-sweeper"
late=$(( $(date -u +%s) - $(epoch "$expires") ))
echo "ok: EXPIRED, ${late}s after its deadline"

after_available=$(available)
[ "$after_available" -ge $((reserved_available + 1)) ] \
  || fail "stock was not released: $reserved_available available before, $after_available after"
echo "ok: stock released ($reserved_available -> $after_available available)"

step "Sweep twice more by hand: nothing changes"
if [ -z "$SECRET" ]; then
  echo "skipped: no WORKER_SHARED_SECRET in the environment or .env"
else
  for n in 1 2; do
    result=$(sweep)
    code=$(printf '%s' "$result" | tail -n 1)
    [ "$code" = "200" ] || fail "sweep $n answered HTTP $code (401: WORKER_SHARED_SECRET differs from the gateway's)"
    printf '%s' "$result" | grep -q "$hold_id" && fail "sweep $n expired hold $hold_id again"
  done
  status=$(curl -sS "$GATEWAY/api/v1/holds/$hold_id" "${auth[@]}" | field status)
  [ "$status" = "HOLD_STATUS_EXPIRED" ] || fail "hold changed to $status after repeated sweeps"
  [ "$(available)" = "$after_available" ] || fail "repeated sweeps changed the stock"
  echo "ok: both answered 200, neither listed the hold, stock unchanged"
fi

printf '\nExpiry smoke check passed: the hold expired on its own and its stock went back on sale.\n'
