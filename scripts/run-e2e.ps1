param(
    [string]$Exe = "MailPilot-dev.exe",
    [string]$DataDir = ".e2e-data"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$exePath = Join-Path $root $Exe
if (-not (Test-Path $exePath)) {
    throw "Executable not found: $exePath. Build it first."
}
$dataPath = Join-Path $root $DataDir
$resolvedRoot = [System.IO.Path]::GetFullPath($root).TrimEnd('\')
$resolvedData = [System.IO.Path]::GetFullPath($dataPath)
if (-not $resolvedData.StartsWith($resolvedRoot + '\')) {
    throw "Refusing to remove data outside the project root: $resolvedData"
}
if (Test-Path $resolvedData) { Remove-Item -Recurse -Force $resolvedData }
$stdout = Join-Path $root ".e2e-out.txt"
$stderr = Join-Path $root ".e2e-err.txt"
Remove-Item $stdout, $stderr -Force -ErrorAction SilentlyContinue
$process = Start-Process -FilePath $exePath -ArgumentList @("--data-dir", $resolvedData, "--no-browser") -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru -WindowStyle Hidden
try {
    $url = $null
    for ($i = 0; $i -lt 60; $i++) {
        Start-Sleep -Milliseconds 500
        if (Test-Path $stdout) {
            $content = Get-Content $stdout -Raw -ErrorAction SilentlyContinue
            $match = [regex]::Match($content, 'http://127\.0\.0\.1:\d+/launch\?token=[A-Za-z0-9_\-]+')
            if ($match.Success) { $url = $match.Value; break }
        }
        if ($process.HasExited) { break }
    }
    if (-not $url) {
        $errText = if (Test-Path $stderr) { Get-Content $stderr -Raw } else { "" }
        throw "Could not obtain launch URL. stderr: $errText"
    }
    $env:E2E_LAUNCH_URL = $url
    Set-Location (Join-Path $root "frontend")
    & (Join-Path $root "frontend\node_modules\.bin\playwright.cmd") test --config=playwright.config.ts
    if ($LASTEXITCODE -ne 0) { throw "Playwright failed with exit code $LASTEXITCODE" }
}
finally {
    if (-not $process.HasExited) { Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue }
    Set-Location $root
}
