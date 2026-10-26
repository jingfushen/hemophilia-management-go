[CmdletBinding()]
param(
    [int]$Port = 18080,
    [switch]$SkipTests
)

$ErrorActionPreference = 'Stop'
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$goCommand = Get-Command go -ErrorAction SilentlyContinue
if (-not $goCommand) {
    # This machine keeps its Go toolchain outside PATH: project-start/.tooling/go.
    $bundledGo = Join-Path (Split-Path $repoRoot -Parent) '.tooling\go\bin\go.exe'
    if (Test-Path -LiteralPath $bundledGo) {
        $goCommand = Get-Item -LiteralPath $bundledGo
    }
}
if (-not $goCommand) {
    throw 'Go 1.22+ is required. Install Go and ensure go.exe is on PATH, or keep the bundled .tooling/go toolchain.'
}

if ($Port -lt 1 -or $Port -gt 65535) {
    throw "Port must be between 1 and 65535: $Port"
}

Push-Location $repoRoot
$serverProcess = $null
$logDirectory = $null
try {
    if (-not $SkipTests) {
        Write-Host 'Running go test ./...'
        & $goCommand.Source test ./...
        if ($LASTEXITCODE -ne 0) {
            throw "go test failed with exit code $LASTEXITCODE"
        }
    }

    # These values are process-local smoke settings, never production secrets.
    $env:HTTP_ADDR = "127.0.0.1:$Port"
    $env:STATIC_ROOT = $repoRoot
    $env:UPLOAD_ROOT = Join-Path $repoRoot 'uploads'
    $env:DB_DSN = ''
    $env:AUTH_SECRET = 'smoke-only-secret-do-not-use-in-production'

    $logDirectory = Join-Path ([System.IO.Path]::GetTempPath()) ('hemophilia-go-smoke-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $logDirectory -Force | Out-Null
    $stdoutPath = Join-Path $logDirectory 'server.stdout.log'
    $stderrPath = Join-Path $logDirectory 'server.stderr.log'

    Write-Host "Starting server on $($env:HTTP_ADDR)"
    $serverProcess = Start-Process -FilePath $goCommand.Source `
        -ArgumentList @('run', './cmd/server') `
        -WorkingDirectory $repoRoot `
        -WindowStyle Hidden `
        -RedirectStandardOutput $stdoutPath `
        -RedirectStandardError $stderrPath `
        -PassThru

    $baseUrl = "http://$($env:HTTP_ADDR)"
    $healthy = $false
    for ($attempt = 1; $attempt -le 30; $attempt++) {
        if ($serverProcess.HasExited) {
            $stderr = if (Test-Path -LiteralPath $stderrPath) { Get-Content -LiteralPath $stderrPath -Raw } else { '' }
            throw "server exited before health check (exit code $($serverProcess.ExitCode)): $stderr"
        }
        try {
            $health = Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/healthz" -TimeoutSec 2
            if ($health.StatusCode -eq 200) {
                $healthy = $true
                break
            }
        } catch {
            Start-Sleep -Milliseconds 250
        }
    }
    if (-not $healthy) {
        throw 'health check did not become ready within 30 attempts'
    }

    $home = Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/index.html" -TimeoutSec 5
    if ($home.StatusCode -ne 200 -or $home.Content -notmatch '血友病') {
        throw 'static home page smoke check failed'
    }

    Write-Host 'Smoke checks passed: /healthz and /index.html'
} finally {
    if ($serverProcess -and -not $serverProcess.HasExited) {
        Stop-Process -Id $serverProcess.Id -Force
        $serverProcess.WaitForExit()
    }
    if ($logDirectory -and (Test-Path -LiteralPath $logDirectory)) {
        Remove-Item -LiteralPath $logDirectory -Recurse -Force
    }
    Pop-Location
}
