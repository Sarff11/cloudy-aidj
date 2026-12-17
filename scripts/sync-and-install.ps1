param(
  [string]$Go = 'E:\codex工作区\toolchain\go\bin\go.exe',
  [string]$GoModCache = 'E:\codex工作区\work\cloudy-aidj\gomodcache',
  [string]$InstallDir = 'E:\Cloudy',
  [switch]$SyncUpstream,
  [switch]$SkipTests,
  [switch]$NoLaunch
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not (Test-Path -LiteralPath $Go)) {
  $cmd = Get-Command go -ErrorAction SilentlyContinue
  if (-not $cmd) { throw "Go toolchain not found: $Go" }
  $Go = $cmd.Source
}
if ($GoModCache -and (Test-Path -LiteralPath $GoModCache)) {
  $env:GOMODCACHE = $GoModCache
}
$env:CGO_ENABLED = '0'

$git = 'C:\Users\yms15\AppData\Local\Programs\Git\cmd\git.exe'
if (-not (Test-Path -LiteralPath $git)) {
  $gitCmd = Get-Command git -ErrorAction SilentlyContinue
  if ($gitCmd) { $git = $gitCmd.Source }
}

if ($SyncUpstream) {
  if (-not $git) { throw "git not found" }
  Write-Host "==> Fetching upstream nya-owo/cloudy..."
  & $git fetch upstream --no-tags --prune '+refs/tags/v*:refs/upstream-tags/v*' '+refs/heads/main:refs/remotes/upstream/main'
  if ($LASTEXITCODE -ne 0) { throw "git fetch upstream failed" }
  $latest = (& $git for-each-ref --sort=-v:refname --format='%(refname:short)' refs/upstream-tags | ForEach-Object { $_ -replace '^upstream-tags/', '' } | Where-Object { $_ -match '^v[0-9]+\.[0-9]+\.[0-9]+$' } | Select-Object -First 1)
  if (-not $latest) { throw "Could not find latest upstream release tag" }
  Write-Host "==> Merging refs/upstream-tags/$latest into current branch..."
  $savedUpdates = (Get-Content -LiteralPath 'mygo.json' -Raw -Encoding UTF8 | ConvertFrom-Json).updates
  $savedReadme = Get-Content -LiteralPath 'README.md' -Raw -Encoding UTF8
  $savedChangelog = Get-Content -LiteralPath 'CHANGELOG.md' -Raw -Encoding UTF8
  & $git merge --no-edit "refs/upstream-tags/$latest"
  if ($LASTEXITCODE -ne 0) {
    throw "Merge conflict while syncing $latest. Resolve conflicts, keep your fork's updates config in mygo.json, README.md, and CHANGELOG.md, and re-run without -SyncUpstream."
  }
  # Ensure upstream never overwrites updates config, custom README, or fork-only CHANGELOG
  $cfg = Get-Content -LiteralPath 'mygo.json' -Raw -Encoding UTF8 | ConvertFrom-Json
  if ($null -eq $savedUpdates) {
    $cfg.PSObject.Properties.Remove('updates')
  } else {
    $cfg | Add-Member -NotePropertyName updates -NotePropertyValue $savedUpdates -Force
  }
  $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
  [System.IO.File]::WriteAllText((Join-Path $root 'mygo.json'), (($cfg | ConvertTo-Json -Depth 10) -replace "`r`n", "`n") + "`n", $utf8NoBom)
  [System.IO.File]::WriteAllText((Join-Path $root 'README.md'), ($savedReadme -replace "`r`n", "`n"), $utf8NoBom)
  [System.IO.File]::WriteAllText((Join-Path $root 'CHANGELOG.md'), ($savedChangelog -replace "`r`n", "`n"), $utf8NoBom)
}

if (-not $SkipTests) {
  Write-Host "==> Running go vet & AI DJ tests..."
  & $Go vet ./internal/... ./scripts/...
  if ($LASTEXITCODE -ne 0) { throw "go vet failed" }
  & $Go test -count=1 ./internal/netease ./internal/player
  if ($LASTEXITCODE -ne 0) { throw "netease/player tests failed" }
  & $Go test -count=1 ./internal/app -run 'TestAIDJ|TestPersonalFMAIDJ|TestDJAudio|TestPlayerBar|TestCornersKeepToFour|TestHoversTakeTheSet'
  if ($LASTEXITCODE -ne 0) { throw "app tests failed" }
}

Write-Host "==> Building Windows production Cloudy.exe via mygo..."
& $Go tool mygo build -platform windows/amd64
if ($LASTEXITCODE -ne 0) { throw "mygo build failed" }

$built = Join-Path $root 'build\windows-amd64\Cloudy.exe'
if (-not (Test-Path -LiteralPath $built)) {
  $found = Get-ChildItem (Join-Path $root 'build') -Recurse -Filter 'Cloudy.exe' -ErrorAction SilentlyContinue | Select-Object -First 1
  if (-not $found) { throw "Built Cloudy.exe not found under build/" }
  $built = $found.FullName
}

$targetExe = Join-Path $InstallDir 'Cloudy.exe'
$backupDir = Join-Path $root 'backup'
New-Item -ItemType Directory -Force -Path $backupDir | Out-Null
$origBackup = Join-Path $backupDir 'Cloudy-original-1.5.2.exe'
if ((Test-Path -LiteralPath $targetExe) -and -not (Test-Path -LiteralPath $origBackup)) {
  Write-Host "==> Backing up original Cloudy.exe to $origBackup"
  Copy-Item -LiteralPath $targetExe -Destination $origBackup -Force
}

Write-Host "==> Stopping running Cloudy.exe..."
Get-Process -Name 'Cloudy' -ErrorAction SilentlyContinue | ForEach-Object {
  try {
    if ($_.Path -and $_.Path.Equals($targetExe, [StringComparison]::OrdinalIgnoreCase)) {
      if ($_.CloseMainWindow()) { [void]$_.WaitForExit(3000) }
      if (-not $_.HasExited) { Stop-Process -Id $_.Id -Force }
    }
  } catch {}
}
Start-Sleep -Milliseconds 500

Write-Host "==> Installing $built -> $targetExe"
Copy-Item -LiteralPath $built -Destination $targetExe -Force
Get-Item -LiteralPath $targetExe | Select-Object FullName, Length, LastWriteTime

if (-not $NoLaunch) {
  Write-Host "==> Launching Cloudy..."
  Start-Process -FilePath $targetExe -WorkingDirectory $InstallDir
}
