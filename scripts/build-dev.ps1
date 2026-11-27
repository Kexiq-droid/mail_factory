param(
    [string]$Version = "0.1.0-dev",
    [switch]$SkipFrontend
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$go = "go"
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { $go = Join-Path $root ".tools\go\bin\go.exe" }
$npm = "npm.cmd"
if (Test-Path "D:\Programs\npm.cmd") { $npm = "D:\Programs\npm.cmd" }
if (-not $SkipFrontend) {
    Push-Location frontend
    & cmd /c "$npm run build 2>&1"
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed" }
    Pop-Location
}
$commit = "unknown"
try { $commit = (git rev-parse --short HEAD 2>$null) } catch {}
$ldflags = "-s -w -X github.com/mailpilot-app/mailpilot/internal/config.Version=$Version -X github.com/mailpilot-app/mailpilot/internal/config.Commit=$commit"
& $go build -trimpath -buildvcs=false -ldflags $ldflags -o MailPilot-dev.exe ./cmd/mailpilot
if ($LASTEXITCODE -ne 0) { throw "Go build failed" }
Write-Host "Development build ready: MailPilot-dev.exe"
