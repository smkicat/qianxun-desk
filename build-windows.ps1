# Build the signed in-app Windows update and current-user installer. This is
# independent of Windows Authenticode. No update key is stored in the project.
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
$keys = Join-Path $env:LOCALAPPDATA 'QianxunDesk\update-keys'
$key = Join-Path $keys 'mygo-update.key'
$public = Join-Path $keys 'mygo-update.pub'
$config = Get-Content -LiteralPath 'mygo.json' -Raw | ConvertFrom-Json
if (-not (Test-Path -LiteralPath $key -PathType Leaf) -or [IO.File]::ReadAllText($public).Trim() -cne $config.updates.publicKey) {
    throw 'The configured update key is unavailable or belongs to another product.'
}
$owner = [Security.Principal.WindowsIdentity]::GetCurrent().User
foreach ($entry in (Get-Acl -LiteralPath $key).Access) {
    if ($entry.AccessControlType -eq 'Allow' -and $entry.IdentityReference.Translate([Security.Principal.SecurityIdentifier]) -ne $owner) {
        throw 'Restrict access to the update key to this Windows account first.'
    }
}
$before = $env:MYGO_UPDATER_PRIVATE_KEY
try {
    $env:MYGO_UPDATER_PRIVATE_KEY = [IO.File]::ReadAllText($key).Trim()
    go tool mygo build -platform windows/amd64
    if ($LASTEXITCODE -ne 0) { throw 'Windows build failed' }
} finally {
    $env:MYGO_UPDATER_PRIVATE_KEY = $before
}
$folder = Join-Path $PSScriptRoot 'build\windows-amd64'
$previousVerify = $env:QX_VERIFY_PACKAGE
try {
    $env:QX_VERIFY_PACKAGE = '1'
    go test -count=1 -run '^TestWindowsRelease$' .
    if ($LASTEXITCODE -ne 0) { throw 'Signed update does not match the package.' }
} finally {
    $env:QX_VERIFY_PACKAGE = $previousVerify
}
Get-ChildItem -LiteralPath $folder -File -Filter '*.exe' | Get-FileHash -Algorithm SHA256 | ForEach-Object {
    $_.Hash.ToLowerInvariant() + '  ' + [IO.Path]::GetFileName($_.Path)
} | Set-Content -LiteralPath (Join-Path $folder 'SHA256SUMS.txt') -Encoding ascii
