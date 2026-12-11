# Starts the shop example (examples/shop) at http://127.0.0.1:8010/admin.
# The first run, or -Fresh, makes .env, a key and a seeded database.
# Sign in as manager@example.com or clerk@example.com, password "password"
# (local test accounts).
param([switch]$Fresh)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location "$root\examples\shop"
try {
    Write-Host "== shop: go build" -ForegroundColor Cyan
    go build -o shop.exe .
    if ($LASTEXITCODE) { throw 'go build failed' }
    New-Item -ItemType Directory -Force storage | Out-Null
    if (-not (Test-Path .env)) {
        Copy-Item .env.example .env
        .\shop.exe key:generate
        $Fresh = $true
    }
    if ($Fresh -or -not (Test-Path storage\shop.sqlite)) {
        Write-Host "== shop: migrate:fresh --seed" -ForegroundColor Cyan
        .\shop.exe migrate:fresh --seed --force
        if ($LASTEXITCODE) { throw 'migrate:fresh failed' }
    }
    Write-Host "== shop: http://127.0.0.1:8010/admin" -ForegroundColor Cyan
    .\shop.exe
} finally {
    Pop-Location
}
