# Serves Filament for the benchmark on http://127.0.0.1:8002/admin: four
# php-cgi workers with opcache (a PHP-FPM pool on Linux) behind nginx.
# Ctrl+C stops it; the workers and nginx stop with it.
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$php = 'D:\php3'
$nginx = 'C:\Program Files\Herd\resources\app.asar.unpacked\resources\bin\nginx\nginx.exe'

$env:PHP_FCGI_MAX_REQUESTS = '0'
$workers = foreach ($port in 9101..9104) {
    Start-Process -FilePath "$php\php-cgi.exe" -ArgumentList @(
        '-b', "127.0.0.1:$port",
        '-d', 'opcache.enable=1', '-d', 'opcache.memory_consumption=256',
        '-d', 'opcache.max_accelerated_files=20000', '-d', 'opcache.validate_timestamps=0',
        '-d', 'realpath_cache_size=4096K', '-d', 'memory_limit=256M'
    ) -NoNewWindow -PassThru
}
$server = Start-Process -FilePath $nginx -ArgumentList @('-p', "$root\nginx\", '-c', "$root\nginx\nginx.conf") -NoNewWindow -PassThru
Write-Host "Filament: http://127.0.0.1:8002/admin  (php-cgi $($workers.Id -join ', '), nginx $($server.Id))"
try {
    while ($true) { Start-Sleep -Seconds 1 }
} finally {
    & $nginx -p "$root\nginx\" -c "$root\nginx\nginx.conf" -s stop
    $workers | Stop-Process -Force -ErrorAction SilentlyContinue
}
