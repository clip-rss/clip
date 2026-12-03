param(
    [string]$Source = "migration-mygo/prototype/output/fixture-20261117",
    [string]$Work
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Push-Location $root
try {
    if (-not (Test-Path $Source)) {
        throw "Legacy data copy not found: $Source"
    }
    if (-not $Work) {
        $Work = Join-Path ".plan" ("phase07-perf-" + (Get-Date -Format "yyyyMMdd-HHmmss"))
    }
    New-Item -ItemType Directory -Force -Path $Work | Out-Null
    $env:GOTOOLCHAIN = "go1.27.3"
    $report = Join-Path $Work "report.json"
    go run ./migration-mygo/cmd/perf -source $Source -work (Join-Path $Work "run") | Tee-Object -FilePath $report
    if ($LASTEXITCODE -ne 0) {
        throw "Measurement failed (exit $LASTEXITCODE)"
    }
    Write-Host "Report: $report"
}
finally {
    Pop-Location
}
