param(
    [string]$Zip = "dist\MailPilot-0.1.0-dev-windows-x64-portable.zip",
    [string]$WorkDir = ".release-smoke"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$zipPath = (Resolve-Path $Zip).Path
$work = Join-Path $root $WorkDir
$resolvedRoot = [System.IO.Path]::GetFullPath($root).TrimEnd('\')
$resolvedWork = [System.IO.Path]::GetFullPath($work)
if (-not $resolvedWork.StartsWith($resolvedRoot + '\')) {
    throw "Refusing to use work dir outside the project root: $resolvedWork"
}
if (Test-Path $resolvedWork) {
    Remove-Item -Recurse -Force $resolvedWork
}
New-Item -ItemType Directory -Path $resolvedWork | Out-Null
try {
    Expand-Archive -Path $zipPath -DestinationPath $resolvedWork -Force
    $exe = Get-ChildItem $resolvedWork -Recurse -Filter "MailPilot.exe" | Select-Object -First 1
    if (-not $exe) { throw "MailPilot.exe not found in $zipPath" }
    $data = Join-Path $resolvedWork "data"
    $stdout = Join-Path $resolvedWork "stdout.txt"
    $stderr = Join-Path $resolvedWork "stderr.txt"
    $process = Start-Process -FilePath $exe.FullName -ArgumentList @("--data-dir", $data, "--no-browser", "--demo") -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru -WindowStyle Hidden
    try {
        $runtime = $null
        for ($i = 0; $i -lt 80; $i++) {
            Start-Sleep -Milliseconds 250
            $runtimeFile = Join-Path $data "runtime.json"
            if (Test-Path $runtimeFile) {
                $runtime = Get-Content $runtimeFile -Raw | ConvertFrom-Json
                break
            }
            if ($process.HasExited) { break }
        }
        if (-not $runtime) {
            $errorText = if (Test-Path $stderr) { Get-Content $stderr -Raw } else { "" }
            throw "Application did not start. stderr: $errorText"
        }
        $health = Invoke-RestMethod "http://127.0.0.1:$($runtime.port)/api/health" -TimeoutSec 10
        if ($health.status -ne "ok") { throw "health status = $($health.status)" }
        $log = if (Test-Path $stderr) { Get-Content $stderr -Raw } else { "" }
        if ($log -notmatch "demo data ready") { throw "Demo seeding did not complete" }
        if ($log -notmatch "database migration applied") { throw "No migration log found" }
        [pscustomobject]@{
            Exe = $exe.FullName
            Port = $runtime.port
            Version = $health.version
            Status = $health.status
            DemoSeed = "ready"
            ZipSha256 = (Get-FileHash -Algorithm SHA256 $zipPath).Hash.ToLower()
        } | Format-List
    }
    finally {
        if (-not $process.HasExited) { Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue }
        Start-Sleep -Milliseconds 400
    }
}
finally {
    Set-Location $root
    if (Test-Path $resolvedWork) { Remove-Item -Recurse -Force $resolvedWork -ErrorAction SilentlyContinue }
}
