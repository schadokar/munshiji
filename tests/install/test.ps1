# Tests install.ps1 against a locally built dist\ (run `make release-local VERSION=v0.0.0-ci` first).
# Usage: powershell -File tests\install\test.ps1   (from the repo root)
$ErrorActionPreference = 'Stop'
$root = (Get-Location).Path
$tag = 'v0.0.0-ci'
$v2 = 'v0.0.0-ci2'
function Fail($m) { Write-Host "FAIL: $m"; exit 1 }
function Ok($m) { Write-Host "ok   $m" }

$work = Join-Path ([IO.Path]::GetTempPath()) ('mtest-' + [Guid]::NewGuid().ToString('N'))
$dl = "$work\srv\releases\download"
New-Item -ItemType Directory -Force -Path $dl, "$work\tmp" | Out-Null
Copy-Item -Recurse dist "$dl\$tag"

# A second release for the upgrade check.
$n2 = "munshiji_${v2}_windows_amd64"
New-Item -ItemType Directory -Force -Path "$work\stage\$n2", "$dl\$v2" | Out-Null
go build -ldflags "-X github.com/schadokar/munshiji/internal/version.Version=$v2" -o "$work\stage\$n2\munshiji.exe" ./cmd/munshiji
if ($LASTEXITCODE -ne 0) { Fail 'go build' }
Compress-Archive -Path "$work\stage\$n2" -DestinationPath "$dl\$v2\$n2.zip"
"$((Get-FileHash "$dl\$v2\$n2.zip").Hash.ToLower())  $n2.zip" | Set-Content -Encoding ASCII "$dl\$v2\checksums.txt"

# A tampered copy of the first release: one byte appended, checksums unchanged.
$bad = "$dl\v0.0.0-bad"
Copy-Item -Recurse "$dl\$tag" $bad
Rename-Item "$bad\munshiji_${tag}_windows_amd64.zip" 'munshiji_v0.0.0-bad_windows_amd64.zip'
(Get-Content "$bad\checksums.txt") -replace $tag, 'v0.0.0-bad' | Set-Content -Encoding ASCII "$bad\checksums.txt"
$fs = [IO.File]::Open("$bad\munshiji_v0.0.0-bad_windows_amd64.zip", 'Append'); $fs.WriteByte(120); $fs.Close()

$port = 18080
$srv = Start-Process python -ArgumentList '-m', 'http.server', $port, '--bind', '127.0.0.1', '--directory', "$work\srv" -PassThru -WindowStyle Hidden
Start-Sleep -Seconds 2

$env:MUNSHIJI_BASE_URL = "http://127.0.0.1:$port/releases"
$env:TEMP = "$work\tmp"; $env:TMP = "$work\tmp"
$exe = "$env:LOCALAPPDATA\Programs\munshiji\munshiji.exe"
$dir = Split-Path $exe

# Runs install.ps1 in a fresh powershell; returns exit code and output.
function Install($version) {
    if ($version) { $env:MUNSHIJI_VERSION = $version } else { Remove-Item Env:MUNSHIJI_VERSION -ErrorAction SilentlyContinue }
    $ErrorActionPreference = 'Continue'
    $out = & powershell -NoProfile -ExecutionPolicy Bypass -File "$root\install.ps1" 2>&1 | Out-String
    $code = $LASTEXITCODE
    $ErrorActionPreference = 'Stop'
    return @{ Code = $code; Out = $out }
}

try {
    New-Item -ItemType Directory -Force -Path "$env:APPDATA\munshiji" | Out-Null
    'keep' | Set-Content "$env:APPDATA\munshiji\marker"

    # T-48.3 install
    $r = Install $tag
    if ($r.Code -ne 0) { Fail "install: $($r.Out)" }
    if ((& $exe version | Select-Object -First 1) -notlike "$tag *") { Fail "installed version: $(& $exe version)" }
    Ok 'T-48.3 install'

    # T-48.4 tampered archive
    $before = (Get-FileHash $exe).Hash
    $r = Install 'v0.0.0-bad'
    if ($r.Code -eq 0) { Fail 'tampered install succeeded' }
    if ($r.Out -notmatch 'Checksum mismatch') { Fail "no mismatch message: $($r.Out)" }
    if ((Get-FileHash $exe).Hash -ne $before) { Fail 'binary changed' }
    if (Get-ChildItem "$work\tmp") { Fail 'temp files left' }
    if ((Get-ChildItem $dir).Count -ne 1) { Fail 'stray files in install dir' }
    Ok 'T-48.4 tampered archive'

    # T-48.5 upgrade keeps data; T-48.6 PATH entry once
    $r = Install $v2
    if ($r.Code -ne 0) { Fail "upgrade: $($r.Out)" }
    if ((& $exe version | Select-Object -First 1) -notlike "$v2 *") { Fail 'not upgraded' }
    if ((Get-Content "$env:APPDATA\munshiji\marker") -ne 'keep') { Fail 'data marker lost' }
    Ok 'T-48.5 upgrade'
    $n = (([Environment]::GetEnvironmentVariable('Path', 'User')) -split ';' | Where-Object { $_ -eq $dir }).Count
    if ($n -ne 1) { Fail "install dir in user PATH $n times" }
    Ok 'T-48.6 PATH once'

    # T-48.7 no version, redirect fails
    $env:MUNSHIJI_BASE_URL = 'http://127.0.0.1:1'
    $r = Install $null
    if ($r.Code -eq 0 -or $r.Out -notmatch 'MUNSHIJI_VERSION') { Fail "redirect failure: $($r.Out)" }
    Ok 'T-48.7 redirect failure'
} finally {
    Stop-Process -Id $srv.Id -Force -ErrorAction SilentlyContinue
}
# T-48.7 leaves the failed install's code in $LASTEXITCODE, which the runner would report as the script's.
exit 0
