# Windows PowerShell provides the WinRT projection for the local Windows OCR engine.
# Read only the validated caption strip on stdin. No files or network requests.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$engine = [Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime]::TryCreateFromUserProfileLanguages()
if (!$engine) { exit 1 }
$inputBytes = [IO.BinaryReader]::new([Console]::OpenStandardInput())
$w = $inputBytes.ReadInt32()
$h = $inputBytes.ReadInt32()
$bytes = $inputBytes.ReadBytes($w * $h * 4)
$buffer = [System.Runtime.InteropServices.WindowsRuntime.WindowsRuntimeBufferExtensions]::AsBuffer($bytes)
$bitmap = [Windows.Graphics.Imaging.SoftwareBitmap,Windows.Foundation,ContentType=WindowsRuntime]::CreateCopyFromBuffer($buffer, 'Bgra8', $w, $h, 'Ignore')
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
} | Select-Object -First 1
$task = $asTask.MakeGenericMethod([Windows.Media.Ocr.OcrResult,Windows.Foundation,ContentType=WindowsRuntime]).Invoke($null, @($engine.RecognizeAsync($bitmap)))
$recognized = $task.GetAwaiter().GetResult()
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
foreach ($line in $recognized.Lines) { [Console]::WriteLine($line.Text) }
