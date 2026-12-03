$ErrorActionPreference = 'Stop'
$testDir = Join-Path $PSScriptRoot ('output/capture-test-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $testDir | Out-Null
$utf8 = New-Object System.Text.UTF8Encoding($false)
$cases = @(
  @{name='xhtml'; content='<content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><h2>Heading</h2><ul><li>Item</li></ul></div></content>'; expected='<h2 xmlns="http://www.w3.org/1999/xhtml">Heading</h2>'},
  @{name='text'; content='<content type="text">&lt;script&gt;literal&lt;/script&gt;</content>'; expected='&lt;script&gt;literal&lt;/script&gt;'},
  @{name='html'; content='<content type="html">&lt;p&gt;Paragraph&lt;/p&gt;</content>'; expected='<p>Paragraph</p>'}
)
foreach ($case in $cases) {
  $name='capture-test-' + $case.name
  $inputPath=Join-Path $testDir ($case.name+'.xml')
  $xml='<feed xmlns="http://www.w3.org/2005/Atom"><entry><link href="/article"/>'+$case.content+'</entry></feed>'
  [IO.File]::WriteAllText($inputPath,$xml,$utf8)
  & (Join-Path $PSScriptRoot 'capture-feed.ps1') -FeedUrl https://example.com/feed -Name $name -InputFile $inputPath -Count 1
  $snapshot=Get-Content -Raw -Encoding UTF8 (Join-Path $PSScriptRoot "output/real-$name-0.json") | ConvertFrom-Json
  if (!$snapshot.content.Contains($case.expected)) { throw "Content structure lost in $($case.name): $($snapshot.content)" }
  if ($snapshot.article_url -ne 'https://example.com/article') { throw 'Article URL resolution failed' }
}
Write-Output 'Atom XHTML, literal text, and HTML snapshot checks passed'
