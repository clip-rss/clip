param(
    [string]$Source = "migration-mygo/prototype/output/fixture-20261117",
    [string]$Work
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Push-Location $root
try {
    if (-not (Test-Path $Source)) {
        throw "Legacy data copy not found: $Source. Run migration-mygo/prototype/cmd/fixture first."
    }
    if (-not $Work) {
        $Work = Join-Path ".plan" ("phase07-upgrade-drill-" + (Get-Date -Format "yyyyMMdd-HHmmss"))
    }
    New-Item -ItemType Directory -Force -Path $Work | Out-Null
    $env:GOTOOLCHAIN = "go1.27.3"
    $report = Join-Path $Work "report.json"
    Write-Host "Source: $Source"
    Write-Host "Work:   $Work"
    Write-Host "Report: $report"
    go run ./migration-mygo/cmd/upgrade-drill -source $Source -work (Join-Path $Work "run") -report $report
    if ($LASTEXITCODE -ne 0) {
        throw "Upgrade drill failed (exit $LASTEXITCODE). See $report"
    }
}
finally {
    Pop-Location
}
