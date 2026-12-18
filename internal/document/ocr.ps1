# Windows PowerShell provides the WinRT projection for the local Windows OCR engine.
# Persistent worker over stdin/stdout framing:
# Request:  [int32 width][int32 height][width * height * 4 BGRA bytes]
# Response: [int32 utf8ByteLen][utf8 bytes]
# No files or network requests. Exits cleanly when stdin closes.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$engine = [Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime]::TryCreateFromUserProfileLanguages()
if (!$engine) { exit 1 }
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
} | Select-Object -First 1
$recognizedType = [Windows.Media.Ocr.OcrResult,Windows.Foundation,ContentType=WindowsRuntime]
$genericTask = $asTask.MakeGenericMethod($recognizedType)
$softBmpType = [Windows.Graphics.Imaging.SoftwareBitmap,Windows.Foundation,ContentType=WindowsRuntime]
$wrBufExt = [System.Runtime.InteropServices.WindowsRuntime.WindowsRuntimeBufferExtensions]
$utf8 = [Text.UTF8Encoding]::new($false)
$reader = [IO.BinaryReader]::new([Console]::OpenStandardInput())
$writer = [IO.BinaryWriter]::new([Console]::OpenStandardOutput())

while ($true) {
    try {
        $w = $reader.ReadInt32()
        $h = $reader.ReadInt32()
    } catch [IO.EndOfStreamException] {
        break
    }
    if ($w -le 0 -or $h -le 0 -or $w -gt 16384 -or $h -gt 4096) { break }
    $need = $w * $h * 4
    $bytes = $reader.ReadBytes($need)
    if ($bytes.Length -ne $need) { break }

    $buffer = $wrBufExt::AsBuffer($bytes)
    $bitmap = $softBmpType::CreateCopyFromBuffer($buffer, 'Bgra8', $w, $h, 'Ignore')
    try {
        $recognized = $genericTask.Invoke($null, @($engine.RecognizeAsync($bitmap))).GetAwaiter().GetResult()
    } finally {
        $bitmap.Dispose()
    }

    $lines = New-Object System.Collections.Generic.List[string]
    foreach ($line in $recognized.Lines) { $lines.Add($line.Text) }
    $text = [string]::Join("`n", $lines)
    $outBytes = $utf8.GetBytes($text)
    $writer.Write([int32]$outBytes.Length)
    if ($outBytes.Length -gt 0) { $writer.Write($outBytes) }
    $writer.Flush()
}
