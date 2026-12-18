# Measure a dormant watcher without reading Paint, Discord or user history.
param(
    [string]$Executable = (Join-Path $PSScriptRoot '..\dist\csp-presence.exe'),
    [ValidateRange(5, 1800)][int]$Samples = 10,
    [switch]$Tray
)
$ErrorActionPreference = 'Stop'
$exe = (Resolve-Path -LiteralPath $Executable).Path
$originalData = $env:LOCALAPPDATA
$folder = Join-Path ([IO.Path]::GetTempPath()) ('CSPPresence-measure-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $folder | Out-Null
$config = Join-Path $folder 'dormant.toml'
$log = Join-Path $folder 'watcher.log'
try {
    $env:LOCALAPPDATA = $folder
    '[process]', 'executable_names = ["Phase5AbsentPaintTest.exe"]', '[discord]', 'enabled = false' |
        Set-Content -LiteralPath $config -Encoding ascii
    $argsList = '-duration ' + ($Samples * 2 + 5) + 's -config "' + $config + '"'
    if ($Tray) { $argsList += ' -tray' } else { $argsList += ' -tray=false' }
    $watcher = Start-Process -FilePath $exe -ArgumentList $argsList -WindowStyle Hidden -PassThru -RedirectStandardOutput $log
    $null = $watcher.Handle
    Start-Sleep -Seconds 2
    $watcher.Refresh()
    if ($watcher.HasExited) { throw 'Watcher stopped early. Close any other instance and try again.' }
    $start = $watcher.TotalProcessorTime.TotalMilliseconds
    $clock = [Diagnostics.Stopwatch]::StartNew()
    $memory = 1..$Samples | ForEach-Object {
        Start-Sleep -Seconds 2
        $watcher.Refresh()
        if ($watcher.HasExited) { throw 'Watcher stopped during the sample.' }
        [pscustomobject]@{ Resident = $watcher.WorkingSet64 / 1MB; Private = $watcher.PrivateMemorySize64 / 1MB }
    }
    $clock.Stop()
    $cpu = $watcher.TotalProcessorTime.TotalMilliseconds - $start
    $watcher.WaitForExit()
    if ($watcher.ExitCode -ne 0 -or !(Select-String -Quiet -LiteralPath $log -SimpleMatch 'state=CSPClosed')) {
        throw 'Watcher did not complete a dormant run.'
    }
    if ($Tray -and !(Select-String -Quiet -LiteralPath $log -SimpleMatch 'tray=true')) {
        throw 'Tray registration was not confirmed.'
    }
    [pscustomobject]@{
        Executable = $exe
        Tray = $Tray.IsPresent
        ElapsedMs = $clock.ElapsedMilliseconds
        CpuMs = $cpu
        PercentOfOneCore = [math]::Round(100 * $cpu / $clock.ElapsedMilliseconds, 3)
        MeanWorkingSetMiB = [math]::Round(($memory.Resident | Measure-Object -Average).Average, 2)
        PeakSampleMiB = [math]::Round(($memory.Resident | Measure-Object -Maximum).Maximum, 2)
        MeanPrivateMiB = [math]::Round(($memory.Private | Measure-Object -Average).Average, 2)
    }
} finally {
    $env:LOCALAPPDATA = $originalData
    # Remove only this run's known test files. Leave unexpected contents alone.
    foreach ($name in @('CSPPresence\history.db', 'CSPPresence\history.db-shm', 'CSPPresence\history.db-wal', 'dormant.toml', 'watcher.log')) {
        $item = Join-Path $folder $name
        if (Test-Path -LiteralPath $item -PathType Leaf) { [IO.File]::Delete($item) }
    }
    $history = Join-Path $folder 'CSPPresence'
    if ([IO.Directory]::Exists($history)) { [IO.Directory]::Delete($history) }
    [IO.Directory]::Delete($folder)
}
