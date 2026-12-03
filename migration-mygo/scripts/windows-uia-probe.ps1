param(
  [string]$Binary = (Join-Path $PSScriptRoot '../../bin/clip-mygo-phase03.exe'),
  [switch]$RequireFocus
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class ClipOwnedWindow {
  public delegate bool Callback(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern bool EnumWindows(Callback c, IntPtr l);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint p);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int command);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint message, IntPtr w, IntPtr l);
  public static IntPtr Find(int pid) {
    IntPtr found=IntPtr.Zero;
    EnumWindows((h,l)=>{ uint p; GetWindowThreadProcessId(h,out p);
      if(p==(uint)pid){ var s=new StringBuilder(256); GetWindowText(h,s,256);
        if(s.ToString()=="Clip"){found=h;return false;}}
      return true; },IntPtr.Zero);
    return found;
  }
}
'@
$clipProbeBinary=(Resolve-Path -LiteralPath $Binary).Path
$clipProbeRoot=Join-Path ([IO.Path]::GetDirectoryName($clipProbeBinary)) ('phase03-uia-'+[guid]::NewGuid().ToString('N'))
$clipProbeProcess=Start-Process -FilePath $clipProbeBinary -ArgumentList @('-data-dir',('"'+$clipProbeRoot+'"')) -WindowStyle Hidden -PassThru
$clipProbeHandle=[IntPtr]::Zero
try {
  $clipProbeDeadline=[DateTime]::UtcNow.AddSeconds(15)
  do {
    Start-Sleep -Milliseconds 200
    $clipProbeHandle=[ClipOwnedWindow]::Find($clipProbeProcess.Id)
  } while ($clipProbeHandle -eq [IntPtr]::Zero -and -not $clipProbeProcess.HasExited -and [DateTime]::UtcNow -lt $clipProbeDeadline)
  if ($clipProbeHandle -eq [IntPtr]::Zero) { throw 'No owned Clip window' }
  [void][ClipOwnedWindow]::ShowWindow($clipProbeHandle,5)
  Start-Sleep -Milliseconds 600
  $clipProbeWindow=[System.Windows.Automation.AutomationElement]::FromHandle($clipProbeHandle)
  $clipProbeNodes=$clipProbeWindow.FindAll([System.Windows.Automation.TreeScope]::Descendants,[System.Windows.Automation.Condition]::TrueCondition)
  'Scoped UIA nodes: '+$clipProbeNodes.Count
  if ($clipProbeNodes.Count -eq 0) { throw 'Visible application exposed no UIA descendants' }
  $clipProbeSnapshot=@(foreach ($clipProbeNode in $clipProbeNodes) {
    $clipProbeCurrent=$clipProbeNode.Current
    [pscustomobject]@{Type=$clipProbeCurrent.ControlType.ProgrammaticName;Name=$clipProbeCurrent.Name;Focusable=$clipProbeCurrent.IsKeyboardFocusable;Enabled=$clipProbeCurrent.IsEnabled}
  })
  $clipProbeDividerName=[regex]::Unescape('\u8c03\u6574\u5206\u680f\u5bbd\u5ea6')
  $clipProbeDividers=@($clipProbeSnapshot | Where-Object { $_.Type -eq 'ControlType.Separator' })
  if ($clipProbeDividers.Count -ne 2 -or @($clipProbeDividers | Where-Object { $_.Name -ne $clipProbeDividerName }).Count -ne 0) { throw 'Pane dividers are missing their localized accessible names' }
  $clipProbeSettingsName=[regex]::Unescape('\u8bbe\u7f6e')
  $clipProbeSettings=$clipProbeWindow.FindFirst([System.Windows.Automation.TreeScope]::Descendants,
    (New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::NameProperty,$clipProbeSettingsName)))
  if ($null -eq $clipProbeSettings -or -not $clipProbeSettings.Current.IsKeyboardFocusable) { throw 'Settings button not exposed or focusable' }
  $clipProbeSettings.SetFocus()
  ([System.Windows.Automation.InvokePattern]$clipProbeSettings.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern)).Invoke()
  Start-Sleep -Milliseconds 300
  $clipProbeDialogNodes=$clipProbeWindow.FindAll([System.Windows.Automation.TreeScope]::Descendants,[System.Windows.Automation.Condition]::TrueCondition)
  $clipProbeCloseName=[regex]::Unescape('\u5173\u95ed')
  $clipProbeClose=$clipProbeWindow.FindFirst([System.Windows.Automation.TreeScope]::Descendants,
    (New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::NameProperty,$clipProbeCloseName)))
  if ($null -eq $clipProbeClose) { throw 'Invoking Settings did not expose its close action' }
  ([System.Windows.Automation.InvokePattern]$clipProbeClose.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern)).Invoke()
  Start-Sleep -Milliseconds 200
  $clipProbeRestored=$clipProbeWindow.FindFirst([System.Windows.Automation.TreeScope]::Descendants,
    (New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::NameProperty,$clipProbeSettingsName)))
  if ($null -eq $clipProbeRestored) { throw 'Settings trigger missing after close' }
  if (-not $clipProbeRestored.Current.HasKeyboardFocus) {
    if ($RequireFocus) { throw 'Native keyboard focus restoration not verified; use an unlocked interactive session' }
    Write-Warning 'Keyboard focus restoration NOT VERIFIED; rerun with -RequireFocus in an unlocked interactive session'
  } else { 'Native UIA focus restoration passed' }
  'Settings invoke/close passed; modal UIA nodes: '+$clipProbeDialogNodes.Count
  $clipProbeSnapshot | ConvertTo-Json -Compress
} finally {
  if (-not $clipProbeProcess.HasExited) {
    if ($clipProbeHandle -ne [IntPtr]::Zero) { [void][ClipOwnedWindow]::PostMessage($clipProbeHandle,0x10,[IntPtr]::Zero,[IntPtr]::Zero) }
    if (-not $clipProbeProcess.WaitForExit(5000)) { Stop-Process -Id $clipProbeProcess.Id }
  }
}
