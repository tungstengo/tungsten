# Measures the admin panel's list endpoints against a running demo-app.
# Each request runs 20 times; the script prints the median and slowest.
# It signs in first with the demo seeder's admin (a local test account).
#
#   & .\scripts\admin-bench.ps1                       # http://127.0.0.1:8000
#   & .\scripts\admin-bench.ps1 -Base http://host:port
param([string]$Base = 'http://127.0.0.1:8000', [int]$Runs = 20, [string]$Email = 'admin@example.com', [string]$Password = 'password')

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Net.Http # Windows PowerShell 5.1 does not load it by itself
$requests = [ordered]@{
    'Page (HTML shell)'              = '/admin/r/companies'
    'Schema'                         = '/admin/api/schema'
    'Me'                             = '/admin/api/me'
    'List, default sort'             = '/admin/api/r/companies'
    'List, page 100'                 = '/admin/api/r/companies?page=100'
    'List, sort by name'             = '/admin/api/r/companies?sort=name'
    'List, search "cafe"'            = '/admin/api/r/companies?search=cafe'
    'List, 2 filters'                = '/admin/api/r/companies?filter%5Bcity%5D=London&filter%5Bpublished%5D=1'
    'List, date range'               = '/admin/api/r/companies?filter%5Bcreated_at%5D%5Bfrom%5D=2026-06-01'
    'List, tab + range + sort'       = '/admin/api/r/companies?tab=delivery&filter%5Bemployees%5D%5Bmin%5D=10&sort=-employees'
    'Tab counts'                     = '/admin/api/r/companies/counts'
    'Search (Ctrl+K)'                = '/admin/api/search?q=lale'
    'Dashboard'                      = '/admin/api/dashboard'
    'Widgets'                        = '/admin/api/widgets'
}

$handler = [System.Net.Http.HttpClientHandler]::new()
$handler.CookieContainer = [System.Net.CookieContainer]::new()
$client = [System.Net.Http.HttpClient]::new($handler)
$client.DefaultRequestHeaders.Accept.ParseAdd('application/json')

# Sign in: the login page carries the session's CSRF token...
$page = $client.GetStringAsync("$Base/admin/login").Result
$token = [regex]::Match($page, 'name="csrf-token" content="([^"]+)"').Groups[1].Value
$login = [System.Net.Http.HttpRequestMessage]::new('POST', "$Base/admin/api/login")
$login.Headers.Add('X-CSRF-TOKEN', $token)
$login.Content = [System.Net.Http.StringContent]::new((@{ email = $Email; password = $Password } | ConvertTo-Json), [System.Text.Encoding]::UTF8, 'application/json')
$res = $client.SendAsync($login).Result
if (-not $res.IsSuccessStatusCode) { throw "sign-in answered $([int]$res.StatusCode)" }
$null = $client.GetAsync("$Base/admin/api/schema").Result # warm up

foreach ($name in $requests.Keys) {
    $times = foreach ($i in 1..$Runs) {
        $sw = [System.Diagnostics.Stopwatch]::StartNew()
        $res = $client.GetAsync($Base + $requests[$name]).Result
        $null = $res.Content.ReadAsByteArrayAsync().Result
        $sw.Stop()
        if (-not $res.IsSuccessStatusCode) { throw "$name answered $([int]$res.StatusCode)" }
        $sw.Elapsed.TotalMilliseconds
    }
    $sorted = $times | Sort-Object
    '{0,-28} median {1,6:N1} ms   slowest {2,6:N1} ms' -f $name, $sorted[[int]($Runs / 2)], $sorted[-1]
}
