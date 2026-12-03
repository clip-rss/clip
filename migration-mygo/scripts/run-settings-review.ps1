param([string]$DataDirectory = '',[switch]$Smoke,[switch]$ReviewNotification)
$ErrorActionPreference = 'Stop'
$settingsRepo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$settingsPlan = Join-Path $settingsRepo '.plan'
[void][IO.Directory]::CreateDirectory($settingsPlan)
if (-not $DataDirectory) { $DataDirectory = Join-Path $settingsPlan ('phase06-manual-'+[guid]::NewGuid().ToString('N')) }
$settingsData = [IO.Path]::GetFullPath($DataDirectory)
if (-not $settingsData.StartsWith($settingsPlan+[IO.Path]::DirectorySeparatorChar,[StringComparison]::OrdinalIgnoreCase)) { throw 'Review profile must be inside repository .plan' }
$settingsSource = Join-Path $settingsRepo 'bin/mygo/clip-phase06.exe'
$settingsFixture = Join-Path $settingsRepo 'bin/mygo/clip-review-fixture.exe'
$desktopFixture = Join-Path $settingsRepo 'bin/mygo/clip-desktop-review-fixture.exe'
foreach ($file in @($settingsSource,$settingsFixture,$desktopFixture)) { if (-not (Test-Path -LiteralPath $file)) { throw "Build review files first: $file" } }
$settingsAppDirectory = Join-Path $settingsData 'review-app'
$settingsBinary = Join-Path $settingsAppDirectory 'clip.exe'
$settingsExisting = Test-Path -LiteralPath $settingsData
if ($settingsExisting) {
  if (-not (Test-Path -LiteralPath (Join-Path $settingsData 'PHASE06_REVIEW.txt')) -or -not (Test-Path -LiteralPath $settingsBinary)) { throw 'Existing directory is not a phase06 review profile' }
} else {
  & $settingsFixture -out $settingsData -reader
  if ($LASTEXITCODE -ne 0) { throw 'Profile creation failed' }
  [void][IO.Directory]::CreateDirectory($settingsAppDirectory)
  Copy-Item -LiteralPath $settingsSource -Destination $settingsBinary
}
$desktopLog = Join-Path $settingsData ('server-'+[guid]::NewGuid().ToString('N')+'.log')
$desktopError = $desktopLog+'.err'
$desktopServer = Start-Process -FilePath $desktopFixture -ArgumentList @('-binary',('"'+$settingsSource+'"')) -WindowStyle Hidden -RedirectStandardOutput $desktopLog -RedirectStandardError $desktopError -PassThru
try {
  $origin = ''
  $deadline = [DateTime]::UtcNow.AddSeconds(12)
  do {
    if ($desktopServer.HasExited) { throw (Get-Content -Raw -Encoding UTF8 $desktopError) }
    $serverText = Get-Content -Raw -Encoding UTF8 $desktopLog
    if ($serverText -match 'Desktop review: (http://127\.0\.0\.1:\d+)') { $origin=$Matches[1] }
    if (-not $origin) { Start-Sleep -Milliseconds 100 }
  } while (-not $origin -and [DateTime]::UtcNow -lt $deadline)
  if (-not $origin) { throw 'Desktop fixture did not start' }
  [IO.File]::WriteAllText((Join-Path $settingsData 'PHASE06_REVIEW.txt'),$origin)
  Write-Host "Profile: $settingsData"
  Write-Host "Fixture: $origin"
  Write-Host 'Update fixture reports 0.10.0 and serves the same review binary; no release is published.'
  $arguments = @('-data-dir',('"'+$settingsData+'"'),'-review-origin',$origin)
  if ($ReviewNotification) { $arguments += @('-review-notification-id','1') }
  $windowStyle = 'Normal'
  if ($Smoke) { $arguments += '-smoke-children'; $windowStyle='Hidden' }
  $settingsApp = Start-Process -FilePath $settingsBinary -ArgumentList $arguments -WindowStyle $windowStyle -PassThru
  $settingsApp.WaitForExit()
  if ($settingsApp.ExitCode -ne 0) { throw "Review app exited with $($settingsApp.ExitCode)" }
  if (-not $Smoke) {
    Write-Host 'For notification cold-start or update restart, keep this fixture running until the restarted window is closed.'
    Write-Host 'Press Enter to stop the local fixture.'
    [void](Read-Host)
  }
} finally { if (-not $desktopServer.HasExited) { Stop-Process -Id $desktopServer.Id } }
