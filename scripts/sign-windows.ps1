<#
.SYNOPSIS
    Signs Policy Watch's Windows programs with Authenticode.

.DESCRIPTION
    scripts\build-windows.ps1 runs this for the app, the uninstaller and the
    setup program whenever signing is set up, so a normal build is a signed
    build. Signing is set up by scripts\signing.json (copy
    scripts\signing.example.json), or by the file the environment variable
    PW_SIGN_CONFIG names. The file holds no passwords or keys.

    It signs in one of three ways:

      azure        Azure Artifact Signing (formerly Trusted Signing). Sign in
                   with `az login` first, or set AZURE_TENANT_ID,
                   AZURE_CLIENT_ID and AZURE_CLIENT_SECRET for a service
                   principal that has the Certificate Profile Signer role.
                   Needs Microsoft's Artifact Signing client tools.
      certificate  A code signing certificate from a certificate authority,
                   installed in the Windows certificate store (its key on a
                   hardware token or in a cloud key vault), picked by its
                   SHA-1 thumbprint.
      pfx          A certificate file, to try the signed build with a test
                   certificate. Publicly trusted certificates no longer come
                   as files.

    Every signature is time-stamped, so it stays valid after the certificate
    expires.

.PARAMETER Path
    The files to sign.

.PARAMETER Check
    Only report whether signing is set up. Exit code 0: it is; 2: it is not;
    1: the settings are wrong.

.PARAMETER Description
    The program name Windows shows in security prompts.

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1 -Check

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\sign-windows.ps1 build\bin\PolicyWatch.exe
#>
[CmdletBinding()]
param(
    [Parameter(Position = 0, ValueFromRemainingArguments = $true)]
    [string[]]$Path,
    [switch]$Check,
    [string]$Description = 'Policy Watch'
)

$ErrorActionPreference = 'Stop'

# Load this PowerShell's own security cmdlets (signatures, the certificate
# store). Started by a tool that PowerShell 7 started, Windows PowerShell
# inherits PowerShell 7's module path and fails to load its copy instead.
Import-Module (Join-Path $PSHOME 'Modules\Microsoft.PowerShell.Security\Microsoft.PowerShell.Security.psd1')

function Stop-Signing([string]$Text) {
    Write-Host "Signing failed: $Text"
    exit 1
}

function Get-Setting($Value, [string]$Default) {
    if ($null -eq $Value -or "$Value" -eq '') { return $Default }
    return "$Value"
}

function Read-Config {
    $file = $env:PW_SIGN_CONFIG
    if (-not $file) { $file = Join-Path $PSScriptRoot 'signing.json' }
    if (-not (Test-Path -LiteralPath $file)) { return $null }
    try {
        $c = Get-Content -Raw -LiteralPath $file | ConvertFrom-Json
    } catch {
        Stop-Signing "$file is not valid JSON: $($_.Exception.Message)"
    }
    $c | Add-Member -NotePropertyName ConfigFile -NotePropertyValue (Resolve-Path -LiteralPath $file).Path -Force
    return $c
}

# The newest x64 signtool of the Windows SDK, unless the settings name one.
function Find-SignTool($c) {
    if ($c.signtool) {
        if (Test-Path -LiteralPath $c.signtool) { return $c.signtool }
        Stop-Signing "signtool was not found at $($c.signtool) (signtool in $($c.ConfigFile))."
    }
    $kits = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
    if (Test-Path $kits) {
        $found = Get-ChildItem -Path $kits -Directory |
            Where-Object { $_.Name -match '^10\.\d+\.\d+\.\d+$' } |
            Sort-Object { [version]$_.Name } -Descending |
            ForEach-Object { Join-Path $_.FullName 'x64\signtool.exe' } |
            Where-Object { Test-Path $_ } |
            Select-Object -First 1
        if ($found) { return $found }
    }
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    Stop-Signing 'signtool.exe was not found. Install the Windows SDK with its "Signing Tools for Desktop Apps", or set signtool in signing.json.'
}

# Azure.CodeSigning.Dlib.dll, the signtool plug-in of the Artifact Signing
# client tools, from where the installer or NuGet puts it.
function Find-Dlib($a, [string]$ConfigFile) {
    if ($a.dlib) {
        if (Test-Path -LiteralPath $a.dlib) { return $a.dlib }
        Stop-Signing "Azure.CodeSigning.Dlib.dll was not found at $($a.dlib) (azure.dlib in $ConfigFile)."
    }
    $roots = @(
        (Join-Path $env:LOCALAPPDATA 'Microsoft\MicrosoftArtifactSigningClientTools'),
        (Join-Path $env:LOCALAPPDATA 'Microsoft\MicrosoftTrustedSigningClientTools'),
        (Join-Path $env:ProgramFiles 'Microsoft\ArtifactSigningClientTools'),
        (Join-Path $env:ProgramFiles 'Microsoft\TrustedSigningClientTools'),
        (Join-Path $env:USERPROFILE '.nuget\packages\microsoft.artifactsigning.client'),
        (Join-Path $env:USERPROFILE '.nuget\packages\microsoft.trusted.signing.client')
    ) | Where-Object { Test-Path $_ }
    foreach ($r in $roots) {
        $dll = Get-ChildItem -Path $r -Recurse -Filter 'Azure.CodeSigning.Dlib.dll' -ErrorAction SilentlyContinue |
            Where-Object { $_.FullName -notmatch '\\x86\\' } |
            Sort-Object @{ Expression = { $_.FullName -match '\\x64\\' }; Descending = $true }, @{ Expression = { $_.LastWriteTime }; Descending = $true } |
            Select-Object -First 1
        if ($dll) { return $dll.FullName }
    }
    Stop-Signing "Azure.CodeSigning.Dlib.dll was not found. Install Microsoft's Artifact Signing client tools, or set azure.dlib in $ConfigFile to the x64 Azure.CodeSigning.Dlib.dll."
}

# How to sign: signtool, its arguments, and a description for the log.
function Get-Signer($c) {
    $s = [ordered]@{ Tool = Find-SignTool $c; Args = @(); Secret = ''; Mode = ''; Who = ''; Temp = '' }
    if ($c.azure) {
        $a = $c.azure
        foreach ($k in 'endpoint', 'account', 'profile') {
            if (-not $a.$k) { Stop-Signing "azure.$k is missing in $($c.ConfigFile)." }
        }
        $dlib = Find-Dlib $a $c.ConfigFile
        $s.Temp = Join-Path $env:TEMP "policywatch-signing-$PID.json"
        [ordered]@{ Endpoint = $a.endpoint; CodeSigningAccountName = $a.account; CertificateProfileName = $a.profile } |
            ConvertTo-Json | Set-Content -LiteralPath $s.Temp -Encoding ascii
        $s.Mode = 'azure'
        $s.Who = "Azure Artifact Signing, account $($a.account), certificate profile $($a.profile)"
        $s.Args = @('/fd', 'SHA256', '/tr', (Get-Setting $a.timestampUrl 'http://timestamp.acs.microsoft.com'), '/td', 'SHA256', '/dlib', $dlib, '/dmdf', $s.Temp)
    } elseif ($c.certificate) {
        $t = ("$($c.certificate.sha1)" -replace '[^0-9A-Fa-f]', '').ToUpperInvariant()
        if ($t.Length -ne 40) { Stop-Signing "certificate.sha1 in $($c.ConfigFile) must be the certificate's 40-character SHA-1 thumbprint." }
        $store = 'CurrentUser'
        $cert = Get-ChildItem Cert:\CurrentUser\My | Where-Object Thumbprint -eq $t | Select-Object -First 1
        if (-not $cert) {
            $store = 'LocalMachine'
            $cert = Get-ChildItem Cert:\LocalMachine\My | Where-Object Thumbprint -eq $t | Select-Object -First 1
        }
        if (-not $cert) { Stop-Signing "no certificate with the thumbprint $t is in the Personal certificate store. Plug in the token, or check certificate.sha1." }
        $s.Mode = 'certificate'
        $s.Who = "certificate $($cert.Subject), valid to $($cert.NotAfter.ToString('yyyy-MM-dd'))"
        $s.Args = @('/fd', 'SHA256', '/tr', (Get-Setting $c.certificate.timestampUrl 'http://timestamp.digicert.com'), '/td', 'SHA256', '/sha1', $t)
        if ($store -eq 'LocalMachine') { $s.Args += '/sm' }
    } elseif ($c.pfx) {
        $file = "$($c.pfx.path)"
        if (-not $file -or -not (Test-Path -LiteralPath $file)) { Stop-Signing "the certificate file pfx.path in $($c.ConfigFile) was not found." }
        $var = Get-Setting $c.pfx.passwordEnv 'PW_SIGN_PFX_PASSWORD'
        $s.Secret = [Environment]::GetEnvironmentVariable($var)
        $s.Mode = 'pfx'
        $s.Who = "test certificate file $file"
        $s.Args = @('/fd', 'SHA256', '/f', $file)
        $ts = Get-Setting $c.pfx.timestampUrl 'http://timestamp.digicert.com'
        if ($ts -ne 'none') { $s.Args += @('/tr', $ts, '/td', 'SHA256') }
    } else {
        Stop-Signing "$($c.ConfigFile) sets up no way to sign: add azure, certificate or pfx (see scripts\signing.example.json)."
    }
    if ($c.url) { $s.Args += @('/du', "$($c.url)") }
    return $s
}

# ---------------------------------------------------------------------------
$config = Read-Config
if (-not $config) {
    if ($Check) {
        Write-Host 'Signing: off (no scripts\signing.json)'
        exit 2
    }
    Stop-Signing 'signing is not set up: copy scripts\signing.example.json to scripts\signing.json and fill it in.'
}
$signer = Get-Signer $config
if ($Check) {
    if ($signer.Temp) { Remove-Item -LiteralPath $signer.Temp -Force -ErrorAction SilentlyContinue }
    Write-Host "Signing: $($signer.Who)"
    Write-Host "  signtool $($signer.Tool)"
    exit 0
}
if (-not $Path -or $Path.Count -eq 0) { Stop-Signing 'no files to sign.' }

try {
    foreach ($p in $Path) {
        if (-not (Test-Path -LiteralPath $p)) { Stop-Signing "$p does not exist." }
        $full = (Resolve-Path -LiteralPath $p).Path
        $signArgs = @('sign') + $signer.Args + @('/d', $Description)
        if ($signer.Secret) { $signArgs += @('/p', $signer.Secret) }
        $signArgs += $full
        $done = $false
        # time-stamp servers fail now and then; try three times
        for ($try = 1; $try -le 3 -and -not $done; $try++) {
            & $signer.Tool @signArgs
            if ($LASTEXITCODE -eq 0) {
                $done = $true
            } elseif ($try -lt 3) {
                Write-Host "signtool failed (attempt $try of 3); trying again in 10 seconds."
                Start-Sleep -Seconds 10
            }
        }
        if (-not $done) { Stop-Signing "signtool could not sign $full." }

        $sig = Get-AuthenticodeSignature -LiteralPath $full
        if (-not $sig.SignerCertificate) { Stop-Signing "$full has no signature after signing." }
        # a test certificate is not trusted by Windows, so only a real one must check out
        if ($signer.Mode -ne 'pfx' -and $sig.Status -ne 'Valid') { Stop-Signing "the signature on $full does not check out: $($sig.StatusMessage)" }
        if (-not $sig.TimeStamperCertificate -and $signer.Args -contains '/tr') { Stop-Signing "$full was signed without a time stamp." }
        Write-Host "Signed $(Split-Path -Leaf $full): $($sig.SignerCertificate.Subject)"
    }
} finally {
    if ($signer.Temp -and (Test-Path -LiteralPath $signer.Temp)) { Remove-Item -LiteralPath $signer.Temp -Force }
}
exit 0
