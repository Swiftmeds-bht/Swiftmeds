# Expiry smoke check (SCRUM-151), Windows version of scripts/expiry-smoke-test.sh.
# An uncollected hold turns EXPIRED, and its stock goes back on sale, with no
# Cloudflare Worker and without this script calling the sweep: only the stack's
# own sweeper can expire it. Then two manual sweeps show that repeating changes nothing.
#
# Start the stack with short holds first (from the repository root):
#   $env:HOLDS_HOLD_DURATION="60s"; $env:EXPIRY_HOLD_DURATION="60s"
#   docker compose -f deploy/docker-compose.yml --env-file .env up -d --wait
#   powershell -ExecutionPolicy Bypass -File scripts/expiry-smoke-test.ps1
$ErrorActionPreference = "Stop"

$port = if ($env:GATEWAY_HTTP_PORT) { $env:GATEWAY_HTTP_PORT } else { "8080" }
$Gateway = if ($env:GATEWAY) { $env:GATEWAY } else { "http://localhost:$port" }
$Password = "swiftmeds-demo"
$Patient = "patient@demo.swiftmeds.test"
# Pharmacist of Demo Pharmacy Thimphu 02, which stocks the product below (deploy/seed).
$Pharmacist = "demo-tim-002@demo.swiftmeds.test"
$PharmacyId = "40000000-0000-4000-8000-000000000002"
$ProductId = "10000000-0000-4000-8000-000000000003"
$MaxHoldSeconds = 300
$SweepGraceSeconds = 150

# The secret is only needed for the last step (two manual sweeps).
$Secret = $env:WORKER_SHARED_SECRET
$envFile = Join-Path (Split-Path $PSScriptRoot -Parent) ".env"
if (-not $Secret -and (Test-Path $envFile)) {
    $line = Get-Content $envFile | Where-Object { $_ -match '^WORKER_SHARED_SECRET=' } | Select-Object -Last 1
    if ($line) { $Secret = ($line -replace '^WORKER_SHARED_SECRET=', '').Trim() }
}

function Step($text) { Write-Host "`n==> $text" }
function Fail($text) { Write-Host "FAIL: $text" -ForegroundColor Red; exit 1 }
function Login($email) {
    $body = @{ email = $email; password = $Password } | ConvertTo-Json
    try {
        return (Invoke-RestMethod -Method Post -Uri "$Gateway/api/v1/auth/login" -ContentType "application/json" -Body $body).tokens.accessToken
    } catch { Fail "sign-in failed for $email (run the seed to create the demo accounts)" }
}
function Available {
    $stock = Invoke-RestMethod -Uri "$Gateway/api/v1/pharmacies/$PharmacyId/stock" -Headers @{ Authorization = "Bearer $pharmacistToken" }
    $row = $stock.stock | Where-Object { $_.productId -eq $ProductId } | Select-Object -First 1
    if (-not $row) { Fail "product $ProductId is not in pharmacy $PharmacyId's stock (run the seed)" }
    # Protobuf JSON leaves a 0 out.
    if ($row.quantityAvailable) { return [int]$row.quantityAvailable } else { return 0 }
}
function HoldStatus { (Invoke-RestMethod -Uri "$Gateway/api/v1/holds/$holdId" -Headers $patientHeaders).status }
function Sweep {
    $body = @{ asOf = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ") } | ConvertTo-Json
    try {
        return Invoke-RestMethod -Method Post -Uri "$Gateway/api/v1/internal/expiry/sweep" -Headers @{ "X-Worker-Secret" = $Secret } -ContentType "application/json" -Body $body
    } catch { Fail "manual sweep failed: $($_.Exception.Message) (401: WORKER_SHARED_SECRET differs from the gateway's)" }
}

Step "Gateway health"
try { Invoke-RestMethod -Uri "$Gateway/healthz" | Out-Null } catch { Fail "gateway is not reachable at $Gateway (is the stack running?)" }
Write-Host "ok"

Step "Reserve 1 unit as the demo patient"
$pharmacistToken = Login $Pharmacist
$patientHeaders = @{ Authorization = "Bearer $(Login $Patient)" }
$body = @{ pharmacyId = $PharmacyId; productId = $ProductId; quantity = 1 } | ConvertTo-Json
$holdId = (Invoke-RestMethod -Method Post -Uri "$Gateway/api/v1/holds" -Headers $patientHeaders -ContentType "application/json" -Body $body).holdId
if (-not $holdId) { Fail "reserve failed" }
$current = $null
for ($i = 0; $i -lt 20; $i++) {
    $current = Invoke-RestMethod -Uri "$Gateway/api/v1/holds/$holdId" -Headers $patientHeaders
    if ($current.status -eq "HOLD_STATUS_ACTIVE") { break }
    if ($current.status -eq "HOLD_STATUS_REJECTED") { Fail "hold was rejected (no stock left? run the seed again)" }
    Start-Sleep -Seconds 1
}
if ($current.status -ne "HOLD_STATUS_ACTIVE") { Fail "hold $holdId did not become ACTIVE within 20 s" }
$expires = [DateTimeOffset]::Parse($current.expiresAt)
$holdSeconds = [int]($expires - [DateTimeOffset]::Parse($current.createdAt)).TotalSeconds
if ($holdSeconds -gt $MaxHoldSeconds) {
    # Do not leave a unit reserved for hours.
    try { Invoke-RestMethod -Method Post -Uri "$Gateway/api/v1/holds/$holdId/cancel" -Headers $patientHeaders | Out-Null } catch {}
    Fail "holds last ${holdSeconds}s here, too long to wait. Start the stack with short holds (see the top of this script)."
}
$reservedAvailable = Available
Write-Host "ok: hold $holdId is ACTIVE until $($current.expiresAt) (${holdSeconds}s holds); $reservedAvailable available"

Step "Wait for the stack's sweeper to expire it (this script does not call the sweep)"
$deadline = $expires.AddSeconds($SweepGraceSeconds)
$status = $null
while ([DateTimeOffset]::UtcNow -le $deadline) {
    $status = HoldStatus
    if ($status -eq "HOLD_STATUS_EXPIRED") { break }
    Start-Sleep -Seconds 5
}
if ($status -ne "HOLD_STATUS_EXPIRED") {
    Fail "hold $holdId is still $status ${SweepGraceSeconds}s after it ran out. Is the sweeper running? docker compose -f deploy/docker-compose.yml --env-file .env logs --tail 20 hold-expiry-sweeper"
}
$late = [int]([DateTimeOffset]::UtcNow - $expires).TotalSeconds
Write-Host "ok: EXPIRED, ${late}s after its deadline"

$afterAvailable = Available
if ($afterAvailable -lt $reservedAvailable + 1) { Fail "stock was not released: $reservedAvailable available before, $afterAvailable after" }
Write-Host "ok: stock released ($reservedAvailable -> $afterAvailable available)"

Step "Sweep twice more by hand: nothing changes"
if (-not $Secret) {
    Write-Host "skipped: no WORKER_SHARED_SECRET in the environment or .env"
} else {
    foreach ($n in 1, 2) {
        $result = Sweep
        if ($result.expiredHoldIds -contains $holdId) { Fail "sweep $n expired hold $holdId again" }
    }
    if ((HoldStatus) -ne "HOLD_STATUS_EXPIRED") { Fail "the hold changed after repeated sweeps" }
    if ((Available) -ne $afterAvailable) { Fail "repeated sweeps changed the stock" }
    Write-Host "ok: both answered 200, neither listed the hold, stock unchanged"
}

Write-Host "`nExpiry smoke check passed: the hold expired on its own and its stock went back on sale." -ForegroundColor Green
