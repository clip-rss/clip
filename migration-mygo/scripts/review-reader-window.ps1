param(
  [string]$Binary = '',
  [Parameter(Mandatory = $true)][string]$OutputDirectory,
  [string]$ReaderOrigin = ''
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ClipReaderReview {
  public delegate bool Callback(IntPtr window, IntPtr data);
  [DllImport("user32.dll")] static extern bool EnumWindows(Callback callback, IntPtr data);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr window, out uint process);
  [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern int GetWindowText(IntPtr window, System.Text.StringBuilder text, int length);
  [DllImport("user32.dll")] public static extern IntPtr GetWindow(IntPtr window, uint command);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr window,int command);
  [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr window);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr window,uint message,IntPtr w,IntPtr l);
  [DllImport("user32.dll")] public static extern IntPtr SetThreadDpiAwarenessContext(IntPtr context);
  public static IntPtr Find(int process,string title) {
    IntPtr found=IntPtr.Zero;
    EnumWindows((window,data)=>{
      uint owner; GetWindowThreadProcessId(window,out owner);
      if(owner==(uint)process) {
        var text=new System.Text.StringBuilder(256); GetWindowText(window,text,256);
        if(text.ToString()==title){ found=window;return false; }
      }
      return true;
    },IntPtr.Zero);
    return found;
  }
}
'@
$readerRepository = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
if (-not $Binary) { $Binary = Join-Path $readerRepository 'bin/mygo/clip-phase05.exe' }
$readerBinary = (Resolve-Path -LiteralPath $Binary).Path
$readerOutput = [IO.Path]::GetFullPath($OutputDirectory)
if (Test-Path -LiteralPath $readerOutput) { throw 'Use a new output directory to preserve previous evidence' }
[void][IO.Directory]::CreateDirectory($readerOutput)
$readerData = Join-Path $readerRepository ('.plan/phase05-reader-' + [guid]::NewGuid().ToString('N'))
Push-Location $readerRepository
try {
  $readerFixtureArguments = @('run', './migration-mygo/cmd/review-fixture', '-reader', '-out', $readerData)
  if ($ReaderOrigin) { $readerFixtureArguments += @('-reader-origin', $ReaderOrigin) }
  & go @readerFixtureArguments
  if ($LASTEXITCODE -ne 0) { throw 'Reader fixture generation failed' }
} finally { Pop-Location }
$readerCatalog = Get-Content -Raw -Encoding UTF8 (Join-Path $readerRepository 'internal/i18n/catalog/locales/zh.json') | ConvertFrom-Json
$readerProcess = Start-Process -FilePath $readerBinary -ArgumentList @('-data-dir', ('"' + $readerData + '"')) -WindowStyle Hidden -PassThru
$readerMain = [IntPtr]::Zero
$readerResults = [Collections.Generic.List[object]]::new()
function Wait-ReaderWindow([string]$Title) {
  $deadline = [DateTime]::UtcNow.AddSeconds(10)
  do {
    $window = [ClipReaderReview]::Find($readerProcess.Id, $Title)
    if ($window -ne [IntPtr]::Zero) { [void][ClipReaderReview]::ShowWindow($window,5); return $window }
    Start-Sleep -Milliseconds 100
  } while ([DateTime]::UtcNow -lt $deadline)
  throw "Missing native window: $Title"
}
function Invoke-ReaderNode([IntPtr]$Window, [string]$Name) {
  $deadline = [DateTime]::UtcNow.AddSeconds(10)
  do {
    $root = [System.Windows.Automation.AutomationElement]::FromHandle($Window)
    $nodes = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants,
      [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty, $Name))
    foreach ($node in $nodes) {
      $pattern = $null
      if ($node.Current.IsEnabled -and $node.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern, [ref]$pattern)) {
        ([System.Windows.Automation.InvokePattern]$pattern).Invoke()
        Start-Sleep -Milliseconds 350
        return
      }
    }
    Start-Sleep -Milliseconds 100
  } while ([DateTime]::UtcNow -lt $deadline)
  $root.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition) |
    ForEach-Object { @{Name=$_.Current.Name; Type=$_.Current.ControlType.ProgrammaticName; Enabled=$_.Current.IsEnabled} } |
    ConvertTo-Json -Depth 4 | Set-Content -Encoding UTF8 (Join-Path $readerOutput 'failed-action-tree.json')
  throw "Missing UIA action: $Name"
}
function Save-ReaderFrame([string]$Name, [string]$Title, [IntPtr]$Handle) {
  & (Join-Path $PSScriptRoot 'capture-native-window.ps1') -ProbeProcessId $readerProcess.Id -WindowTitle $Title -OutputPath (Join-Path $readerOutput ($Name + '.png'))
  $readerResults.Add(@{Check=$Name; Image=($Name+'.png'); DPI=[ClipReaderReview]::GetDpiForWindow($Handle); At=[DateTimeOffset]::Now.ToString('o')})
}
try {
  [void][ClipReaderReview]::SetThreadDpiAwarenessContext([IntPtr](-4))
  $readerMain = Wait-ReaderWindow 'Clip'
  Start-Sleep -Milliseconds 600
  Save-ReaderFrame 'reader-before-selection' 'Clip' $readerMain
  Invoke-ReaderNode $readerMain ([regex]::Unescape('05 Reader \u00b7 \u6b63\u6587\u7ed3\u6784\u4e0e\u5168\u6587\u5207\u6362'))
  Save-ReaderFrame 'reader-full' 'Clip' $readerMain
  Invoke-ReaderNode $readerMain $readerCatalog.reader.fullText.showSummary
  Save-ReaderFrame 'reader-rss' 'Clip' $readerMain
  Invoke-ReaderNode $readerMain $readerCatalog.toolbar.settings
  $settings = Wait-ReaderWindow $readerCatalog.toolbar.settings
  if ([ClipReaderReview]::GetWindow($settings,4) -ne $readerMain) { throw 'Settings has no native owner relationship' }
  Save-ReaderFrame 'settings-child' $readerCatalog.toolbar.settings $settings
  [void][ClipReaderReview]::PostMessage($settings,0x0010,[IntPtr]::Zero,[IntPtr]::Zero)
  Start-Sleep -Milliseconds 300
  Invoke-ReaderNode $readerMain $readerCatalog.reader.settings.title
  Save-ReaderFrame 'reader-settings' 'Clip' $readerMain
  Invoke-ReaderNode $readerMain $readerCatalog.reader.settings.fontNew
  $fonts = Wait-ReaderWindow $readerCatalog.settings.fonts.title
  if ([ClipReaderReview]::GetWindow($fonts,4) -ne $readerMain) { throw 'Font library has no native owner relationship' }
  Save-ReaderFrame 'fonts-child' $readerCatalog.settings.fonts.title $fonts
  if ($ReaderOrigin) {
    Invoke-ReaderNode $fonts $readerCatalog.native.fontApply
    [void][ClipReaderReview]::PostMessage($fonts,0x0010,[IntPtr]::Zero,[IntPtr]::Zero)
    Start-Sleep -Milliseconds 300
    Invoke-ReaderNode $readerMain ([regex]::Unescape('05 Reader \u00b7 \u5a92\u4f53\u4e0e\u5b8c\u6574\u9605\u8bfb\u6d41\u7a0b'))
    Start-Sleep -Milliseconds 700
    Save-ReaderFrame 'reader-media' 'Clip' $readerMain
    Invoke-ReaderNode $readerMain '05 Reader image'
    Save-ReaderFrame 'reader-lightbox-glass' 'Clip' $readerMain
    Invoke-ReaderNode $readerMain $readerCatalog.native.mediaZoomIn
    Save-ReaderFrame 'reader-lightbox-zoom' 'Clip' $readerMain
    Invoke-ReaderNode $readerMain $readerCatalog.native.close
    Invoke-ReaderNode $readerMain $readerCatalog.reader.fullText.fetch
    Start-Sleep -Milliseconds 800
    Save-ReaderFrame 'reader-extracted-full' 'Clip' $readerMain
    Invoke-ReaderNode $readerMain $readerCatalog.reader.fullText.showSummary
    Invoke-ReaderNode $readerMain $readerCatalog.toolbar.focusMode
    Save-ReaderFrame 'reader-focus' 'Clip' $readerMain
    Invoke-ReaderNode $readerMain $readerCatalog.note.title
    $readerRoot = [System.Windows.Automation.AutomationElement]::FromHandle($readerMain)
    $readerNote = $readerRoot.FindFirst([System.Windows.Automation.TreeScope]::Descendants,
      [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty, $readerCatalog.note.placeholder))
    if (-not $readerNote) { throw 'Note editor missing' }
    ([System.Windows.Automation.ValuePattern]$readerNote.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern)).SetValue('05 native window saved note')
    Start-Sleep -Milliseconds 650
    Save-ReaderFrame 'reader-focus-note' 'Clip' $readerMain
    [void][ClipReaderReview]::PostMessage($readerMain,0x0010,[IntPtr]::Zero,[IntPtr]::Zero)
    if (-not $readerProcess.WaitForExit(10000)) { throw 'Reader did not close before restart' }
    $readerProcess = Start-Process -FilePath $readerBinary -ArgumentList @('-data-dir', ('"' + $readerData + '"')) -WindowStyle Hidden -PassThru
    $readerMain = Wait-ReaderWindow 'Clip'
    Invoke-ReaderNode $readerMain ([regex]::Unescape('05 Reader \u00b7 \u5a92\u4f53\u4e0e\u5b8c\u6574\u9605\u8bfb\u6d41\u7a0b'))
    # A cached full text exposes this toggle immediately, without another fetch.
    Invoke-ReaderNode $readerMain $readerCatalog.reader.fullText.showSummary
    Invoke-ReaderNode $readerMain $readerCatalog.note.title
    $readerRoot = [System.Windows.Automation.AutomationElement]::FromHandle($readerMain)
    $readerNote = $readerRoot.FindFirst([System.Windows.Automation.TreeScope]::Descendants,
      [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty, $readerCatalog.note.placeholder))
    $savedNote = ([System.Windows.Automation.ValuePattern]$readerNote.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern)).Current.Value
    if ($savedNote -ne '05 native window saved note') { throw "Note not retained after restart: $savedNote" }
    Save-ReaderFrame 'reader-restart-note' 'Clip' $readerMain
    Invoke-ReaderNode $readerMain $readerCatalog.note.title
    foreach ($readerTheme in @('dark')) {
      Invoke-ReaderNode $readerMain $readerCatalog.toolbar.settings
      $settings = Wait-ReaderWindow $readerCatalog.toolbar.settings
      Invoke-ReaderNode $settings $readerCatalog.theme.$readerTheme
      Invoke-ReaderNode $readerMain $readerCatalog.reader.settings.title
      Save-ReaderFrame "reader-settings-$readerTheme" 'Clip' $readerMain
      Invoke-ReaderNode $readerMain $readerCatalog.reader.settings.fontNew
      $fonts = Wait-ReaderWindow $readerCatalog.settings.fonts.title
      Save-ReaderFrame "fonts-child-$readerTheme" $readerCatalog.settings.fonts.title $fonts
      if ($readerTheme -eq 'dark') {
        Invoke-ReaderNode $settings 'English'
        $readerEnglish = Get-Content -Raw -Encoding UTF8 (Join-Path $readerRepository 'internal/i18n/catalog/locales/en.json') | ConvertFrom-Json
        if ((Wait-ReaderWindow $readerEnglish.toolbar.settings) -ne $settings -or
            (Wait-ReaderWindow $readerEnglish.settings.fonts.title) -ne $fonts) { throw 'Language change replaced child instances' }
        Save-ReaderFrame 'settings-child-english-dark' $readerEnglish.toolbar.settings $settings
        Save-ReaderFrame 'fonts-child-english-dark' $readerEnglish.settings.fonts.title $fonts
        Invoke-ReaderNode $settings ([regex]::Unescape('\u7b80\u4f53\u4e2d\u6587'))
        [void](Wait-ReaderWindow $readerCatalog.toolbar.settings)
        [void](Wait-ReaderWindow $readerCatalog.settings.fonts.title)
      }
      [void][ClipReaderReview]::PostMessage($settings,0x0010,[IntPtr]::Zero,[IntPtr]::Zero)
      [void][ClipReaderReview]::PostMessage($fonts,0x0010,[IntPtr]::Zero,[IntPtr]::Zero)
      Start-Sleep -Milliseconds 300
      Save-ReaderFrame "reader-toolbar-$readerTheme" 'Clip' $readerMain
      Invoke-ReaderNode $readerMain '05 Reader image'
      Save-ReaderFrame "reader-lightbox-$readerTheme" 'Clip' $readerMain
      Invoke-ReaderNode $readerMain $readerCatalog.native.close
    }
    $readerResults.Add(@{Check='Native media lightbox, zoom, extraction, installed font application, focus, note edit and restart persistence';Status='passed';Note='Actual restart verifies cached full text and saved note; system decoding additionally has opt-in Go integration tests'})
    $readerResults.Add(@{Check='Three reader glass surfaces in light/dark; settings and font child theme/language updates';Status='passed';Note='Both child handles retained across Chinese/English changes'})
  }
  $readerResults.Add(@{Check='Native owner for settings/fonts and UIA full/RSS toggle';Status='passed';Note='UIA and PrintWindow do not establish physical drag, foreground focus, or desktop composition'})
} finally {
  if ($readerMain -ne [IntPtr]::Zero -and -not $readerProcess.HasExited) {
    [void][ClipReaderReview]::PostMessage($readerMain,0x0010,[IntPtr]::Zero,[IntPtr]::Zero)
    if (-not $readerProcess.WaitForExit(10000)) { $readerProcess.Kill(); throw 'Reader review app failed to exit' }
  }
  @{
    Binary=$readerBinary; SHA256=(Get-FileHash -Algorithm SHA256 -LiteralPath $readerBinary).Hash
    CapturedAt=[DateTimeOffset]::Now.ToString('o'); OS=[Environment]::OSVersion.VersionString
    DataDirectory=$readerData; CaptureMethod='PrintWindow (not desktop composition)'; Results=$readerResults
  } | ConvertTo-Json -Depth 8 | Set-Content -Encoding UTF8 (Join-Path $readerOutput 'metadata.json')
}
