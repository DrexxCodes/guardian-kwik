# Creates the first Guardian administrator without echoing the password.
$ErrorActionPreference = 'Stop'
if (-not $env:GUARDIAN_DATA) { $env:GUARDIAN_DATA = Join-Path $env:LOCALAPPDATA 'Guardian\data' }
New-Item -ItemType Directory -Force -Path $env:GUARDIAN_DATA | Out-Null

$server = Join-Path $PSScriptRoot '..\bin\guardian-server.exe'
$user = Read-Host 'Admin username'
if (-not $user) { Write-Host 'No username given.'; Read-Host 'Press Enter to close'; exit 1 }
$secure = Read-Host 'Password (at least 8 characters)' -AsSecureString
$bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
try {
    $env:GUARDIAN_ADMIN_PASSWORD = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr)
    & $server admin create $user
} finally {
    [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr)
    Remove-Item Env:GUARDIAN_ADMIN_PASSWORD -ErrorAction SilentlyContinue
}
Read-Host 'Press Enter to close'
