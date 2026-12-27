# Rebuild the signed internal ARM64 APK from this client module on Windows.
# Signing credentials are external to the repository and restricted to the release owner.
# Requires PowerShell 7, Android SDK 36, a JDK >=17, and the Go toolchain in go.mod.
# Example: pwsh -NoProfile -File .\build-android.ps1
# Never add password values to the command line, output, or mygo.json.
#Requires -Version 7.2
[CmdletBinding()]
param(
    [string]$SigningDirectory = "$env:USERPROFILE\.qianxun-support\android-signing",
    [string]$Sdk = "$env:LOCALAPPDATA\Android\Sdk",
    [string]$Jdk = "$env:ProgramFiles\Android\Android Studio\jbr"
)
$ErrorActionPreference = 'Stop'
$source = (Resolve-Path -LiteralPath $PSScriptRoot).Path
$toolkit = Join-Path $Sdk 'build-tools\36.0.0'
$signer = Join-Path $toolkit 'apksigner.bat'
$store = (Resolve-Path -LiteralPath (Join-Path $SigningDirectory 'desk.p12')).Path
$secret = (Resolve-Path -LiteralPath (Join-Path $SigningDirectory 'password.dpapi')).Path
$owner = [Security.Principal.WindowsIdentity]::GetCurrent().User
foreach ($file in @($store, $secret)) {
    $item = Get-Item -LiteralPath $file
    if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Refusing linked credentials' }
    $acl = Get-Acl -LiteralPath $file
    foreach ($grant in $acl.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
        if ($grant.AccessControlType -eq 'Allow' -and $grant.IdentityReference -ne $owner) {
            throw 'Signing files must be readable only by this Windows user'
        }
    }
}
$config = Get-Content (Join-Path $source 'mygo.json') -Raw | ConvertFrom-Json -AsHashtable
if ($config.identifier -ne 'com.qianxunjuhe.desk' -or $config.version -notmatch '^\d+\.\d+\.\d+$') { throw 'Check package metadata' }
if (!(Test-Path -LiteralPath $signer) -or !(Test-Path -LiteralPath "$Jdk\bin\java.exe")) { throw 'Check JDK and SDK paths' }
$out = Join-Path $source 'build'
$work = Join-Path $source '.mygo'
foreach ($dir in @($out, $work)) {
    [void][IO.Directory]::CreateDirectory($dir)
    if ((Get-Item -LiteralPath $dir).Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Refusing linked build directory' }
}
$stamp = 'apk-' + [guid]::NewGuid().ToString('N')
$stage = Join-Path $work $stamp
[void][IO.Directory]::CreateDirectory($stage)
$envNames = 'JAVA_HOME','ANDROID_HOME','ANDROID_SDK_ROOT','PATH','GOWORK','GOMAXPROCS','GRADLE_OPTS','MYGO_ANDROID_KEYSTORE_PASSWORD','MYGO_ANDROID_KEY_PASSWORD'
$original = @{}
foreach ($name in $envNames) { $original[$name] = [Environment]::GetEnvironmentVariable($name,'Process') }
Push-Location -LiteralPath $stage
try {
    # Isolate generated Gradle sources and signing configuration from the shared client.
    Get-ChildItem -LiteralPath $source -File | Where-Object { $_.Extension -in '.go','.sum','.mod','.png','.ico','.wav' } |
        Copy-Item -Destination $stage
    Copy-Item -LiteralPath (Join-Path $source 'internal') -Recurse -Destination $stage
    if (Test-Path -LiteralPath "$source\sounds") { Copy-Item -LiteralPath "$source\sounds" -Recurse -Destination $stage }
    $config.name = '千寻客服'
    $config.slug = 'qianxundesk'
    [void]$config.Remove('updates')
    $config.android.keystore = $store
    $config.android.keyAlias = 'qianxun-desk'
    $config.android.v1Signing = $true
    $config.out = 'build'
    $config | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath (Join-Path $stage 'mygo.json') -Encoding utf8NoBOM
    $env:JAVA_HOME = $Jdk
    $env:ANDROID_HOME = $Sdk
    $env:ANDROID_SDK_ROOT = $Sdk
    $env:PATH = "$Jdk\bin;$Sdk\platform-tools;$env:PATH"
    $env:GOWORK = 'off'
    $env:GRADLE_OPTS = '-Dorg.gradle.workers.max=3'
    $env:GOMAXPROCS = '4'
    $env:MYGO_ANDROID_KEY_PASSWORD = $null
    $env:MYGO_ANDROID_KEYSTORE_PASSWORD = [Net.NetworkCredential]::new('',(Get-Content -LiteralPath $secret | ConvertTo-SecureString)).Password
    go tool mygo build -platform android/arm64
    if ($LASTEXITCODE) { throw 'MyGo Android build failed' }
    $env:MYGO_ANDROID_KEYSTORE_PASSWORD = $null
    $products = @(Get-ChildItem "$stage\build\android" -File -Filter '*.apk')
    if ($products.Count -ne 1) { throw 'Expected one APK' }
    $apk = $products[0].FullName
    $verified = & $signer verify --verbose --print-certs $apk
    if ($LASTEXITCODE -or !($verified -match 'certificate SHA-256 digest: 29ea73702ffc564f0357226b4ba1657c1ffdc201a89535411bef4229766a86a8$')) {
        throw 'Invalid APK or unexpected signing certificate'
    }
    & "$toolkit\zipalign.exe" -c -P 16 4 $apk
    if ($LASTEXITCODE) { throw 'Android 16 KB page alignment check failed' }
    $manifest = & "$toolkit\aapt.exe" dump xmltree $apk AndroidManifest.xml
    if ($LASTEXITCODE) { throw 'Could not inspect package' }
    foreach ($marker in 'dev.mygo.DutyService','android.permission.FOREGROUND_SERVICE_SPECIAL_USE','android.app.PROPERTY_SPECIAL_USE_FGS_SUBTYPE','android.permission.POST_NOTIFICATIONS','android.permission.REQUEST_INSTALL_PACKAGES') {
        if (!($manifest -match [Regex]::Escape($marker))) { throw "Missing manifest entry $marker" }
    }
    $details = & "$toolkit\aapt.exe" dump badging $apk
    if ($LASTEXITCODE -or !($details -match "^package: name='com\.qianxunjuhe\.desk' ") -or !($details -match "^native-code: 'arm64-v8a'")) {
        throw 'Unexpected APK package or ABI'
    }
    $details | Select-String "^(package:|sdkVersion:|targetSdkVersion:|native-code:)"
    $target = Join-Path $out "QianxunDesk-$($config.version)-android-arm64.apk"
    $release = Join-Path $out 'android.json'
    foreach ($destination in @($target, $release)) {
        if ((Test-Path -LiteralPath $destination) -and ((Get-Item -LiteralPath $destination).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw 'Refusing linked destination'
        }
    }
    $versionCode = [int]([regex]::Match(($details -join ' '),"versionCode='([0-9]+)'").Groups[1].Value)
    if ($versionCode -le 0) { throw 'Unrecognized Android version code' }
    $metadata = [ordered]@{
        package = $config.identifier
        platform = 'android'
        abi = 'arm64-v8a'
        version = $config.version
        versionCode = $versionCode
        file = [IO.Path]::GetFileName($target)
        size = $products[0].Length
        sha256 = (Get-FileHash -LiteralPath $apk -Algorithm SHA256).Hash.ToLowerInvariant()
        signer = '29ea73702ffc564f0357226b4ba1657c1ffdc201a89535411bef4229766a86a8'
    }
    $payload = [Text.Encoding]::UTF8.GetBytes(($metadata | ConvertTo-Json -Compress))
    $cert = [Security.Cryptography.X509Certificates.X509Certificate2]::new($store,(Get-Content -LiteralPath $secret | ConvertTo-SecureString),[Security.Cryptography.X509Certificates.X509KeyStorageFlags]::EphemeralKeySet)
    try {
        $private = [Security.Cryptography.X509Certificates.RSACertificateExtensions]::GetRSAPrivateKey($cert)
        try {
            $signature = $private.SignData($payload,[Security.Cryptography.HashAlgorithmName]::SHA256,[Security.Cryptography.RSASignaturePadding]::Pkcs1)
        } finally { $private.Dispose() }
        $public = [Security.Cryptography.RSA]::Create()
        try {
            $public.ImportFromPem((Get-Content -LiteralPath "$stage\internal\dutyandroid\release-public.pem" -Raw))
            if (!$public.VerifyData($payload,$signature,[Security.Cryptography.HashAlgorithmName]::SHA256,[Security.Cryptography.RSASignaturePadding]::Pkcs1)) {
                throw 'Manifest signature mismatch'
            }
        } finally { $public.Dispose() }
    } finally { $cert.Dispose() }
    @{
        payload = [Convert]::ToBase64String($payload)
        signature = [Convert]::ToBase64String($signature)
    } | ConvertTo-Json -Compress | Set-Content -LiteralPath "$stage\android.json" -Encoding utf8NoBOM
    [IO.File]::Move($apk, $target, $true)
    [IO.File]::Move("$stage\android.json", $release, $true)
    Get-Item -LiteralPath $target | Select-Object Name,Length
    (Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash
} finally {
    Pop-Location
    foreach ($name in $envNames) { [Environment]::SetEnvironmentVariable($name,$original[$name],'Process') }
    $checked = Get-Item -LiteralPath $stage
    if ($checked.FullName -ne (Join-Path $source ".mygo\$stamp") -or $checked.Parent.FullName -ne $work -or
        $checked.Name -notmatch '^apk-[0-9a-f]{32}$' -or ($checked.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
        ((Get-Item -LiteralPath $work).Attributes -band [IO.FileAttributes]::ReparsePoint) -or
        (Get-ChildItem -LiteralPath $stage -Recurse -Force -Attributes ReparsePoint | Select-Object -First 1)) {
        throw "Unsafe cleanup path, inspect manually: $stage"
    }
    Remove-Item -LiteralPath $checked.FullName -Recurse -Force
}
