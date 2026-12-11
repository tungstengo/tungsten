# Starts the car dealership example (examples/gallery) at http://127.0.0.1:8020 (the site) and /admin.
# The first run, or -Fresh, makes .env, a key and a seeded database.
# Sign in to the panel as dealer@example.com, password "password"
# (a local test account).
param([switch]$Fresh)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location "$root\examples\gallery"
try {
    Write-Host "== gallery: go build" -ForegroundColor Cyan
    go build -o gallery.exe .
    if ($LASTEXITCODE) { throw 'go build failed' }
    New-Item -ItemType Directory -Force storage | Out-Null
    if (-not (Test-Path .env)) {
        Copy-Item .env.example .env
        .\gallery.exe key:generate
        $Fresh = $true
    }
    if ($Fresh -or -not (Test-Path storage\gallery.sqlite)) {
        Write-Host "== gallery: migrate:fresh --seed" -ForegroundColor Cyan
        .\gallery.exe migrate:fresh --seed --force
        if ($LASTEXITCODE) { throw 'migrate:fresh failed' }
    }
    Write-Host "== gallery: http://127.0.0.1:8020 and /admin" -ForegroundColor Cyan
    .\gallery.exe
} finally {
    Pop-Location
}
