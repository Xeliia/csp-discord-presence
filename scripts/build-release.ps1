# The application ID is public and recoverable from the executable.
# Never supply a client secret, bot token or Discord user credentials.
param(
    [string]$ApplicationId = $env:CSP_RELEASE_APP_ID,
    [string]$LogoAssetKey = $env:CSP_RELEASE_LOGO_ASSET,
    [switch]$Unconfigured
)
$ErrorActionPreference = 'Stop'
$flags = '-s -w -H=windowsgui'
if (!$Unconfigured) {
    [uint64]$numericId = 0
    if ($ApplicationId -cnotmatch '^[1-9][0-9]{0,19}\z' -or ![uint64]::TryParse($ApplicationId, [ref]$numericId)) {
        throw 'Supply a numeric public -ApplicationId or CSP_RELEASE_APP_ID. For a build without a default, pass -Unconfigured.'
    }
    $flags += " -X main.defaultAppID=$ApplicationId"
    if ($LogoAssetKey) {
        if ($LogoAssetKey -cnotmatch '^[a-zA-Z0-9_-]{1,128}\z') {
            throw 'LogoAssetKey must match ^[a-zA-Z0-9_-]{1,128}$'
        }
        $flags += " -X main.defaultLogo=$LogoAssetKey"
    }
}
$oldCGO = $env:CGO_ENABLED
$oldOS = $env:GOOS
$oldArch = $env:GOARCH
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $dist = New-Item -ItemType Directory -Force -Path 'dist'
    $exe = Join-Path $dist.FullName 'csp-presence.exe'
    go build -trimpath -buildvcs=false -ldflags $flags -o $exe ./cmd/csp-presence
    if ($LASTEXITCODE -ne 0) { throw 'Windows build failed' }

    # Exercise the distribution default without reading the developer's settings.
    if (!$Unconfigured) {
        $previousId = $env:CSP_DISCORD_APP_ID
        try {
            $env:CSP_DISCORD_APP_ID = ''
            # Pipe GUI executables so PowerShell waits for their exit code.
            & $exe -config config.example.toml -check-config | Out-Host
            if ($LASTEXITCODE -ne 0) { throw 'Packaged application ID check failed' }
        } finally {
            $env:CSP_DISCORD_APP_ID = $previousId
        }
    }

    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = Join-Path $dist.FullName 'csp-presence-windows-amd64.zip'
    $stream = [System.IO.File]::Create($zip)
    try {
        $archive = [System.IO.Compression.ZipArchive]::new($stream, [System.IO.Compression.ZipArchiveMode]::Create)
        try {
            # Keep local configuration, notes, databases and test drawings out.
            [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $exe, 'csp-presence.exe') | Out-Null
            foreach ($name in @('README.md', 'config.example.toml', 'assets/csp_logo.png', 'assets/csp_workspace.jpg')) {
                $file = (Resolve-Path -LiteralPath $name).Path
                [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $file, $name) | Out-Null
            }
        } finally {
            $archive.Dispose()
        }
    } finally {
        $stream.Dispose()
    }
    $digest = Get-FileHash -Algorithm SHA256 -LiteralPath $zip
    $digest.Hash.ToLowerInvariant() + '  ' + [IO.Path]::GetFileName($zip) |
        Set-Content -LiteralPath ($zip + '.sha256') -Encoding ascii
    $digest
} finally {
    Pop-Location
    $env:GOARCH = $oldArch
    $env:GOOS = $oldOS
    $env:CGO_ENABLED = $oldCGO
}
