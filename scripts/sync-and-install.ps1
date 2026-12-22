param(
  [string]$Go = $env:CLOUDY_GO,
  [string]$GoModCache = $env:CLOUDY_GOMODCACHE,
  [string]$InstallDir = $(if ($env:CLOUDY_INSTALL_DIR) { $env:CLOUDY_INSTALL_DIR } elseif ($env:LOCALAPPDATA) { Join-Path $env:LOCALAPPDATA 'Cloudy' } else { Join-Path (Split-Path -Parent $PSScriptRoot) 'dist' }),
  [string]$Git = $env:CLOUDY_GIT,
  [switch]$SyncUpstream,
  [switch]$SkipTests,
  [switch]$NoLaunch
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if ($Go) {
  if (-not (Test-Path -LiteralPath $Go)) {
    $cmd = Get-Command $Go -ErrorAction SilentlyContinue
    if (-not $cmd) { throw "Go toolchain not found: $Go (set -Go or CLOUDY_GO, or add go to PATH)" }
    $Go = $cmd.Source
  }
} else {
  $cmd = Get-Command go -ErrorAction SilentlyContinue
  if (-not $cmd) { throw "Go toolchain not found in PATH (set -Go or CLOUDY_GO)" }
  $Go = $cmd.Source
}
if ($GoModCache) {
  $env:GOMODCACHE = $GoModCache
}
$env:CGO_ENABLED = '0'

if ($Git) {
  if (-not (Test-Path -LiteralPath $Git)) {
    $gitCmd = Get-Command $Git -ErrorAction SilentlyContinue
    if (-not $gitCmd) { throw "git not found: $Git (set -Git or CLOUDY_GIT, or add git to PATH)" }
    $Git = $gitCmd.Source
  }
} else {
  $gitCmd = Get-Command git -ErrorAction SilentlyContinue
  if ($gitCmd) { $Git = $gitCmd.Source }
}

if ($SyncUpstream) {
  if (-not $Git) { throw "git not found in PATH (set -Git or CLOUDY_GIT)" }
  Write-Host "==> Fetching upstream nya-owo/cloudy..."
  & $Git fetch upstream --no-tags --prune '+refs/tags/v*:refs/upstream-tags/v*' '+refs/heads/main:refs/remotes/upstream/main'
  if ($LASTEXITCODE -ne 0) { throw "git fetch upstream failed" }
  $latest = (& $Git for-each-ref --sort=-v:refname --format='%(refname:short)' refs/upstream-tags | ForEach-Object { $_ -replace '^upstream-tags/', '' } | Where-Object { $_ -match '^v[0-9]+\.[0-9]+\.[0-9]+$' } | Select-Object -First 1)
  if (-not $latest) { throw "Could not find latest upstream release tag" }
  Write-Host "==> Merging refs/upstream-tags/$latest into current branch..."
  $savedUpdates = (Get-Content -LiteralPath 'mygo.json' -Raw -Encoding UTF8 | ConvertFrom-Json).updates
  $savedReadme = Get-Content -LiteralPath 'README.md' -Raw -Encoding UTF8
  $savedChangelog = Get-Content -LiteralPath 'CHANGELOG.md' -Raw -Encoding UTF8
  & $Git merge --no-edit "refs/upstream-tags/$latest"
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
  & $Go test -count=1 ./internal/app -run 'TestAIDJ|TestPersonalFM|TestDJAudio|TestPlayerBar|TestCornersKeepToFour|TestHoversTakeTheSet'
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
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item -LiteralPath $built -Destination $targetExe -Force
Get-Item -LiteralPath $targetExe | Select-Object FullName, Length, LastWriteTime

if (-not $NoLaunch) {
  Write-Host "==> Launching Cloudy..."
  Start-Process -FilePath $targetExe -WorkingDirectory $InstallDir
}
