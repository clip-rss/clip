param(
  [Parameter(Mandatory=$true)][uri]$FeedUrl,
  [Parameter(Mandatory=$true)][ValidatePattern('^[a-z0-9-]+$')][string]$Name,
  [ValidateRange(1,10)][int]$Count = 3,
  [string]$InputFile
)
$ErrorActionPreference = 'Stop'
if ($FeedUrl.Scheme -ne 'https') { throw 'Feed URL must use HTTPS' }
$captureDir = Join-Path $PSScriptRoot 'output'
New-Item -ItemType Directory -Force -Path $captureDir | Out-Null
$feedPath = Join-Path $captureDir "$Name-feed.xml"
if ($InputFile) {
  if ([IO.Path]::GetFullPath($InputFile) -ne [IO.Path]::GetFullPath($feedPath)) {
    Copy-Item -LiteralPath $InputFile -Destination $feedPath
  }
} else {
  Invoke-WebRequest -UseBasicParsing -Uri $FeedUrl -OutFile $feedPath -TimeoutSec 30
}
# Disable external entity resolution even for public feeds.
$feed = New-Object System.Xml.XmlDocument
$feed.XmlResolver = $null
$feed.Load($feedPath)
$entries = @($feed.SelectNodes('/*[local-name()="feed"]/*[local-name()="entry"] | /rss/channel/item'))
if ($entries.Count -eq 0) { throw 'No RSS/Atom entries found' }
$manifest = @()
$utf8 = New-Object System.Text.UTF8Encoding($false)
for ($i=0; $i -lt [Math]::Min($Count,$entries.Count); $i++) {
  $entry=$entries[$i]
  $content=$entry.SelectSingleNode('*[local-name()="encoded" or local-name()="content"]')
  $kind='content'
  if (!$content) { $content=$entry.SelectSingleNode('*[local-name()="description" or local-name()="summary"]'); $kind='summary' }
  if (!$content -or !$content.InnerText.Trim()) { throw 'Entry has no body' }
	$body = $content.InnerText
	if ($content.NamespaceURI -eq 'http://www.w3.org/2005/Atom') {
	  switch ($content.GetAttribute('type')) {
	    'xhtml' {
	      $wrapper = $content.SelectSingleNode('*[local-name()="div" and namespace-uri()="http://www.w3.org/1999/xhtml"]')
	      if (!$wrapper) { throw 'Atom XHTML content requires an XHTML div' }
	      $body = $wrapper.InnerXml
	    }
	    { $_ -eq '' -or $_ -eq 'text' } { $body = '<p>' + [System.Net.WebUtility]::HtmlEncode($body) + '</p>' }
	    'html' { }
	    default { throw 'Unsupported Atom content type; refusing lossy snapshot' }
	  }
	}
  $link=$entry.SelectSingleNode('*[local-name()="link" and (not(@rel) or @rel="alternate")]')
  if (!$link) { throw 'Entry has no article link' }
  $articleUrl=$link.InnerText
  if ($link.HasAttribute('href')) { $articleUrl=$link.GetAttribute('href') }
  $articleUri=[uri]::new($FeedUrl,$articleUrl)
  if ($articleUri.Scheme -notin @('http','https')) { throw 'Invalid article URL' }
  $snapshot=@{article_url=$articleUri.AbsoluteUri;content=$body;full_content='';use_full_content=$false}
  $path=Join-Path $captureDir "real-$Name-$i.json"
  [IO.File]::WriteAllText($path,($snapshot | ConvertTo-Json -Depth 4),$utf8)
  $manifest+=@{path=[IO.Path]::GetFileName($path);body_kind=$kind;article_url=$articleUri.AbsoluteUri;sha256=(Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash}
}
$record=@{source=$FeedUrl.AbsoluteUri;captured_utc=[DateTime]::UtcNow.ToString('o');feed_sha256=(Get-FileHash -LiteralPath $feedPath -Algorithm SHA256).Hash;articles=$manifest}
[IO.File]::WriteAllText((Join-Path $captureDir "$Name-manifest.json"),($record | ConvertTo-Json -Depth 5),$utf8)
