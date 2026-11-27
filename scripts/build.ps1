param(
    [string]$Version = "0.1.0-dev",
    [switch]$SkipFrontend,
    [switch]$SkipInstaller
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$go = "go"
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $portable = Join-Path $root ".tools\go\bin\go.exe"
    if (Test-Path $portable) { $go = $portable } else { throw "Go is not installed. Place the portable toolchain in .tools\\go or install Go." }
}
$npm = "npm.cmd"
if (Test-Path "D:\Programs\npm.cmd") { $npm = "D:\Programs\npm.cmd" }

if (-not (Test-Path "frontend\node_modules")) {
    Push-Location frontend
    & $npm install --no-audit --no-fund
    Pop-Location
}
if (-not $SkipFrontend) {
    Push-Location frontend
    & cmd /c "$npm run build 2>&1"
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed" }
    Pop-Location
}

$commit = "unknown"
try { $commit = (git rev-parse --short HEAD 2>$null) } catch {}
$buildTime = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")
$dist = Join-Path $root "dist\MailPilot-$Version-windows-x64"
if (Test-Path $dist) { Remove-Item -Recurse -Force $dist }
New-Item -ItemType Directory -Force -Path $dist | Out-Null
$ldflags = "-H windowsgui -s -w -X github.com/mailpilot-app/mailpilot/internal/config.Version=$Version -X github.com/mailpilot-app/mailpilot/internal/config.Commit=$commit -X github.com/mailpilot-app/mailpilot/internal/config.BuildTime=$buildTime"
& $go build -trimpath -buildvcs=false -ldflags $ldflags -o (Join-Path $dist "MailPilot.exe") ./cmd/mailpilot
if ($LASTEXITCODE -ne 0) { throw "Go build failed" }

Copy-Item README.md, VERSION -Destination $dist -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path (Join-Path $dist "docs") | Out-Null
Copy-Item docs\*.md -Destination (Join-Path $dist "docs") -ErrorAction SilentlyContinue
Copy-Item assets\icon-256.png -Destination (Join-Path $dist "MailPilot.png") -ErrorAction SilentlyContinue
$exe = Join-Path $dist "MailPilot.exe"
$hash = (Get-FileHash -Algorithm SHA256 $exe).Hash.ToLower()
Set-Content -Path (Join-Path $dist "SHA256.txt") -Value "$hash  MailPilot.exe" -Encoding ascii

$zip = Join-Path $root "dist\MailPilot-$Version-windows-x64-portable.zip"
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path (Join-Path $dist "*") -DestinationPath $zip -CompressionLevel Optimal
$zipHash = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
Set-Content -Path "$zip.sha256" -Value "$zipHash  $(Split-Path $zip -Leaf)" -Encoding ascii

if (-not $SkipInstaller -and (Get-Command makensis -ErrorAction SilentlyContinue)) {
    & makensis /DVERSION=$Version /DSOURCE=$dist /DOUTPUT="$(Join-Path $root "dist\MailPilot-$Version-setup.exe")" scripts\installer.nsi
    if ($LASTEXITCODE -ne 0) { throw "Installer build failed" }
} else {
    Write-Host "Installer skipped: makensis is not installed. Portable build is ready."
}

Write-Host "Built: $exe"
Write-Host "Portable: $zip"
Write-Host "SHA256: $hash"
