<#
.SYNOPSIS
    Builds the Policy Watch Windows installer into .\dist.

.DESCRIPTION
    1. Checks the toolchain: Go, Node.js, the Wails CLI (installed if missing) and NSIS.
    2. With -WithModel, makes sure the local model (Qwen3.5 2B, Q4_K_M) is
       in .\models, downloading and verifying it when it is missing.
       Without it the installer is small and the app downloads the model
       the first time it is needed.
    3. Checks whether code signing is set up (scripts\signing.json; see
       scripts\sign-windows.ps1).
    4. Runs `wails build -nsis`, which builds the frontend, compiles the app
       and runs build\windows\installer\project.nsi. That script writes the
       setup program to .\dist (with the model, if asked). When signing is set
       up it signs the app, the uninstaller and the setup program.

    In VS Code: Terminal > Run Build Task (Ctrl+Shift+B).

.PARAMETER WithModel
    Build a large installer (about 1.3 GB) that carries the model, for
    computers that should work offline from the first run.

.PARAMETER SkipModel
    The default: no model in the installer. Kept for older commands.

.PARAMETER RequireSigning
    Stop unless signing is set up, so a release cannot go out unsigned.

.PARAMETER NoSigning
    Do not sign, even when signing is set up.

.PARAMETER Prerelease
    A pre-release label, such as beta.1. The app then calls itself
    1.0.0-beta.1 and the installer is PolicyWatch-1.0.0-beta.1-windows-setup.exe.
    Windows' own version fields stay 1.0.0, since they take numbers only.

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 -WithModel

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 -RequireSigning

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 -Prerelease beta.1
#>
[CmdletBinding()]
param(
    [switch]$WithModel,
    [switch]$SkipModel,
    [switch]$RequireSigning,
    [switch]$NoSigning,
    [ValidatePattern('^[0-9A-Za-z][0-9A-Za-z.-]*$')]
    [string]$Prerelease
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

# Keep in step with internal/modelmgr.
$ModelFile = 'Qwen3.5-2B-Q4_K_M.gguf'
$ModelUrl = 'https://huggingface.co/unsloth/Qwen3.5-2B-GGUF/resolve/main/Qwen3.5-2B-Q4_K_M.gguf'
$ModelSha256 = 'aaf42c8b7c3cab2bf3d69c355048d4a0ee9973d48f16c731c0520ee914699223'
$ModelSize = 1280835840
$WailsVersion = 'v2.17.1'

function Write-Step([string]$Text) {
    Write-Host ''
    Write-Host "==> $Text" -ForegroundColor DarkYellow
}

function Stop-Build([string]$Text) {
    Write-Host ''
    Write-Host "Build failed: $Text" -ForegroundColor Red
    exit 1
}

function Find-Tool([string]$Name, [string[]]$Candidates) {
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    foreach ($c in $Candidates) {
        if ($c -and (Test-Path $c)) { return $c }
    }
    return $null
}

function Test-Model([string]$Path) {
    if (-not (Test-Path $Path)) { return $false }
    if ((Get-Item $Path).Length -ne $ModelSize) { return $false }
    $hash = (Get-FileHash -Algorithm SHA256 -Path $Path).Hash.ToLowerInvariant()
    return $hash -eq $ModelSha256
}

$started = Get-Date

# ---------------------------------------------------------------------------
Write-Step 'Checking tools'

$go = Find-Tool 'go' @("$env:ProgramFiles\Go\bin\go.exe")
if (-not $go) { Stop-Build 'Go is not installed. Get Go 1.26 or newer from https://go.dev/dl/' }

$npm = Find-Tool 'npm' @("$env:ProgramFiles\nodejs\npm.cmd")
if (-not $npm) { Stop-Build 'Node.js is not installed. Get Node.js 22 LTS or newer from https://nodejs.org/' }

$goBin = Join-Path (& $go env GOPATH) 'bin'
$wails = Find-Tool 'wails' @((Join-Path $goBin 'wails.exe'))
if (-not $wails) {
    Write-Host "Installing the Wails CLI $WailsVersion"
    & $go install "github.com/wailsapp/wails/v2/cmd/wails@$WailsVersion"
    if ($LASTEXITCODE -ne 0) { Stop-Build 'could not install the Wails CLI.' }
    $wails = Join-Path $goBin 'wails.exe'
}

$makensis = Find-Tool 'makensis' @("${env:ProgramFiles(x86)}\NSIS\makensis.exe", "$env:ProgramFiles\NSIS\makensis.exe")
if (-not $makensis) { Stop-Build 'NSIS is not installed. Install it with:  winget install NSIS.NSIS' }

# Wails finds node, npm and makensis on PATH.
$env:PATH = @((Split-Path $makensis), (Split-Path $npm), (Split-Path $go), $goBin, $env:PATH) -join ';'

Write-Host ("  Go     " + ((& $go version) -replace '^go version ', ''))
Write-Host ("  Node   " + (& node --version))
Write-Host ("  Wails  " + ((& $wails version) | Where-Object { $_ -match '^v\d' } | Select-Object -First 1))
Write-Host ("  NSIS   " + (& $makensis -VERSION))

# ---------------------------------------------------------------------------
Write-Step 'Checking code signing'

# project.nsi signs when PW_SIGN is 1
$env:PW_SIGN = '0'
if ($RequireSigning -and $NoSigning) { Stop-Build '-RequireSigning and -NoSigning cannot be used together.' }
if ($NoSigning) {
    Write-Host '  Off (-NoSigning).'
} else {
    & (Join-Path $PSScriptRoot 'sign-windows.ps1') -Check
    switch ($LASTEXITCODE) {
        0 { $env:PW_SIGN = '1' }
        2 { Write-Host '  The app and the installer will not be signed. scripts\sign-windows.ps1 explains how to set signing up.' }
        default { Stop-Build 'the signing settings are not right; see the message above.' }
    }
}
if ($RequireSigning -and $env:PW_SIGN -ne '1') { Stop-Build 'signing is required (-RequireSigning) but not set up.' }

# ---------------------------------------------------------------------------
$modelPath = Join-Path $Root "models\$ModelFile"
$bundle = $WithModel -and -not $SkipModel
if (-not $bundle) {
    Write-Step 'Leaving the model out; the app downloads it when first needed (-WithModel bundles it)'
    $env:PW_BUNDLE_MODEL = '0'
} else {
    $env:PW_BUNDLE_MODEL = '1'
    Write-Step "Checking the model ($ModelFile, 1.3 GB)"
    New-Item -ItemType Directory -Force -Path (Split-Path $modelPath) | Out-Null
    if (Test-Model $modelPath) {
        Write-Host '  Found and verified.'
    } else {
        if (Test-Path $modelPath) {
            Write-Host '  The file in models\ does not match the expected checksum; fetching a fresh copy.'
            Remove-Item -Force $modelPath
        }
        $part = "$modelPath.part"
        if ((Test-Path $part) -and ((Get-Item $part).Length -ge $ModelSize)) {
            Write-Host '  A complete download is already waiting to be checked.'
        } else {
            Write-Host "  Downloading from $ModelUrl"
            & curl.exe --location --fail --retry 5 --retry-delay 3 --continue-at - --output $part $ModelUrl
            if ($LASTEXITCODE -ne 0) {
                Stop-Build 'the model download stopped. Run the build again to resume it, or build without -WithModel.'
            }
        }
        $hash = (Get-FileHash -Algorithm SHA256 -Path $part).Hash.ToLowerInvariant()
        if ($hash -ne $ModelSha256) {
            Remove-Item -Force $part
            Stop-Build "the downloaded model does not match the expected checksum (got $hash). Run the build again."
        }
        Move-Item -Force $part $modelPath
        Write-Host '  Downloaded and verified.'
    }
}

# ---------------------------------------------------------------------------
Write-Step 'Building the app and the installer'

$version = (Get-Content -Raw -Path (Join-Path $Root 'wails.json') | ConvertFrom-Json).info.productVersion
# the version the app shows and the installer is named for: 1.0.0-beta.1
$shown = $version
if ($Prerelease) { $shown = "$version-$Prerelease" }
New-Item -ItemType Directory -Force -Path (Join-Path $Root 'dist') | Out-Null

& $wails build -clean -nsis -platform windows/amd64 -trimpath -ldflags "-s -w -X main.Version=$shown"
if ($LASTEXITCODE -ne 0) { Stop-Build 'wails build failed; see the messages above.' }

$suffix = ''
if ($bundle) { $suffix = '-with-model' }
$setup = Join-Path $Root "dist\PolicyWatch-$version-windows-setup$suffix.exe"
if (-not (Test-Path $setup)) { Stop-Build "the installer was not written to $setup" }
if ($shown -ne $version) {
    # project.nsi names the setup program from the numeric version
    $labeled = Join-Path $Root "dist\PolicyWatch-$shown-windows-setup$suffix.exe"
    Move-Item -Force $setup $labeled
    $setup = $labeled
}

$signedBy = 'not signed'
if ($env:PW_SIGN -eq '1') {
    foreach ($f in @((Join-Path $Root 'build\bin\PolicyWatch.exe'), $setup)) {
        $sig = Get-AuthenticodeSignature -LiteralPath $f
        if (-not $sig.SignerCertificate) { Stop-Build "$f is not signed." }
    }
    $signedBy = "$($sig.SignerCertificate.Subject) ($($sig.Status))"
}

$sha = (Get-FileHash -Algorithm SHA256 -Path $setup).Hash.ToLowerInvariant()
Set-Content -Path "$setup.sha256" -Value "$sha  $(Split-Path -Leaf $setup)" -Encoding ascii

# ---------------------------------------------------------------------------
$mb = [math]::Round((Get-Item $setup).Length / 1MB, 1)
$took = [math]::Round(((Get-Date) - $started).TotalSeconds)
Write-Step "Done in $took s"
Write-Host "  Installer  dist\$(Split-Path -Leaf $setup)  ($mb MB)"
Write-Host "  SHA-256    $sha"
Write-Host "  Signed     $signedBy"
Write-Host "  App        build\bin\PolicyWatch.exe"
