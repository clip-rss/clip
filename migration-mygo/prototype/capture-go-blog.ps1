# Capture public article snapshots only into the ignored output directory.
$ErrorActionPreference = 'Stop'
$captureDir = Join-Path $PSScriptRoot 'output'
New-Item -ItemType Directory -Force -Path $captureDir | Out-Null
$feedPath = Join-Path $captureDir 'go-blog-feed.atom'
Invoke-WebRequest -UseBasicParsing -Uri 'https://go.dev/blog/feed.atom' -OutFile $feedPath -TimeoutSec 30
[xml]$feed = Get-Content -Raw -Encoding UTF8 -LiteralPath $feedPath
$entries = @($feed.feed.entry)
$manifest = @()
$utf8 = New-Object System.Text.UTF8Encoding($false)
for ($i = 0; $i -lt [Math]::Min(3, $entries.Count); $i++) {
  $entry = $entries[$i]
  $link = @($entry.link)[0].href
  $body = $entry.content.InnerText
  if (!$body) { $body = [string]$entry.content }
  if (!$body) { throw 'Atom entry has no content' }
  $snapshot = @{ article_url = $link; content = $body; full_content = ''; use_full_content = $false }
  $path = Join-Path $captureDir "real-go-blog-$i.json"
  [System.IO.File]::WriteAllText($path, ($snapshot | ConvertTo-Json -Depth 4), $utf8)
  $manifest += @{ path = [System.IO.Path]::GetFileName($path); title = [string]$entry.title; article_url = $link; sha256 = (Get-FileHash -Algorithm SHA256 -LiteralPath $path).Hash }
}
$record = @{ source = 'https://go.dev/blog/feed.atom'; captured_utc = [DateTime]::UtcNow.ToString('o'); feed_sha256 = (Get-FileHash -Algorithm SHA256 -LiteralPath $feedPath).Hash; articles = $manifest }
[System.IO.File]::WriteAllText((Join-Path $captureDir 'real-go-blog-manifest.json'), ($record | ConvertTo-Json -Depth 5), $utf8)
