param(
  [string]$DataDirectory = '',
  [switch]$Smoke
)
$ErrorActionPreference = 'Stop'
$readerRepo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$readerPlan = Join-Path $readerRepo '.plan'
[void][IO.Directory]::CreateDirectory($readerPlan)
if (-not $DataDirectory) { $DataDirectory = Join-Path $readerPlan ('phase05-manual-' + [guid]::NewGuid().ToString('N')) }
$readerData = [IO.Path]::GetFullPath($DataDirectory)
if (-not $readerData.StartsWith($readerPlan + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
  throw 'Reader review profiles must be inside this repository .plan directory'
}
$readerBinary = Join-Path $readerRepo 'bin/mygo/clip-phase05.exe'
$readerHelper = Join-Path $readerRepo 'bin/mygo/clip-reader-review-fixture.exe'
if (-not (Test-Path -LiteralPath $readerBinary) -or -not (Test-Path -LiteralPath $readerHelper)) {
  throw 'Build the phase05 executable and clip-reader-review-fixture helper first; see phase-05-review.md'
}
$readerOriginFile = Join-Path $readerData 'REVIEW_ORIGIN.txt'
$readerListen = '127.0.0.1:0'
$readerExisting = Test-Path -LiteralPath $readerData
if ($readerExisting) {
  if (-not (Test-Path -LiteralPath $readerOriginFile) -or -not (Test-Path -LiteralPath (Join-Path $readerData 'clip.db'))) {
    throw 'Existing directory is not a profile created by this review launcher'
  }
  $readerPreviousOrigin = [Uri]([IO.File]::ReadAllText($readerOriginFile).Trim())
  if ($readerPreviousOrigin.Host -ne '127.0.0.1') { throw 'Invalid review server origin' }
  $readerListen = '127.0.0.1:' + $readerPreviousOrigin.Port
}
$readerRunID = [guid]::NewGuid().ToString('N')
$readerLog = Join-Path $readerPlan ("phase05-server-$readerRunID.log")
$readerErrorLog = Join-Path $readerPlan ("phase05-server-$readerRunID.err.log")
$readerServer = Start-Process -FilePath $readerHelper -WorkingDirectory $readerRepo -ArgumentList @('-serve',$readerListen) -WindowStyle Hidden -RedirectStandardOutput $readerLog -RedirectStandardError $readerErrorLog -PassThru
try {
  $readerOrigin = ''
  $readerDeadline = [DateTime]::UtcNow.AddSeconds(10)
  do {
    if ($readerServer.HasExited) { throw ([IO.File]::ReadAllText($readerErrorLog)) }
    if (Test-Path -LiteralPath $readerLog) {
      $readerOutput = Get-Content -Raw -Encoding UTF8 -LiteralPath $readerLog
      if ($readerOutput -match 'Review control: (http://127\.0\.0\.1:\d+)/') { $readerOrigin = $Matches[1] }
    }
    if (-not $readerOrigin) { Start-Sleep -Milliseconds 100 }
  } while (-not $readerOrigin -and [DateTime]::UtcNow -lt $readerDeadline)
  if (-not $readerOrigin) { throw 'Review server did not start' }
  if (-not $readerExisting) {
    Push-Location $readerRepo
    try {
      & $readerHelper -reader -reader-origin $readerOrigin -out $readerData
      if ($LASTEXITCODE -ne 0) { throw 'Reader fixture creation failed' }
    } finally { Pop-Location }
    [IO.File]::WriteAllText($readerOriginFile,$readerOrigin)
  }
  Write-Host "Profile: $readerData"
  Write-Host "Media: $readerOrigin"
  $readerArguments = @('-data-dir',('"' + $readerData + '"'))
  $readerWindowStyle = 'Normal'
  if ($Smoke) { $readerArguments += '-smoke'; $readerWindowStyle = 'Hidden' }
  $readerApp = Start-Process -FilePath $readerBinary -WorkingDirectory $readerRepo -ArgumentList $readerArguments -WindowStyle $readerWindowStyle -PassThru
  $readerApp.WaitForExit()
  if ($readerApp.ExitCode -ne 0) { throw "Reader exited with code $($readerApp.ExitCode)" }
} finally {
  if (-not $readerServer.HasExited) { Stop-Process -Id $readerServer.Id }
}
