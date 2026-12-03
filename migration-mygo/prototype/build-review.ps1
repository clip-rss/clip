$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
  if ($env:GOOS -and $env:GOOS -ne 'windows') { throw 'Clear GOOS before building the Windows review bundle' }
  if ($env:GOARCH -and $env:GOARCH -ne 'amd64') { throw 'Clear GOARCH before building the Windows amd64 review bundle' }
  if ($env:GOFLAGS) { throw 'Clear GOFLAGS so the review build uses only its explicit build flags' }
  & go test -tags mygo_nowebview -timeout 3m ./...
  if ($LASTEXITCODE -ne 0) { throw 'Prototype tests failed' }
  $baseFlags = '-X github.com/egoist/mygo.production=1'
  $targets = @(
    @{name='reader'; package='.'; flags=$baseFlags},
    @{name='list'; package='./cmd/listprobe'; flags=$baseFlags},
    @{name='desktop'; package='./cmd/desktopprobe'; flags=($baseFlags+' -X github.com/egoist/mygo.packageUpdateFeed=probe:disabled-network -X github.com/egoist/mygo.packageUpdateKey=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= -X github.com/egoist/mygo.packageVersion=0.0.1 -X github.com/egoist/mygo.packageIdentifier=clip.phase01.probe')}
  )
  $bundle = Join-Path $PSScriptRoot ('output/review-'+[DateTime]::UtcNow.ToString('yyyyMMdd-HHmmss')+'-'+[guid]::NewGuid().ToString('N').Substring(0,8))
  New-Item -ItemType Directory -Path $bundle | Out-Null
  $records = @()
  foreach ($target in $targets) {
    $path = Join-Path $bundle ($target.name+'.exe')
    & go build -tags production,mygo_nowebview -ldflags $target.flags -o $path $target.package
    if ($LASTEXITCODE -ne 0) { throw "Build failed: $($target.name)" }
    $records += @{name=$target.name;file=[IO.Path]::GetFileName($path);sha256=(Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash;link_flags=$target.flags}
  }
  $manifest = @{built_utc=[DateTime]::UtcNow.ToString('o');toolchain=(& go version);platform='windows/amd64';tags='production,mygo_nowebview';artifacts=$records}
  $utf8 = New-Object System.Text.UTF8Encoding($false)
  [IO.File]::WriteAllText((Join-Path $bundle 'manifest.json'),($manifest | ConvertTo-Json -Depth 5),$utf8)
  $instructions = @'
本目录为同批构建的阶段 01 验收原型。manifest.json 记录各 exe 哈希。
reader.exe -reader：正文/锚点/表格/嵌套媒体；09 和 10 样本重点核对。
list.exe：10000 条可变高度列表，检查跳到 5000、末尾、摘要重排和缩放。
desktop.exe：通知显示/点击恢复、红点设置/清除、更新四个场景。
更新源为内存模拟；进度场景生成字节后中断，可重试/取消；其他下载拒绝，无更新包，不会安装。
实机核对还包括中文 IME、Tab 焦点、CJK/emoji、高 DPI、文本选择复制和媒体停止。
此文件不是验收结果；请按程序和项目记录实际观察。
'@
  [IO.File]::WriteAllText((Join-Path $bundle 'README.txt'),$instructions,$utf8)
  Write-Output $bundle
} finally { Pop-Location }
