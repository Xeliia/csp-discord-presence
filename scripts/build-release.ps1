# Build the portable Windows x64 package without a personal application ID.
$ErrorActionPreference = 'Stop'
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
    go build -trimpath -buildvcs=false -ldflags '-s -w' -o $exe ./cmd/csp-presence
    if ($LASTEXITCODE -ne 0) { throw 'Windows build failed' }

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
    Get-FileHash -Algorithm SHA256 -LiteralPath $zip
} finally {
    Pop-Location
    $env:GOARCH = $oldArch
    $env:GOOS = $oldOS
    $env:CGO_ENABLED = $oldCGO
}
