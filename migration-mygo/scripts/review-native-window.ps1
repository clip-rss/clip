param(
  [string]$Binary = (Join-Path $PSScriptRoot '../../bin/mygo/clip-phase04a.exe'),
  [Parameter(Mandatory = $true)][string]$OutputDirectory,
  [string]$FeedURL = '',
  [switch]$RequireForeground
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ClipReviewNative {
  public delegate bool Callback(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern bool EnumWindows(Callback c, IntPtr l);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint p);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern int GetWindowText(IntPtr h, System.Text.StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int command);
  public static IntPtr Find(int process) {
    IntPtr found=IntPtr.Zero;
    EnumWindows((h,l)=>{ uint p; GetWindowThreadProcessId(h,out p);
      if(p==(uint)process){ var s=new System.Text.StringBuilder(256); GetWindowText(h,s,256);
        if(s.ToString()=="Clip"){found=h;return false;}}
      return true; },IntPtr.Zero);
    return found;
  }
  [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int width, int height, bool repaint);
  [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern IntPtr SetThreadDpiAwarenessContext(IntPtr context);
}
'@
$clipReviewRepository = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$clipReviewBinary = (Resolve-Path -LiteralPath $Binary).Path
$clipReviewOutput = [IO.Path]::GetFullPath($OutputDirectory)
if (Test-Path -LiteralPath $clipReviewOutput) { throw 'Use a new output directory to preserve previous evidence' }
[void][IO.Directory]::CreateDirectory($clipReviewOutput)
$clipReviewData = Join-Path $clipReviewRepository ('.plan/phase04a-window-' + [guid]::NewGuid().ToString('N'))
Push-Location $clipReviewRepository
try {
  & go run ./migration-mygo/cmd/review-fixture -out $clipReviewData
  if ($LASTEXITCODE -ne 0) { throw 'Isolated fixture generation failed' }
} finally { Pop-Location }
$clipReviewCatalogs = @{}
foreach ($language in @('zh', 'zh-TW', 'en')) {
  $clipReviewCatalogs[$language] = Get-Content -Raw -Encoding UTF8 (Join-Path $clipReviewRepository "internal/i18n/catalog/locales/$language.json") | ConvertFrom-Json
}
$clipReviewResults = [Collections.Generic.List[object]]::new()
$clipReviewLanguage = 'zh'
$clipReviewProcess = Start-Process -FilePath $clipReviewBinary -ArgumentList @('-data-dir', ('"' + $clipReviewData + '"')) -WindowStyle Hidden -PassThru
$clipReviewWindow = $null
$clipReviewHandle = [IntPtr]::Zero
function Find-ReviewNode([string]$Name) {
  $clipReviewWindow.FindFirst([System.Windows.Automation.TreeScope]::Descendants,
    [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty, $Name))
}
function Invoke-ReviewNode([string]$Name) {
  $nodes = $clipReviewWindow.FindAll([System.Windows.Automation.TreeScope]::Descendants,
    [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty, $Name))
  foreach ($node in $nodes) {
    $pattern = $null
    if ($node.Current.IsEnabled -and $node.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern, [ref]$pattern)) {
      ([System.Windows.Automation.InvokePattern]$pattern).Invoke()
      Start-Sleep -Milliseconds 250
      return
    }
  }
  throw "Missing or disabled UIA action: $Name"
}
function Wait-ReviewAction([string]$Name) {
  $deadline = [DateTime]::UtcNow.AddSeconds(10)
  do {
    $nodes = $clipReviewWindow.FindAll([System.Windows.Automation.TreeScope]::Descendants,
      [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty, $Name))
    foreach ($node in $nodes) {
      $pattern = $null
      if ($node.Current.IsEnabled -and ($node.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern, [ref]$pattern) -or $node.TryGetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern, [ref]$pattern))) { return }
    }
    Start-Sleep -Milliseconds 100
  } while ([DateTime]::UtcNow -lt $deadline)
  throw "UIA action did not become available: $Name"
}
function Set-ReviewValue([string]$Name, [string]$Value) {
  $nodes = $clipReviewWindow.FindAll([System.Windows.Automation.TreeScope]::Descendants,
    [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty, $Name))
  foreach ($node in $nodes) {
    $pattern = $null
    if ($node.Current.IsEnabled -and $node.TryGetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern, [ref]$pattern)) {
      ([System.Windows.Automation.ValuePattern]$pattern).SetValue($Value)
      Start-Sleep -Milliseconds 200
      return
    }
  }
  throw "Missing editable UIA field: $Name"
}
function Save-ReviewFrame([string]$Name) {
  $path = Join-Path $clipReviewOutput ($Name + '.png')
  & (Join-Path $PSScriptRoot 'capture-native-window.ps1') -ProbeProcessId $clipReviewProcess.Id -OutputPath $path -VisibleWindow:$RequireForeground
  $clipReviewResults.Add(@{Check=$Name; Status='captured'; Image=[IO.Path]::GetFileName($path); DPI=[ClipReviewNative]::GetDpiForWindow($clipReviewHandle); At=[DateTimeOffset]::Now.ToString('o')})
}
try {
  $deadline = [DateTime]::UtcNow.AddSeconds(15)
  do {
    Start-Sleep -Milliseconds 200
    $clipReviewProcess.Refresh()
    $clipReviewHandle = [ClipReviewNative]::Find($clipReviewProcess.Id)
  } while ($clipReviewHandle -eq [IntPtr]::Zero -and -not $clipReviewProcess.HasExited -and [DateTime]::UtcNow -lt $deadline)
  if ($clipReviewHandle -eq [IntPtr]::Zero) { throw 'Native application window not created' }
  [void][ClipReviewNative]::ShowWindow($clipReviewHandle, 5)
  $clipReviewWindow = [System.Windows.Automation.AutomationElement]::FromHandle($clipReviewHandle)
  [void][ClipReviewNative]::SetThreadDpiAwarenessContext([IntPtr](-4))
  Start-Sleep -Milliseconds 600
  foreach ($language in @('zh', 'zh-TW', 'en')) {
    foreach ($theme in @('light', 'dark')) {
      Invoke-ReviewNode $clipReviewCatalogs[$clipReviewLanguage].toolbar.settings
      Invoke-ReviewNode $clipReviewCatalogs[$clipReviewLanguage].theme.$theme
      if ($clipReviewLanguage -ne $language) {
        Invoke-ReviewNode ([regex]::Unescape(@{zh='\u7b80\u4f53\u4e2d\u6587'; 'zh-TW'='\u7e41\u9ad4\u4e2d\u6587'; en='English'}[$language]))
        $clipReviewLanguage = $language
      }
      Invoke-ReviewNode ($clipReviewCatalogs[$language].reader.lightbox.close + [regex]::Unescape(' \u00b7 ') + $clipReviewCatalogs[$language].toolbar.settings)
      foreach ($size in @(@(800,600), @(1200,800), @(1600,900))) {
        [void][ClipReviewNative]::MoveWindow($clipReviewHandle, 0, 0, $size[0], $size[1], $true)
        Start-Sleep -Milliseconds 350
        Save-ReviewFrame "$language-$theme-$($size[0])x$($size[1])"
      }
    }
  }
  $clipReviewResults.Add(@{Check='appearance UIA invoke/close';Status='passed';Warning='UIA invocation does not establish physical keyboard/mouse or foreground focus behavior'})
  if ($FeedURL -ne '') {
    $uri = [Uri]$FeedURL
    if (-not $uri.IsLoopback -or $uri.Scheme -ne 'http') { throw 'Review feed must use a local HTTP fixture' }
    $catalog = $clipReviewCatalogs[$clipReviewLanguage]
    [void][ClipReviewNative]::MoveWindow($clipReviewHandle, 0, 0, 1200, 800, $true)
    Invoke-ReviewNode $catalog.toolbar.addFeed
    Set-ReviewValue $catalog.feed.add.url $FeedURL
    Invoke-ReviewNode $catalog.native.detectFeed
    Wait-ReviewAction $catalog.feed.add.label
    Save-ReviewFrame 'daily-detected'
    Invoke-ReviewNode $catalog.native.confirm
    $firstTitle = [regex]::Unescape('04A searchable 1 \u00b7 \u9605\u8bfb\u4e0e\u8bbe\u8ba1')
    Wait-ReviewAction $firstTitle
    Invoke-ReviewNode $firstTitle
    Wait-ReviewAction $catalog.reader.toolbar.markRead
    Invoke-ReviewNode $catalog.reader.toolbar.markRead
    Wait-ReviewAction $catalog.reader.toolbar.markUnread
    Invoke-ReviewNode $catalog.reader.toolbar.star
    Wait-ReviewAction $catalog.reader.toolbar.unstar
    Save-ReviewFrame 'daily-read-star'
    [void](Invoke-WebRequest -UseBasicParsing -Uri ($uri.GetLeftPart([UriPartial]::Authority) + '/advance') -Method Post)
    Invoke-ReviewNode $catalog.sidebar.refresh
    $secondTitle = [regex]::Unescape('04A searchable 2 \u00b7 \u9605\u8bfb\u4e0e\u8bbe\u8ba1')
    Wait-ReviewAction $secondTitle
    Set-ReviewValue $catalog.toolbar.search.placeholder 'searchable 2'
    Invoke-ReviewNode $catalog.native.search
    Wait-ReviewAction $secondTitle
    Invoke-ReviewNode $secondTitle
    Wait-ReviewAction $catalog.reader.toolbar.markRead
    Save-ReviewFrame 'daily-refreshed-searched-selected'
    Invoke-ReviewNode $catalog.toolbar.addFeed
    Set-ReviewValue $catalog.feed.add.url ($uri.GetLeftPart([UriPartial]::Authority) + '/error')
    Invoke-ReviewNode $catalog.native.detectFeed
    $deadline = [DateTime]::UtcNow.AddSeconds(10)
    do {
      $alerts = $clipReviewWindow.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
      $failure = @($alerts | Where-Object { $_.Current.Name -eq $catalog.backend.'feed.notFound' })
      if ($failure.Count -gt 0) { break }
      Start-Sleep -Milliseconds 100
    } while ([DateTime]::UtcNow -lt $deadline)
    if ($failure.Count -eq 0) { throw 'Expected localized feed detection error was not displayed' }
    Save-ReviewFrame 'daily-detection-error'
    Invoke-ReviewNode $catalog.native.cancel
    $clipReviewResults.Add(@{Check='local add/detect/refresh/search/select/read/star/error/cancel via UIA';Status='passed';Warning='Category drag, keyboard input and persistence after restart require separate verification'})
  }
} catch {
  $clipReviewResults.Add(@{Check='native window review';Status='failed';Error=$_.Exception.Message})
  if ($null -ne $clipReviewWindow) {
    $nodes = $clipReviewWindow.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
    @(foreach ($node in $nodes) { @{Name=$node.Current.Name;Type=$node.Current.ControlType.ProgrammaticName;Enabled=$node.Current.IsEnabled} }) |
      ConvertTo-Json -Depth 3 | Set-Content -Encoding UTF8 -LiteralPath (Join-Path $clipReviewOutput 'failed-uia-tree.json')
  }
  throw
} finally {
  @{
    CapturedAt=[DateTimeOffset]::Now.ToString('o'); OS=[Environment]::OSVersion.VersionString
    Binary=$clipReviewBinary; SHA256=(Get-FileHash -Algorithm SHA256 -LiteralPath $clipReviewBinary).Hash
    DataDirectory=$clipReviewData; CaptureMethod=$(if ($RequireForeground) {'CopyFromScreen with foreground checks'} else {'PrintWindow (not desktop composition)'})
    Warning='Window capture and UIA evidence only. Actual 100/125/150% Windows scaling, desktop blur, focus, physical input, animation and user acceptance remain separate checks.'
    Results=$clipReviewResults.ToArray()
  } | ConvertTo-Json -Depth 6 | Set-Content -Encoding UTF8 -LiteralPath (Join-Path $clipReviewOutput 'metadata.json')
  if (-not $clipReviewProcess.HasExited) {
    if ($clipReviewHandle -ne [IntPtr]::Zero) { [void][ClipReviewNative]::PostMessage($clipReviewHandle, 0x10, [IntPtr]::Zero, [IntPtr]::Zero) }
    if (-not $clipReviewProcess.WaitForExit(5000)) { Stop-Process -Id $clipReviewProcess.Id }
  }
}
