# Serves our panel for the benchmark: the demo app's binary in production
# mode on http://127.0.0.1:8001/admin, reading bench/data/go.sqlite.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location "$root\demo-app"
try {
    go build -o bench.exe .
    if ($LASTEXITCODE) { throw 'go build failed' }
    $env:APP_ENV = 'production'
    $env:APP_DEBUG = 'false'
    $env:APP_URL = 'http://127.0.0.1:8001'
    $env:SERVER_PORT = '8001'
    $env:DATABASE_URL = 'sqlite:../bench/data/go.sqlite'
    $env:LOG_LEVEL = 'warning'
    .\bench.exe
} finally { Pop-Location }
