# Large-data test: starts the demo binary on one of bench/data's grown
# databases (bench/make-big-db.py) and times the list's heavy cases from
# the server's side, plus the server's memory while it exports.
#
#   & .\bench\big.ps1 -Db go-100k.sqlite
#   & .\bench\big.ps1 -Db go-1m.sqlite -Runs 5
param([string]$Db = 'go-1m.sqlite', [int]$Runs = 7, [int]$Port = 8003)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Net.Http
$root = Split-Path -Parent $PSScriptRoot
$base = "http://127.0.0.1:$Port"

Push-Location "$root\demo-app"
go build -o bench-big.exe .
if ($LASTEXITCODE) { throw 'go build failed' }
$env:APP_ENV = 'production'; $env:APP_DEBUG = 'false'; $env:APP_URL = $base
$env:SERVER_PORT = "$Port"; $env:DATABASE_URL = "sqlite:../bench/data/$Db"; $env:LOG_LEVEL = 'error'
# The app's own migrations bring its indexes (e.g. companies.created_at).
.\bench-big.exe migrate --force
if ($LASTEXITCODE) { throw 'migrate failed' }
$server = Start-Process -FilePath '.\bench-big.exe' -PassThru -WindowStyle Hidden
Pop-Location
try {
    for ($i = 0; $i -lt 60; $i++) {
        try { $null = Invoke-WebRequest "$base/admin/login" -UseBasicParsing -TimeoutSec 2; break } catch { Start-Sleep -Milliseconds 500 }
    }

    $handler = [System.Net.Http.HttpClientHandler]::new()
    $handler.CookieContainer = [System.Net.CookieContainer]::new()
    $client = [System.Net.Http.HttpClient]::new($handler)
    $client.Timeout = [TimeSpan]::FromMinutes(10)
    $client.DefaultRequestHeaders.Accept.ParseAdd('application/json')
    $page = $client.GetStringAsync("$base/admin/login").Result
    $token = [regex]::Match($page, 'name="csrf-token" content="([^"]+)"').Groups[1].Value
    $login = [System.Net.Http.HttpRequestMessage]::new('POST', "$base/admin/api/login")
    $login.Headers.Add('X-CSRF-TOKEN', $token)
    $login.Content = [System.Net.Http.StringContent]::new((@{ email = 'admin@example.com'; password = 'password' } | ConvertTo-Json), [System.Text.Encoding]::UTF8, 'application/json')
    $res = $client.SendAsync($login).Result
    if (-not $res.IsSuccessStatusCode) { throw "sign-in answered $([int]$res.StatusCode)" }

    $total = ($client.GetStringAsync("$base/admin/api/r/companies").Result | ConvertFrom-Json).total
    "== $Db : $total companies"
    $requests = [ordered]@{
        'Page 1'                       = '/admin/api/r/companies'
        'Page 500'                     = '/admin/api/r/companies?page=500'
        'Page 10,000'                  = '/admin/api/r/companies?page=10000'
        'Last page'                    = "/admin/api/r/companies?page=$([math]::Ceiling($total / 25))"
        'Sort by name'                 = '/admin/api/r/companies?sort=name'
        'Sort by name, page 10,000'    = '/admin/api/r/companies?sort=name&page=10000'
        'Search "harbour"'             = '/admin/api/r/companies?search=harbour'
        'City + published + category'  = '/admin/api/r/companies?filter%5Bcity%5D=London&filter%5Bpublished%5D=1&filter%5Bcategory_id%5D=2'
        'Tab: delivery'                = '/admin/api/r/companies?tab=delivery'
        'Tab counts (5 tabs)'          = '/admin/api/r/companies/counts'
        'Page shell with first page'   = '/admin/r/companies'
        'Dashboard'                    = '/admin/api/dashboard'
        'Widgets'                      = '/admin/api/widgets'
        'Ctrl+K search'                = '/admin/api/search?q=harbour'
    }
    foreach ($name in $requests.Keys) {
        $times = foreach ($i in 1..$Runs) {
            $sw = [System.Diagnostics.Stopwatch]::StartNew()
            $res = $client.GetAsync($base + $requests[$name]).Result
            $null = $res.Content.ReadAsByteArrayAsync().Result
            $sw.Stop()
            if (-not $res.IsSuccessStatusCode) { throw "$name answered $([int]$res.StatusCode)" }
            $sw.Elapsed.TotalMilliseconds
        }
        $sorted = $times | Sort-Object
        '{0,-30} median {1,8:N1} ms   slowest {2,8:N1} ms' -f $name, $sorted[[int]($Runs / 2)], $sorted[-1]
    }

    # Export: the whole list as CSV, while watching the server's memory.
    $before = (Get-Process -Id $server.Id).WorkingSet64
    $peak = $before
    $job = $client.GetAsync("$base/admin/api/r/companies/export", [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead)
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    while (-not $job.IsCompleted) { $peak = [math]::Max($peak, (Get-Process -Id $server.Id).WorkingSet64); Start-Sleep -Milliseconds 100 }
    # Read the download as it arrives, watching the server; count lines in
    # .NET, not in a PowerShell loop, which alone would take a minute.
    $stream = $job.Result.Content.ReadAsStreamAsync().Result
    $buffer = New-Object byte[] 1048576; $bytes = 0; $lines = 0; $nextSample = 0
    while (($n = $stream.Read($buffer, 0, $buffer.Length)) -gt 0) {
        $bytes += $n
        $lines += [regex]::Matches([System.Text.Encoding]::UTF8.GetString($buffer, 0, $n), "`n").Count
        # Get-Process takes milliseconds: asked on every read (~16 KB) it
        # made the download look five times slower than the server sent it.
        if ($sw.ElapsedMilliseconds -ge $nextSample) {
            $peak = [math]::Max($peak, (Get-Process -Id $server.Id).WorkingSet64)
            $nextSample = $sw.ElapsedMilliseconds + 200
        }
    }
    $peak = [math]::Max($peak, (Get-Process -Id $server.Id).WorkingSet64)
    $sw.Stop()
    '{0,-30} {1,8:N1} s, {2:N0} rows, {3:N1} MB; server memory {4:N0} -> peak {5:N0} MB' -f 'Export CSV', $sw.Elapsed.TotalSeconds, ($lines - 1), ($bytes / 1MB), ($before / 1MB), ($peak / 1MB)
} finally {
    Stop-Process -Id $server.Id -Force -ErrorAction SilentlyContinue
}
