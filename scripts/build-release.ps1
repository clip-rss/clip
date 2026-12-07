param(
    [string]$Output = "bin/dist"
)
$ErrorActionPreference = 'Stop'

# Windows PowerShell 5.1 turns a native command's stderr into ErrorRecords; with
# $ErrorActionPreference = 'Stop' a successful `mygo build` — which prints its
# progress banner to stderr — aborts the script. Run native tools with
# 'Continue' and judge success by exit code instead.
function Invoke-Native {
    param([scriptblock]$Command)
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        & $Command 2>&1 | ForEach-Object {
            if ($_ -is [System.Management.Automation.ErrorRecord]) {
                Write-Host $_.Exception.Message
            }
            else {
                Write-Host ([string]$_)
            }
        }
    }
    finally {
        $ErrorActionPreference = $previous
    }
}

$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $manifest = Get-Content -Raw -Encoding UTF8 (Join-Path $root "mygo.json") | ConvertFrom-Json
    $version = $manifest.version
    if (-not $version) { throw "mygo.json is missing version" }

    $env:GOTOOLCHAIN = "go1.27.3"
    $env:GOFLAGS = "-tags=production,mygo_nowebview"
    $buildDir = Join-Path "bin/mygo" "windows-amd64"
    $exe = Join-Path $buildDir "Clip.exe"

    Write-Host "Checking native UI lifetimes..."
    Invoke-Native { go tool mygo vet ./cmd/clip-mygo }
    if ($LASTEXITCODE -ne 0) { throw "mygo vet failed" }

    Write-Host "Building production Windows package (tags: production,mygo_nowebview)..."
    Invoke-Native { go tool mygo build -platform windows/amd64 }
    if ($LASTEXITCODE -ne 0) { throw "mygo build failed" }
    if (-not (Test-Path $exe)) { throw "Missing build output: $exe" }

    $bytes = [System.IO.File]::ReadAllBytes($exe)
    $text = [System.Text.Encoding]::ASCII.GetString($bytes)
    foreach ($needle in @("WebView2Loader.dll", "msedgewebview2.exe", "CreateCoreWebView2EnvironmentWithOptions", "WEBVIEW2_USER_DATA_FOLDER", "internal/webview2", "wailsapp/wails")) {
        if ($text.Contains($needle)) {
            throw "Production binary still links $needle"
        }
    }
    Write-Host "Verified: no WebView2 or Wails runtime strings in Clip.exe"

    New-Item -ItemType Directory -Force -Path $Output | Out-Null
    $zip = Join-Path $Output "Clip-windows-amd64.zip"
    if (Test-Path $zip) { Remove-Item -Force $zip }
    # The updater selects an asset whose name contains windows + amd64 and
    # installs a single executable; companion DLLs are refused by the native
    # helper, and this build has none.
    Compress-Archive -Path $exe -DestinationPath $zip -CompressionLevel Optimal
    $setup = Get-ChildItem -Path $buildDir -Filter "clip-setup-*.exe" | Select-Object -First 1
    if ($setup) {
        Copy-Item -Force $setup.FullName (Join-Path $Output $setup.Name)
    }
    Copy-Item -Force $exe (Join-Path $Output "Clip.exe")

    # The macOS candidate is built separately with mygo build -platform darwin/arm64
    # -skip-dmg, because signing and DMG creation need a Mac.
    $macApp = Join-Path "bin/mygo" "darwin-arm64/Clip.app"
    $macZip = $null
    if (Test-Path $macApp) {
        $macZipName = "Clip-darwin-arm64.zip"
        $macZip = Join-Path (Resolve-Path $Output).Path $macZipName
        if (Test-Path $macZip) { Remove-Item -Force $macZip }
        # Compress-Archive in Windows PowerShell 5.1 writes backslash entry names,
        # which macOS unzip treats as literal characters. bsdtar writes '/'.
        Push-Location (Split-Path $macApp -Parent)
        try {
            # Resolve System32 explicitly: when PATH carries a Git/MSYS tar,
            # "tar.exe" means that one, and it cannot read Windows paths.
            $bsdtar = Join-Path $env:SystemRoot "System32/tar.exe"
            if (-not (Test-Path $bsdtar)) { throw "Missing Windows tar.exe: $bsdtar" }
            & $bsdtar -a -c -f $macZip (Split-Path $macApp -Leaf)
            if ($LASTEXITCODE -ne 0) { throw "tar failed for macOS bundle" }
            # Windows has no POSIX execute bit, so bsdtar stores 0666 for the
            # Mach-O. Finder then reports the app cannot be opened. Write the
            # modes the bundle expects.
            Add-Type -AssemblyName System.IO.Compression.FileSystem
            $bundleExe = Split-Path $macApp -Leaf
            $archive = [System.IO.Compression.ZipFile]::Open($macZip, 'Update')
            try {
                foreach ($entry in $archive.Entries) {
                    if ([string]::IsNullOrEmpty($entry.Name)) { $mode = 0x41ED }      # 040755
                    elseif ($entry.FullName -eq "$bundleExe/Contents/MacOS/$bundleExe") { $mode = 0x81ED } # 0100755
                    else { $mode = 0x81A4 }                                          # 0100644
                    $entry.ExternalAttributes = [int]($mode -shl 16)
                }
            }
            finally {
                $archive.Dispose()
            }
        }
        finally {
            Pop-Location
        }
        Write-Host "Added unsigned macOS candidate: $macZipName (signing/DMG pending on macOS)"
    }

    $sums = @()
    foreach ($name in @("Clip-windows-amd64.zip", "Clip.exe") + $(if ($setup) { @($setup.Name) } else { @() }) + $(if ($macZip) { @($macZipName) } else { @() })) {
        $path = Join-Path $Output $name
        $hash = (Get-FileHash -Algorithm SHA256 $path).Hash
        $sums += ("{0}  {1}" -f $hash, $name)
    }
    $sumsPath = Join-Path $Output "SHA256SUMS"
    Set-Content -Path $sumsPath -Value $sums -Encoding ASCII

    $exeHash = (Get-FileHash -Algorithm SHA256 $exe).Hash
    $zipHash = (Get-FileHash -Algorithm SHA256 $zip).Hash
    $metadata = [ordered]@{
        builtAt = (Get-Date).ToUniversalTime().ToString("o")
        goVersion = (& go version)
        goToolchain = $env:GOTOOLCHAIN
        buildTags = $env:GOFLAGS
        productName = "Clip"
        identifier = "io.github.cliprss.clip"
        version = $version
        executable = "Clip.exe"
        executableSHA256 = $exeHash
        webview2 = "absent"
        updateAsset = "Clip-windows-amd64.zip"
        updateAssetSHA256 = $zipHash
        installer = $(if ($setup) { $setup.Name } else { $null })
        macosBundle = $(if ($macZip) { "Clip-darwin-arm64.zip" } else { $null })
        macosBundleSHA256 = $(if ($macZip) { (Get-FileHash -Algorithm SHA256 $macZip).Hash } else { $null })
        macosSigning = "unsigned: signing and DMG require macOS"
        os = (Get-CimInstance Win32_OperatingSystem).Caption
        osVersion = (Get-CimInstance Win32_OperatingSystem).Version
        host = $env:COMPUTERNAME
    }
    $metadata | ConvertTo-Json | Set-Content -Path (Join-Path $Output "metadata.json") -Encoding UTF8
    Write-Host ""
    Write-Host "Artifacts in ${Output}:"
    Get-ChildItem $Output | Format-Table Name, Length
    Write-Host "Clip.exe SHA256: $exeHash"
}
finally {
    Pop-Location
}
