# Builds the admin panel UI, rebuilds demo-app (which embeds it) and starts
# demo-app on http://127.0.0.1:8000/admin. Ctrl+C stops the server.
#
#   & .\scripts\admin-demo.ps1            # build UI + app, run
#   & .\scripts\admin-demo.ps1 -SkipUI    # Go changes only
#   & .\scripts\admin-demo.ps1 -Fresh     # also rebuild and reseed the database
param([switch]$SkipUI, [switch]$Fresh)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

if (-not $SkipUI) {
    Write-Host "== admin UI: npm run build" -ForegroundColor Cyan
    Push-Location "$root\admin\ui"
    try { npm run build; if ($LASTEXITCODE) { throw "UI build failed" } } finally { Pop-Location }
}

Write-Host "== demo-app: go build" -ForegroundColor Cyan
Push-Location "$root\demo-app"
try {
    go build -o app.exe .
    if ($LASTEXITCODE) { throw "go build failed" }
    if ($Fresh) {
        Write-Host "== demo-app: migrate:fresh --seed" -ForegroundColor Cyan
        .\app.exe migrate:fresh --seed --force
        if ($LASTEXITCODE) { throw "migrate:fresh failed" }
    }
    Write-Host "== demo-app: http://127.0.0.1:8000/admin" -ForegroundColor Green
    .\app.exe
} finally { Pop-Location }
