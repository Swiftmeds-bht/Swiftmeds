#!/bin/sh
# Calls one of the gateway's internal routes from inside the cluster (SCRUM-151),
# so holds expire and freshness decays even when the Cloudflare Workers cannot
# reach the gateway (the quick tunnel's URL changes on every restart).
#
#   call-internal.sh PATH            one call (with retries), exit code = result.
#                                    Used by the Kubernetes CronJobs (base/sweepers.yaml).
#   call-internal.sh PATH SECONDS    call, sleep SECONDS, repeat forever.
#                                    Used by the Docker Compose sweepers.
#
# PATH is /api/v1/internal/expiry/sweep or /api/v1/internal/freshness/decay.
# Both are safe to call more than once and to call while a Worker also calls
# them (services/expiry/README.md, services/freshness/README.md).
#
# Environment:
#   WORKER_SHARED_SECRET   required, sent in X-Worker-Secret, never printed
#   GATEWAY_INTERNAL_URL   default http://gateway:8080 (the gateway Service)
#   HEALTH_FILE            optional; touched after every successful call, so a
#                          healthcheck can tell when calls stop succeeding
#
# Needs only busybox (sh, wget, date): it runs in the seed image (postgres:16-alpine).
set -u

path="${1:?usage: call-internal.sh PATH [SECONDS]}"
every="${2:-}"
base="${GATEWAY_INTERNAL_URL:-http://gateway:8080}"
base="${base%/}"
attempts=3

log() { printf '%s %s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$path" "$*"; }

call_once() {
  if [ -z "${WORKER_SHARED_SECRET:-}" ]; then
    log "failed: WORKER_SHARED_SECRET is not set" >&2
    return 1
  fi
  # The API contract asks for the caller's time; the services use it as "now".
  body="{\"asOf\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}"
  attempt=1
  while :; do
    # -T 15: the gateway gives a sweep 10 s, so this only catches a hung connection.
    # 3 tries x 15 s + 2 x 5 s of waiting stays within the CronJob's 55 s limit.
    if out="$(wget -q -O - -T 15 \
      --header "X-Worker-Secret: $WORKER_SHARED_SECRET" \
      --header "Content-Type: application/json" \
      --post-data "$body" \
      "$base$path" 2>&1)"; then
      log "ok: $out"
      if [ -n "${HEALTH_FILE:-}" ]; then touch "$HEALTH_FILE"; fi
      return 0
    fi
    # wget prints "server returned error: HTTP/1.1 401 Unauthorized" and similar;
    # 401 means this secret differs from the gateway's.
    log "attempt $attempt of $attempts failed: $out" >&2
    if [ "$attempt" -ge "$attempts" ]; then
      return 1
    fi
    attempt=$((attempt + 1))
    # A new pod can wait a few seconds before the NetworkPolicies let it through.
    sleep 5
  done
}

if [ -z "$every" ]; then
  call_once
  exit $?
fi

while :; do
  call_once || true
  sleep "$every"
done
