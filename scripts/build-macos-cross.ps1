param(
    [string]$Version = "0.1.0-dev"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$go = "go"
if (-not (Get-Command $go -ErrorAction SilentlyContinue) -and (Test-Path ".tools\go\bin\go.exe")) {
    $go = (Resolve-Path ".tools\go\bin\go.exe").Path
}
if (-not (Get-Command $go -ErrorAction SilentlyContinue) -and -not (Test-Path $go)) {
    throw "Go is required to build the macOS app"
}

$npm = "npm.cmd"
if (-not (Get-Command $npm -ErrorAction SilentlyContinue) -and (Test-Path "D:\Programs\npm.cmd")) {
    $npm = "D:\Programs\npm.cmd"
}
if (Get-Command $npm -ErrorAction SilentlyContinue) {
    & $npm --prefix frontend run build
    if ($LASTEXITCODE -ne 0) { throw "frontend build failed" }
} elseif (Test-Path "D:\Programs\npm.cmd") {
    & "D:\Programs\npm.cmd" --prefix frontend run build
    if ($LASTEXITCODE -ne 0) { throw "frontend build failed" }
} else {
    throw "npm is required to build the embedded frontend"
}

$commit = (git rev-parse --short HEAD 2>$null)
if (-not $commit) { $commit = "unknown" }
$ldflags = "-s -w -X github.com/mailpilot-app/mailpilot/internal/config.Version=$Version -X github.com/mailpilot-app/mailpilot/internal/config.Commit=$commit"

$oldGoos = $env:GOOS
$oldGoarch = $env:GOARCH
$oldCgo = $env:CGO_ENABLED
try {
    New-Item -ItemType Directory -Force dist | Out-Null
    foreach ($arch in @("arm64", "amd64")) {
        $env:GOOS = "darwin"
        $env:GOARCH = $arch
        $env:CGO_ENABLED = "0"
        $binary = "dist\MailPilot-$arch"
        & $go build -trimpath -buildvcs=false -ldflags $ldflags -o $binary ./cmd/mailpilot
        if ($LASTEXITCODE -ne 0) { throw "darwin/$arch build failed" }
        $app = "dist\MailPilot-$arch.app"
        if (Test-Path $app) { Remove-Item -Recurse -Force $app }
        New-Item -ItemType Directory -Force "$app\Contents\MacOS" | Out-Null
        New-Item -ItemType Directory -Force "$app\Contents\Resources" | Out-Null
        Copy-Item $binary "$app\Contents\MacOS\MailPilot"
        if (Test-Path "assets\MailPilot.icns") {
            Copy-Item "assets\MailPilot.icns" "$app\Contents\Resources\MailPilot.icns"
        }
        $plist = @"
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>MailPilot</string>
  <key>CFBundleDisplayName</key><string>MailPilot</string>
  <key>CFBundleIdentifier</key><string>app.mailpilot.local</string>
  <key>CFBundleVersion</key><string>$Version</string>
  <key>CFBundleShortVersionString</key><string>$Version</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleExecutable</key><string>MailPilot</string>
  <key>CFBundleIconFile</key><string>MailPilot</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>LSApplicationCategoryType</key><string>public.app-category.productivity</string>
</dict></plist>
"@
        Set-Content -LiteralPath "$app\Contents\Info.plist" -Value $plist -Encoding utf8
        $zip = "dist\MailPilot-$Version-$arch-cross.zip"
        if (Test-Path $zip) { Remove-Item -Force $zip }
        Add-Type -AssemblyName System.IO.Compression
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $archive = [System.IO.Compression.ZipFile]::Open($zip, [System.IO.Compression.ZipArchiveMode]::Create)
        try {
            $appRoot = (Resolve-Path $app).Path.TrimEnd('\')
            foreach ($file in Get-ChildItem $app -Recurse -File) {
                $relative = $file.FullName.Substring($appRoot.Length + 1).Replace('\', '/')
                $entry = $archive.CreateEntry("MailPilot-$arch.app/$relative")
                $entry.LastWriteTime = $file.LastWriteTime
                if ($relative -eq "Contents/MacOS/MailPilot") {
                    $entry.ExternalAttributes = 0x81ED0000
                } else {
                    $entry.ExternalAttributes = 0x81A40000
                }
                $input = $file.OpenRead()
                $output = $entry.Open()
                try { $input.CopyTo($output) } finally { $output.Dispose(); $input.Dispose() }
            }
        }
        finally {
            $archive.Dispose()
        }
        Write-Host "Built cross-compiled macOS $arch bundle: $zip"
    }
}
finally {
    $env:GOOS = $oldGoos
    $env:GOARCH = $oldGoarch
    $env:CGO_ENABLED = $oldCgo
}
Write-Host "Cross-compiled bundles are unsigned and were not executed on macOS."
exit 0
