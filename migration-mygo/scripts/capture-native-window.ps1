param(
  [Parameter(Mandatory = $true)][int]$ProbeProcessId,
  [Parameter(Mandatory = $true)][string]$OutputPath,
  [string]$WindowTitle = 'Clip',
  [switch]$VisibleWindow
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ClipWindowCapture {
  [StructLayout(LayoutKind.Sequential)] public struct Rect { public int Left, Top, Right, Bottom; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr window, out Rect rect);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr window, IntPtr dc, uint flags);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr window);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr window, int command);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr window, uint message, IntPtr wParam, IntPtr lParam);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr window, out uint process);
  public delegate bool WindowCallback(IntPtr window, IntPtr data);
  [DllImport("user32.dll")] public static extern bool EnumWindows(WindowCallback callback, IntPtr data);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetWindowText(IntPtr window, System.Text.StringBuilder title, int size);
  public static IntPtr FindProbe(uint process, string requestedTitle) {
    IntPtr found=IntPtr.Zero;
    EnumWindows((window,data)=>{
      uint owner; GetWindowThreadProcessId(window,out owner);
      var title=new System.Text.StringBuilder(256); GetWindowText(window,title,256);
      if(owner==process && title.ToString()==requestedTitle) { found=window; return false; }
      return true;
    },IntPtr.Zero);
    return found;
  }
}
'@
$probe = Get-Process -Id $ProbeProcessId
$window = [ClipWindowCapture]::FindProbe($ProbeProcessId, $WindowTitle)
if ($window -eq [IntPtr]::Zero) { throw 'Probe has no main window handle' }
[uint32]$owner = 0
[void][ClipWindowCapture]::GetWindowThreadProcessId($window, [ref]$owner)
if ($owner -ne $ProbeProcessId) { throw 'Window owner does not match requested process' }
$rect = New-Object ClipWindowCapture+Rect
if ($VisibleWindow) {
  [void][ClipWindowCapture]::SetProcessDPIAware()
  [void][ClipWindowCapture]::ShowWindow($window, 9)
  [void][ClipWindowCapture]::SetForegroundWindow($window)
  Start-Sleep -Milliseconds 500
  if ([ClipWindowCapture]::GetForegroundWindow() -ne $window) { throw 'Probe is not foreground; refusing screen capture' }
}
if (![ClipWindowCapture]::GetWindowRect($window, [ref]$rect)) { throw 'GetWindowRect failed' }
$bitmap = New-Object System.Drawing.Bitmap(($rect.Right - $rect.Left), ($rect.Bottom - $rect.Top))
$graphics = [System.Drawing.Graphics]::FromImage($bitmap)
try {
  if ($VisibleWindow) {
    $graphics.CopyFromScreen($rect.Left, $rect.Top, 0, 0, $bitmap.Size)
    if ([ClipWindowCapture]::GetForegroundWindow() -ne $window) { throw 'Foreground changed during capture; refusing frame' }
  } else {
    $dc = $graphics.GetHdc()
    try { $captured = [ClipWindowCapture]::PrintWindow($window, $dc, 2) }
    finally { $graphics.ReleaseHdc($dc) }
    if (!$captured) { throw 'PrintWindow failed' }
  }
  $nonBlack = $false
  for ($x = 0; $x -lt $bitmap.Width; $x += 16) {
    for ($y = 0; $y -lt $bitmap.Height; $y += 16) {
      $pixel = $bitmap.GetPixel($x, $y)
      if ($pixel.R -gt 8 -or $pixel.G -gt 8 -or $pixel.B -gt 8) { $nonBlack = $true; break }
    }
    if ($nonBlack) { break }
  }
  if (!$nonBlack) { throw 'Capture returned an empty black frame; cannot use as visual evidence' }
  $bitmap.Save([System.IO.Path]::GetFullPath($OutputPath), [System.Drawing.Imaging.ImageFormat]::Png)
} finally { $graphics.Dispose(); $bitmap.Dispose() }
