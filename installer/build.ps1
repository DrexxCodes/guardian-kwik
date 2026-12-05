<#
.SYNOPSIS
  Builds the Guardian and Kwik installer (payload + Inno Setup compile).
.DESCRIPTION
  Needs Go 1.24+ and Inno Setup 6.3+ or 7 (ISCC.exe) on Windows.
  Output: installer\output\GuardianKwik-Setup-<version>.exe
.EXAMPLE
  .\build.ps1 -Version 0.3.0
#>
param(
  [string]$Version = "0.3.0",
  [string]$GuardianVersion = "0.1.0",
  [string]$KwikVersion = "0.2.0",
  [string]$Iscc = ""
)
$ErrorActionPreference = "Stop"
$here = $PSScriptRoot
$root = Split-Path $here -Parent
$payload = Join-Path $here "payload"

if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw "Go is not installed or not on PATH (need 1.24+)." }

if (-not $Iscc) {
  # Note ${env:ProgramFiles(x86)}: the braces are required because of the parentheses.
  $candidates = @()
  foreach ($ver in @("7", "6")) {
    $candidates += "${env:ProgramFiles(x86)}\Inno Setup $ver\ISCC.exe"
    $candidates += "${env:ProgramFiles}\Inno Setup $ver\ISCC.exe"
    $candidates += "${env:LOCALAPPDATA}\Programs\Inno Setup $ver\ISCC.exe"
  }
  $Iscc = $candidates | Where-Object { Test-Path $_ } | Select-Object -First 1
  if (-not $Iscc) {
    $cmd = Get-Command ISCC.exe -ErrorAction SilentlyContinue
    if ($cmd) { $Iscc = $cmd.Source }
  }
}
if (-not $Iscc) { throw "Inno Setup (ISCC.exe) not found. Install Inno Setup 6.3+ or 7 from https://jrsoftware.org/isdl.php, put ISCC.exe on PATH, or pass -Iscc <path>." }

if (Test-Path $payload) { Remove-Item $payload -Recurse -Force }
New-Item -ItemType Directory -Force -Path (Join-Path $payload "info") | Out-Null

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
foreach ($arch in @("amd64", "arm64")) {
  $env:GOARCH = $arch
  $dir = Join-Path $payload $arch
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  Write-Host "==> building windows/$arch"
  $gld = "-s -w -X github.com/drexx-technologies/guardian/internal/version.Version=$GuardianVersion"
  Push-Location (Join-Path $root "guardian")
  go build -trimpath -ldflags $gld -o (Join-Path $dir "gdrn.exe") ./cmd/gdrn
  if ($LASTEXITCODE) { throw "gdrn build failed" }
  go build -trimpath -ldflags $gld -o (Join-Path $dir "guardian-server.exe") ./cmd/guardian-server
  if ($LASTEXITCODE) { throw "guardian-server build failed" }
  Pop-Location
  Push-Location (Join-Path $root "kwik")
  go build -trimpath -ldflags "-s -w -X main.version=$KwikVersion" -o (Join-Path $dir "kwik.exe") ./cmd/kwik
  if ($LASTEXITCODE) { throw "kwik build failed" }
  Pop-Location
}
Remove-Item Env:GOOS, Env:GOARCH

Write-Host "==> generating wizard text from INSTALL.md"
Push-Location (Join-Path $here "tools\mdtotxt")
go run . (Join-Path $root "guardian\INSTALL.md") (Join-Path $payload "info\guardian.txt")
if ($LASTEXITCODE) { throw "text generation failed" }
go run . (Join-Path $root "kwik\INSTALL.md") (Join-Path $payload "info\kwik.txt")
if ($LASTEXITCODE) { throw "text generation failed" }
Pop-Location

Write-Host "==> compiling installer"
Push-Location $here
& $Iscc "/DMyAppVersion=$Version" "GuardianKwik.iss"
if ($LASTEXITCODE) { throw "Inno Setup compile failed" }
Pop-Location
Write-Host "Done: $(Join-Path $here "output\GuardianKwik-Setup-$Version.exe")"
