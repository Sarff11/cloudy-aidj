param(
  [string]$Go,
  [string]$GoModCache,
  [string]$InstallDir,
  [switch]$SyncUpstream,
  [switch]$SkipTests,
  [switch]$NoLaunch,
  [string]$Git,
  [switch]$CheckOnly
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

# Resolve caller-supplied paths before switching to the repository directory.
function Resolve-CloudyTool([string]$Name, [string]$Path, [string[]]$Fallbacks) {
  if ($Path) {
    $Path = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path)
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
      throw "Invalid -$Name executable: $Path"
    }
    return $Path
  }
  $cmd = Get-Command "$Name.exe" -CommandType Application -ErrorAction SilentlyContinue |
    Select-Object -First 1
  if ($cmd) { return $cmd.Source }
  foreach ($candidate in $Fallbacks) {
    if (Test-Path -LiteralPath $candidate -PathType Leaf) { return $candidate }
  }
  throw "$Name.exe not found. Add it to PATH or specify -$Name with the executable path."
}

$Go = Resolve-CloudyTool Go $Go @(
  if ($env:GOROOT) { Join-Path $env:GOROOT 'bin\go.exe' }
  Join-Path $env:ProgramFiles 'Go\bin\go.exe'
)
if ($SyncUpstream) {
  $Git = Resolve-CloudyTool Git $Git @(
    Join-Path $env:LOCALAPPDATA 'Programs\Git\cmd\git.exe'
    Join-Path $env:ProgramFiles 'Git\cmd\git.exe'
  )
}
if ($GoModCache) {
  $GoModCache = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($GoModCache)
  if (Test-Path -LiteralPath $GoModCache -PathType Leaf) { throw "Not a directory: $GoModCache" }
}

# Use the same per-user uninstall record and default directory as the MyGo installer.
if (-not $InstallDir) {
  $config = Get-Content -LiteralPath (Join-Path $root 'mygo.json') -Raw -Encoding UTF8 | ConvertFrom-Json
  $key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\' + $config.identifier
  $InstallDir = (Get-ItemProperty -LiteralPath $key -ErrorAction SilentlyContinue).InstallLocation
  if (-not $InstallDir) { $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\Cloudy' }
}
$InstallDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($InstallDir)
if (Test-Path -LiteralPath $InstallDir -PathType Leaf) { throw "Not a directory: $InstallDir" }
$targetExe = Join-Path $InstallDir 'Cloudy.exe'
if (Test-Path -LiteralPath $targetExe -PathType Container) { throw "Target is a directory: $targetExe" }
if ($CheckOnly) {
  if (-not $GoModCache) { $GoModCache = $env:GOMODCACHE }
  return [pscustomobject]@{
    Go = $Go
    Git = $Git
    GoModCache = $GoModCache
    InstallDir = $InstallDir
    TargetExe = $targetExe
  }
}
Write-Host "Go: $Go"
if ($SyncUpstream) { Write-Host "Git: $Git" }
if ($GoModCache) { Write-Host "GOMODCACHE: $GoModCache" }
Write-Host "Target: $targetExe"

$oldPath = $env:PATH
$oldCache = $env:GOMODCACHE
$oldCGO = $env:CGO_ENABLED
Push-Location -LiteralPath $root
try {
  $env:CGO_ENABLED = '0'
  $env:PATH = (Split-Path -Parent $Go) + ';' + $env:PATH
  if ($SyncUpstream) { $env:PATH = (Split-Path -Parent $Git) + ';' + $env:PATH }
  if ($GoModCache) { $env:GOMODCACHE = $GoModCache }

  if ($SyncUpstream) {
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
    $found = Get-ChildItem -LiteralPath (Join-Path $root 'build') -Recurse -Filter 'Cloudy.exe' -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $found) { throw "Built Cloudy.exe not found under build/" }
    $built = $found.FullName
  }
} finally {
  Pop-Location
  $env:PATH = $oldPath
  $env:GOMODCACHE = $oldCache
  $env:CGO_ENABLED = $oldCGO
}

[void][System.IO.Directory]::CreateDirectory($InstallDir)
$backupDir = Join-Path $root 'backup'
if (Test-Path -LiteralPath $targetExe -PathType Leaf) {
  [void][System.IO.Directory]::CreateDirectory($backupDir)
  $origBackup = Join-Path $backupDir 'Cloudy-original.exe'
  if (-not (Test-Path -LiteralPath $origBackup)) {
    Write-Host "==> Backing up original Cloudy.exe to $origBackup"
    Copy-Item -LiteralPath $targetExe -Destination $origBackup
  }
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
