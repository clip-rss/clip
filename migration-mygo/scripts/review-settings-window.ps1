param(
  [string]$Binary = '',
  [Parameter(Mandatory = $true)][string]$OutputDirectory,
  [switch]$ResizeOnly,
  [switch]$FixedSettingsOnly,
  [switch]$LayoutOnly,
  [switch]$DataOnly,
  [switch]$OPMLOnly
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ClipSettingsReview {
  [StructLayout(LayoutKind.Sequential)] public struct Rect { public int Left,Top,Right,Bottom; }
  public delegate bool Callback(IntPtr window, IntPtr data);
  [DllImport("user32.dll")] static extern bool EnumWindows(Callback callback,IntPtr data);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr window,out uint process);
  [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern int GetWindowText(IntPtr window,System.Text.StringBuilder text,int length);
  [DllImport("user32.dll")] public static extern IntPtr GetWindow(IntPtr window,uint command);
  [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr window);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr window,int command);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr window,uint message,IntPtr w,IntPtr l);
  [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern IntPtr FindWindowEx(IntPtr parent,IntPtr after,string className,string title);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr window);
  [DllImport("user32.dll")] static extern IntPtr SendMessage(IntPtr window,uint message,IntPtr w,IntPtr l);
  [DllImport("user32.dll")] static extern int GetMenuItemCount(IntPtr menu);
  [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern int GetMenuString(IntPtr menu,uint item,System.Text.StringBuilder text,int length,uint flags);
  [DllImport("user32.dll")] static extern uint GetMenuState(IntPtr menu,uint item,uint flags);
  public static IntPtr FindPopup(int process) {
    var after=IntPtr.Zero;
    while(true) {
      var popup=FindWindowEx(IntPtr.Zero,after,"#32768",null);
      if(popup==IntPtr.Zero) return popup;
      after=popup;
      uint owner;GetWindowThreadProcessId(popup,out owner);
      if(owner==(uint)process && IsWindowVisible(popup)) return popup;
    }
  }
  public static string[] PopupLabels(IntPtr popup) {
    var menu=SendMessage(popup,0x01E1,IntPtr.Zero,IntPtr.Zero);
    var labels=new string[Math.Max(0,GetMenuItemCount(menu))];
    for(uint i=0;i<labels.Length;i++) {
      var text=new System.Text.StringBuilder(256);
      GetMenuString(menu,i,text,256,0x400);
      labels[i]=text.ToString().Replace("&","").Split('\t')[0];
    }
    return labels;
  }
  public static void ChoosePopupItem(IntPtr popup,int target) {
    var menu=SendMessage(popup,0x01E1,IntPtr.Zero,IntPtr.Zero);
    int from=-1;
    for(uint i=0;i<GetMenuItemCount(menu);i++) if((GetMenuState(menu,i,0x400)&0x80)!=0) from=(int)i;
    for(int i=from;i<target;i++) PostMessage(popup,0x100,new IntPtr(0x28),IntPtr.Zero);
    for(int i=from;i>target;i--) PostMessage(popup,0x100,new IntPtr(0x26),IntPtr.Zero);
    PostMessage(popup,0x100,new IntPtr(0x0D),IntPtr.Zero);
  }
  public static bool ScrollDown(IntPtr window,int x,int y) {
    var surface=FindWindowEx(window,IntPtr.Zero,"MyGoSurface",null);
    if(surface==IntPtr.Zero) return false;
    var position=new IntPtr(unchecked((int)(((uint)y&0xffff)<<16|((uint)x&0xffff))));
    return PostMessage(surface,0x020A,new IntPtr(unchecked((int)0xff880000)),position);
  }
  [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr window,IntPtr after,int x,int y,int width,int height,uint flags);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr window,out Rect rect);
  [DllImport("user32.dll")] public static extern int GetWindowLong(IntPtr window,int index);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr window);
  [DllImport("user32.dll")] public static extern bool IsZoomed(IntPtr window);
  public static IntPtr Find(int process,string title) {
    IntPtr found=IntPtr.Zero;
    EnumWindows((window,data)=>{uint owner;GetWindowThreadProcessId(window,out owner);
      if(owner==(uint)process){var text=new System.Text.StringBuilder(256);GetWindowText(window,text,256);
        if(text.ToString()==title){found=window;return false;}}
      return true;},IntPtr.Zero);return found;
  }
}
'@
$settingsRepo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
if (-not $Binary) { $Binary = Join-Path $settingsRepo 'bin/mygo/clip-phase06.exe' }
$settingsBinary = (Resolve-Path -LiteralPath $Binary).Path
$settingsOutput = [IO.Path]::GetFullPath($OutputDirectory)
if (Test-Path -LiteralPath $settingsOutput) { throw 'Use a new output directory to preserve evidence' }
[void][IO.Directory]::CreateDirectory($settingsOutput)
$settingsFixture = Join-Path $settingsRepo 'bin/mygo/clip-review-fixture.exe'
$desktopFixture = Join-Path $settingsRepo 'bin/mygo/clip-desktop-review-fixture.exe'
$settingsPlan = Join-Path $settingsRepo '.plan'
[void][IO.Directory]::CreateDirectory($settingsPlan)
$desktopLog = Join-Path $settingsOutput 'fixture.log'
$desktopError = Join-Path $settingsOutput 'fixture.err.log'
$desktopServer = Start-Process -FilePath $desktopFixture -ArgumentList @('-binary',('"'+$settingsBinary+'"')) -WindowStyle Hidden -RedirectStandardOutput $desktopLog -RedirectStandardError $desktopError -PassThru
$settingsProcess = $null
$settingsResults = [Collections.Generic.List[object]]::new()
$settingsChecks = [Collections.Generic.List[object]]::new()
function Assert-FixedSettings([IntPtr]$Handle,[string]$Language,[string]$Tab) {
  $rect = New-Object ClipSettingsReview+Rect
  if (-not [ClipSettingsReview]::GetWindowRect($Handle,[ref]$rect)) { throw 'Cannot read settings bounds' }
  $dpi = [ClipSettingsReview]::GetDpiForWindow($Handle)
  $width = ($rect.Right-$rect.Left)*96/$dpi
  $height = ($rect.Bottom-$rect.Top)*96/$dpi
  $style = [ClipSettingsReview]::GetWindowLong($Handle,-16)
  if ($width -ne 820 -or $height -ne 600) { throw "Settings size is ${width}x${height}, expected 820x600" }
  if (($style -band 0x70000) -ne 0) { throw 'Settings still has resize, minimize or maximize style' }
  if ([ClipSettingsReview]::IsIconic($Handle) -or [ClipSettingsReview]::IsZoomed($Handle)) { throw 'Settings changed window state' }
  $root = [System.Windows.Automation.AutomationElement]::FromHandle($Handle)
  $trackCondition = [System.Windows.Automation.AndCondition]::new(
    [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty,$catalog.settings.title),
    [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::ControlTypeProperty,[System.Windows.Automation.ControlType]::Group))
  $track = $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants,$trackCondition)
  if ($null -eq $track) { throw 'Settings segment group missing' }
  $bounds = $track.Current.BoundingRectangle
  $offset = $bounds.X+$bounds.Width/2-($rect.Left+$rect.Right)/2
  if ([Math]::Abs($offset) -gt 1) { throw "Settings segments are $offset pixels off center" }
  $settingsChecks.Add(@{Language=$Language;Tab=$Tab;Width=$width;Height=$height;Style=$style;SegmentCenterOffset=$offset})
}
function Wait-SettingsWindow([string]$Title) {
  $deadline = [DateTime]::UtcNow.AddSeconds(12)
  do { $handle = [ClipSettingsReview]::Find($settingsProcess.Id,$Title)
    if ($handle -ne [IntPtr]::Zero) { [void][ClipSettingsReview]::ShowWindow($handle,5); Start-Sleep -Milliseconds 400; return $handle }
    Start-Sleep -Milliseconds 100
  } while ([DateTime]::UtcNow -lt $deadline)
  throw "Missing window: $Title"
}
function Invoke-SettingsNode([IntPtr]$Handle,[string]$Name) {
  $deadline = [DateTime]::UtcNow.AddSeconds(12)
  do {
    $root = [System.Windows.Automation.AutomationElement]::FromHandle($Handle)
    $nodes = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants,[System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty,$Name))
    foreach ($node in $nodes) { $pattern = $null
      if ($node.Current.IsEnabled -and $node.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern,[ref]$pattern)) {
        ([System.Windows.Automation.InvokePattern]$pattern).Invoke(); Start-Sleep -Milliseconds 250; return
      }
      if ($node.Current.IsEnabled -and $node.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern,[ref]$pattern)) {
        ([System.Windows.Automation.SelectionItemPattern]$pattern).Select(); Start-Sleep -Milliseconds 250; return
      }
      if ($node.Current.IsEnabled -and $node.TryGetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern,[ref]$pattern)) {
        ([System.Windows.Automation.ExpandCollapsePattern]$pattern).Expand(); Start-Sleep -Milliseconds 250; return
      }
    }
    Start-Sleep -Milliseconds 100
  } while ([DateTime]::UtcNow -lt $deadline)
  @($root.FindAll([System.Windows.Automation.TreeScope]::Descendants,[System.Windows.Automation.Condition]::TrueCondition) | ForEach-Object { @{Name=$_.Current.Name; Type=$_.Current.ControlType.ProgrammaticName; Enabled=$_.Current.IsEnabled} }) | ConvertTo-Json -Depth 4 | Set-Content -Encoding UTF8 (Join-Path $settingsOutput 'failed-uia-tree.json')
  throw "Missing action: $Name"
}
function Save-SettingsFrame([string]$Name,[string]$Title,[IntPtr]$Handle) {
  & (Join-Path $PSScriptRoot 'capture-native-window.ps1') -ProbeProcessId $settingsProcess.Id -WindowTitle $Title -OutputPath (Join-Path $settingsOutput ($Name+'.png'))
  $settingsResults.Add(@{Image=($Name+'.png'); DPI=[ClipSettingsReview]::GetDpiForWindow($Handle)})
}
try {
  $deadline = [DateTime]::UtcNow.AddSeconds(12)
  $origin = ''
  do {
    if ($desktopServer.HasExited) { throw (Get-Content -Raw $desktopError) }
    $serverText = Get-Content -Raw -Encoding UTF8 $desktopLog
    if ($serverText -match 'Desktop review: (http://127\.0\.0\.1:\d+)') { $origin=$Matches[1] }
    if (-not $origin) { Start-Sleep -Milliseconds 100 }
  } while (-not $origin -and [DateTime]::UtcNow -lt $deadline)
  if (-not $origin) { throw 'Desktop fixture did not start' }
  foreach ($language in @('zh','zh-TW','en')) {
    if (($LayoutOnly -or $DataOnly -or $OPMLOnly) -and $language -ne 'zh') { continue }
    $catalog = Get-Content -Raw -Encoding UTF8 (Join-Path $settingsRepo ('internal/i18n/catalog/locales/'+$language+'.json')) | ConvertFrom-Json
    foreach ($theme in @('light','dark')) {
      if (($ResizeOnly -or $FixedSettingsOnly -or $LayoutOnly -or $DataOnly -or $OPMLOnly) -and $theme -ne 'light') { continue }
      $data = Join-Path $settingsPlan ('phase06-capture-'+[guid]::NewGuid().ToString('N'))
      & $settingsFixture -out $data -language $language -theme $theme
      if ($LASTEXITCODE -ne 0) { throw 'Profile creation failed' }
      $settingsProcess = Start-Process -FilePath $settingsBinary -ArgumentList @('-data-dir',('"'+$data+'"'),'-review-origin',$origin) -WindowStyle Hidden -PassThru
      $main = Wait-SettingsWindow 'Clip'
      Invoke-SettingsNode $main $catalog.toolbar.settings
      $settings = Wait-SettingsWindow $catalog.toolbar.settings
      if ([ClipSettingsReview]::GetWindow($settings,4) -ne $main) { throw 'Settings owner mismatch' }
      if ($DataOnly -or $OPMLOnly) {
        Invoke-SettingsNode $settings $catalog.settings.tabs.data
        Assert-FixedSettings $settings $language 'data'
        Save-SettingsFrame 'zh-opml-data' $catalog.toolbar.settings $settings
        if ($OPMLOnly) {
          $root = [System.Windows.Automation.AutomationElement]::FromHandle($settings)
          $addressCondition = [System.Windows.Automation.AndCondition]::new(
            [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty,$catalog.settings.data.importUrlLabel),
            [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::ControlTypeProperty,[System.Windows.Automation.ControlType]::Edit))
          if ($null -ne $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants,$addressCondition)) { throw 'Remote OPML address remains in settings' }
          Invoke-SettingsNode $settings $catalog.settings.data.import
          $deadline = [DateTime]::UtcNow.AddSeconds(8)
          do {
            $popup = [ClipSettingsReview]::FindPopup($settingsProcess.Id)
            if ($popup -eq [IntPtr]::Zero) { Start-Sleep -Milliseconds 100 }
          } while ($popup -eq [IntPtr]::Zero -and [DateTime]::UtcNow -lt $deadline)
          if ($popup -eq [IntPtr]::Zero) { throw 'OPML import menu did not open' }
          $choices = [ClipSettingsReview]::PopupLabels($popup)
          if ($choices.Count -ne 2 -or $choices[0] -ne $catalog.settings.data.importLocal -or $choices[1] -ne $catalog.native.remoteOPML) { throw "Unexpected OPML menu choices: $choices" }
          $settingsChecks.Add(@{Language=$language;Tab='opml-menu';Choices=$choices})
          [ClipSettingsReview]::ChoosePopupItem($popup,1)
          $remote = Wait-SettingsWindow $catalog.native.remoteOPMLTitle
          if ([ClipSettingsReview]::GetWindow($remote,4) -ne $settings) { throw 'Remote OPML dialog owner mismatch' }
          $style = [ClipSettingsReview]::GetWindowLong($remote,-16)
          if (($style -band 0x30000) -ne 0) { throw 'Remote OPML dialog has minimize or maximize style' }
          $settingsChecks.Add(@{Language=$language;Tab='remote-opml';Style=$style;OwnerIsSettings=$true})
          $remoteRoot = [System.Windows.Automation.AutomationElement]::FromHandle($remote)
          $address = $remoteRoot.FindFirst([System.Windows.Automation.TreeScope]::Descendants,$addressCondition)
          if ($null -eq $address) { throw 'Remote OPML address missing from dialog' }
          Save-SettingsFrame 'zh-opml-remote' $catalog.native.remoteOPMLTitle $remote
          [void][ClipSettingsReview]::PostMessage($remote,0xA3,[IntPtr]2,[IntPtr]::Zero)
          Start-Sleep -Milliseconds 250
          if ([ClipSettingsReview]::IsZoomed($remote) -or [ClipSettingsReview]::IsIconic($remote)) { throw 'Remote OPML dialog changed window state' }
          Invoke-SettingsNode $remote $catalog.native.cancel
          Start-Sleep -Milliseconds 250
          if ([ClipSettingsReview]::Find($settingsProcess.Id,$catalog.native.remoteOPMLTitle) -ne [IntPtr]::Zero) { throw 'Remote OPML cancel did not close dialog' }
        }
        [void][ClipSettingsReview]::PostMessage($main,0x10,[IntPtr]::Zero,[IntPtr]::Zero)
        if (-not $settingsProcess.WaitForExit(5000)) { throw 'Application did not close after OPML review' }
        if ($settingsProcess.ExitCode -ne 0) { throw 'Application failed on exit' }
        $settingsProcess = $null
        continue
      }
      if ($LayoutOnly) {
        foreach ($tab in @('reading','proxy','backup','about')) {
          Invoke-SettingsNode $settings $catalog.settings.tabs.$tab
          Assert-FixedSettings $settings $language $tab
          Save-SettingsFrame ($language+'-layout-'+$tab) $catalog.toolbar.settings $settings
          if ($tab -eq 'reading') {
            $root = [System.Windows.Automation.AutomationElement]::FromHandle($settings)
            $groupCondition = [System.Windows.Automation.AndCondition]::new(
              [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty,$catalog.settings.title),
              [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::ControlTypeProperty,[System.Windows.Automation.ControlType]::Group))
            $segments = $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants,$groupCondition)
            $beforeBounds = $segments.Current.BoundingRectangle
            $bodyCondition = [System.Windows.Automation.AndCondition]::new(
              [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty,$catalog.settings.tabs.reading),
              [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::ControlTypeProperty,[System.Windows.Automation.ControlType]::Pane))
            $body = $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants,$bodyCondition)
            if ($null -eq $body) { throw 'Reading settings scroll area missing' }
            $focusCondition = [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty,$catalog.toolbar.focusMode)
            $focusHeading = $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants,$focusCondition)
            if ($null -eq $focusHeading) { throw 'Focus settings heading missing' }
            $beforeHeadingY = $focusHeading.Current.BoundingRectangle.Y
            $bodyBounds = $body.Current.BoundingRectangle
            # mygo exposes scroll areas as UIA panes without ScrollPattern; send native wheel messages.
            for ($wheel = 0; $wheel -lt 5; $wheel++) {
              if (-not [ClipSettingsReview]::ScrollDown($settings,[int]($bodyBounds.X+$bodyBounds.Width/2),[int]($bodyBounds.Y+$bodyBounds.Height/2))) { throw 'Settings wheel message failed' }
              Start-Sleep -Milliseconds 100
            }
            Start-Sleep -Milliseconds 400
            $focusHeading = $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants,$focusCondition)
            if ($null -eq $focusHeading -or $focusHeading.Current.BoundingRectangle.Y -ge $beforeHeadingY) { throw 'Reading settings content did not scroll' }
            if ($segments.Current.BoundingRectangle -ne $beforeBounds) { throw 'Settings tabs moved while scrolling content' }
            Assert-FixedSettings $settings $language 'reading-scrolled'
            Save-SettingsFrame ($language+'-layout-reading-scrolled') $catalog.toolbar.settings $settings
          }
        }
        [void][ClipSettingsReview]::PostMessage($main,0x10,[IntPtr]::Zero,[IntPtr]::Zero)
        if (-not $settingsProcess.WaitForExit(5000)) { throw 'Application did not close after settings layout review' }
        if ($settingsProcess.ExitCode -ne 0) { throw 'Application failed on exit' }
        $settingsProcess = $null
        continue
      }
      if ($FixedSettingsOnly) {
        Assert-FixedSettings $settings $language 'general'
        Save-SettingsFrame ($language+'-fixed-general') $catalog.toolbar.settings $settings
        [void][ClipSettingsReview]::PostMessage($settings,0xA3,[IntPtr]2,[IntPtr]::Zero)
        Start-Sleep -Milliseconds 400
        Invoke-SettingsNode $settings $catalog.settings.tabs.about
        Assert-FixedSettings $settings $language 'about-after-titlebar-double-click'
        Save-SettingsFrame ($language+'-fixed-about') $catalog.toolbar.settings $settings
        [void][ClipSettingsReview]::PostMessage($main,0x10,[IntPtr]::Zero,[IntPtr]::Zero)
        if (-not $settingsProcess.WaitForExit(5000)) { throw 'Application did not close after fixed settings review' }
        if ($settingsProcess.ExitCode -ne 0) { throw 'Application failed on exit' }
        $settingsProcess = $null
        continue
      }
      if ($ResizeOnly) {
        Invoke-SettingsNode $settings $catalog.settings.tabs.about
        $index = 0
        foreach ($width in @(520,680,1000,1280,520)) {
          if (-not [ClipSettingsReview]::SetWindowPos($settings,[IntPtr]::Zero,0,0,$width,600,0x16)) { throw 'Settings resize failed' }
          Start-Sleep -Milliseconds 400
          Save-SettingsFrame ($language+'-resize-'+$index+'-'+$width) $catalog.toolbar.settings $settings
          $index++
        }
        [void][ClipSettingsReview]::PostMessage($main,0x10,[IntPtr]::Zero,[IntPtr]::Zero)
        if (-not $settingsProcess.WaitForExit(5000)) { throw 'Application did not close after resize review' }
        if ($settingsProcess.ExitCode -ne 0) { throw 'Application failed on exit' }
        $settingsProcess = $null
        continue
      }
      Save-SettingsFrame ($language+'-'+$theme+'-general') $catalog.toolbar.settings $settings
      if ($language -eq 'zh' -and $theme -eq 'light') {
        foreach ($tab in @('reading','theme','notification','accessibility','proxy','backup','data','shortcuts','about')) {
          Invoke-SettingsNode $settings $catalog.settings.tabs.$tab
          Save-SettingsFrame ('zh-light-'+$tab) $catalog.toolbar.settings $settings
        }
        Invoke-SettingsNode $settings $catalog.settings.about.checkUpdate
        $updates = Wait-SettingsWindow $catalog.native.updateTitle
        Start-Sleep -Milliseconds 400
        Save-SettingsFrame 'update-available' $catalog.native.updateTitle $updates
        Invoke-SettingsNode $updates $catalog.native.downloadUpdate
        Start-Sleep -Milliseconds 750
        Save-SettingsFrame 'update-ready' $catalog.native.updateTitle $updates
        [void](Invoke-WebRequest -UseBasicParsing -Uri ($origin+'/control') -Method Post -ContentType 'application/json' -Body '{"mode":"bad"}')
        Invoke-SettingsNode $updates $catalog.settings.about.checkUpdate
        Invoke-SettingsNode $updates $catalog.native.downloadUpdate
        Start-Sleep -Milliseconds 750
        Save-SettingsFrame 'update-checksum-failed' $catalog.native.updateTitle $updates
        [void](Invoke-WebRequest -UseBasicParsing -Uri ($origin+'/control') -Method Post -ContentType 'application/json' -Body '{"mode":"slow"}')
        Invoke-SettingsNode $updates $catalog.settings.about.checkUpdate
        Invoke-SettingsNode $updates $catalog.native.downloadUpdate
        Save-SettingsFrame 'update-downloading' $catalog.native.updateTitle $updates
        Invoke-SettingsNode $updates $catalog.native.cancel
        Save-SettingsFrame 'update-canceled' $catalog.native.updateTitle $updates
        [void](Invoke-WebRequest -UseBasicParsing -Uri ($origin+'/control') -Method Post -ContentType 'application/json' -Body '{"mode":"none"}')
        Invoke-SettingsNode $updates $catalog.settings.about.checkUpdate
        Save-SettingsFrame 'update-up-to-date' $catalog.native.updateTitle $updates
        [void](Invoke-WebRequest -UseBasicParsing -Uri ($origin+'/control') -Method Post -ContentType 'application/json' -Body '{"mode":"error"}')
        Invoke-SettingsNode $updates $catalog.settings.about.checkUpdate
        Save-SettingsFrame 'update-server-error' $catalog.native.updateTitle $updates
        [void](Invoke-WebRequest -UseBasicParsing -Uri ($origin+'/control') -Method Post -ContentType 'application/json' -Body '{"mode":"ok"}')
        [void][ClipSettingsReview]::PostMessage($updates,0x10,[IntPtr]::Zero,[IntPtr]::Zero)
        Invoke-SettingsNode $settings $catalog.settings.tabs.general
        Invoke-SettingsNode $settings $catalog.settings.fonts.title
        $fonts = Wait-SettingsWindow $catalog.settings.fonts.title
        if ([ClipSettingsReview]::GetWindow($fonts,4) -ne $main) { throw 'Fonts owner mismatch' }
        Invoke-SettingsNode $fonts $catalog.settings.fonts.title
        Save-SettingsFrame 'fonts-catalog' $catalog.settings.fonts.title $fonts
        Invoke-SettingsNode $fonts $catalog.settings.fonts.preview
        Save-SettingsFrame 'fonts-preview' $catalog.settings.fonts.title $fonts
        Invoke-SettingsNode $fonts $catalog.settings.fonts.download
        Save-SettingsFrame 'fonts-installed' $catalog.settings.fonts.title $fonts
        Invoke-SettingsNode $fonts $catalog.native.fontDelete
        Save-SettingsFrame 'fonts-deleted' $catalog.settings.fonts.title $fonts
      }
      [void][ClipSettingsReview]::PostMessage($main,0x10,[IntPtr]::Zero,[IntPtr]::Zero)
      if (-not $settingsProcess.WaitForExit(5000)) { throw 'Application did not close child windows and exit' }
      if ($settingsProcess.ExitCode -ne 0) { throw 'Application failed on exit' }
      $settingsProcess = $null
    }
  }
} finally {
  @{At=[DateTimeOffset]::Now.ToString('o'); OS=[Environment]::OSVersion.VersionString; Binary=$settingsBinary; SHA256=(Get-FileHash -Algorithm SHA256 $settingsBinary).Hash; Results=$settingsResults.ToArray(); WindowChecks=$settingsChecks.ToArray(); Warning='PrintWindow and UIA evidence; physical input, desktop composition and manual acceptance are separate.'} | ConvertTo-Json -Depth 6 | Set-Content -Encoding UTF8 (Join-Path $settingsOutput 'metadata.json')
  if ($null -ne $settingsProcess -and -not $settingsProcess.HasExited) { Stop-Process -Id $settingsProcess.Id }
  if (-not $desktopServer.HasExited) { Stop-Process -Id $desktopServer.Id }
}
