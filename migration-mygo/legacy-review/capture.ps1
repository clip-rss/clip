param([string]$OutputDirectory = 'screenshot/phase04a/component-comparison', [string]$Chrome = 'C:/Program Files/Google/Chrome/Application/chrome.exe', [ValidateSet('shell', 'subscription', 'edit', 'info', 'delete', 'inline-new', 'category-selected', 'category-warning', 'category-full', 'history', 'search', 'loading', 'empty', 'empty-unread', 'empty-search', 'summary', 'filter-menu', 'batch-menu', 'sort-menu', 'add-menu', 'feed-menu', 'feed-menu-danger', 'reader')][string]$Screen = 'shell', [ValidateSet('idle', 'detected', 'duplicate', 'error')][string]$State = 'idle')
$ErrorActionPreference = 'Stop'
$clipReviewOutput = [IO.Path]::GetFullPath($OutputDirectory)
[void][IO.Directory]::CreateDirectory($clipReviewOutput)
$clipReviewProfile = Join-Path ([IO.Path]::GetFullPath('.plan')) 'legacy-component-capture-profile'
foreach ($clipReviewTheme in @('light', 'dark')) {
  foreach ($clipReviewSize in @(@(800,600), @(1200,800), @(1600,900))) {
    $clipReviewWidth = $clipReviewSize[0]
    $clipReviewHeight = $clipReviewSize[1]
    $clipReviewImage = Join-Path $clipReviewOutput "legacy-$clipReviewTheme-$clipReviewWidth`x$clipReviewHeight.png"
    $clipReviewURL = "http://127.0.0.1:9246/migration-mygo/legacy-review/index.html?theme=$clipReviewTheme&language=zh&screen=$Screen&state=$State"
    $clipReviewArguments = @('--headless', '--disable-gpu', '--no-first-run', '--no-default-browser-check', '--force-device-scale-factor=1', "--user-data-dir=`"$clipReviewProfile`"", "--window-size=$clipReviewWidth,$clipReviewHeight", '--virtual-time-budget=5000', "--screenshot=`"$clipReviewImage`"", "`"$clipReviewURL`"")
    $clipReviewProcess = Start-Process -FilePath $Chrome -ArgumentList $clipReviewArguments -WindowStyle Hidden -Wait -PassThru
    if ($clipReviewProcess.ExitCode -ne 0 -or -not (Test-Path -LiteralPath $clipReviewImage)) { throw "Capture failed: $clipReviewImage" }
  }
}
@{Renderer='Chrome headless'; BrowserVersion=(Get-Item -LiteralPath $Chrome).VersionInfo.FileVersion; DeviceScaleFactor=1; Language='zh'; Screen=$Screen; State=$State; CapturedAt=[DateTimeOffset]::Now.ToString('o'); Warning='Synthetic legacy component rendering; not a Wails desktop or Windows DPI acceptance capture'} | ConvertTo-Json | Set-Content -Encoding utf8 -LiteralPath (Join-Path $clipReviewOutput 'legacy-metadata.json')




