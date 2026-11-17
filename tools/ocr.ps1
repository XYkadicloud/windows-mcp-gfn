$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Runtime.WindowsRuntime
[Windows.Storage.StorageFile,Windows.Storage,ContentType=WindowsRuntime] | Out-Null
[Windows.Storage.Streams.IRandomAccessStream,Windows.Storage,ContentType=WindowsRuntime] | Out-Null
[Windows.Graphics.Imaging.BitmapDecoder,Windows.Graphics.Imaging,ContentType=WindowsRuntime] | Out-Null
[Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime] | Out-Null
[Windows.Media.Ocr.OcrResult,Windows.Media,ContentType=WindowsRuntime] | Out-Null

$ext = [System.WindowsRuntimeSystemExtensions]
$asTask = $ext.GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.IsGenericMethodDefinition -and $_.GetParameters().Count -eq 1 } | Select-Object -First 1
function AwaitOp($op, [type]$t) {
  $g = $asTask.MakeGenericMethod($t)
  return $g.Invoke($null, @($op)).GetAwaiter().GetResult()
}

try {
  $path = $args[0]
  $lang = if ($args.Count -gt 1 -and $args[1]) { $args[1] } else { 'zh-Hans-CN' }
  $file = AwaitOp ([Windows.Storage.StorageFile]::GetFileFromPathAsync($path)) ([Windows.Storage.StorageFile])
  $stream = AwaitOp ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
  try {
    $decoder = AwaitOp ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
    $bitmap = AwaitOp ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
    $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($lang)
    if ($null -eq $engine) { throw "no OCR engine for $lang" }
    $result = AwaitOp ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])

    $lines = @()
    $allText = New-Object System.Collections.Generic.List[string]
    foreach ($line in $result.Lines) {
      $words = @()
      foreach ($w in $line.Words) {
        $words += [ordered]@{
          text = $w.Text
          x = [int][math]::Round($w.BoundingRect.X)
          y = [int][math]::Round($w.BoundingRect.Y)
          w = [int][math]::Round($w.BoundingRect.Width)
          h = [int][math]::Round($w.BoundingRect.Height)
        }
      }
      $lines += [ordered]@{
        text = $line.Text
        x = [int][math]::Round($line.BoundingRect.X)
        y = [int][math]::Round($line.BoundingRect.Y)
        w = [int][math]::Round($line.BoundingRect.Width)
        h = [int][math]::Round($line.BoundingRect.Height)
        words = $words
      }
      $allText.Add($line.Text)
    }
    $payload = [ordered]@{
      ok = $true
      language = $engine.RecognizerLanguage.LanguageTag
      width = $bitmap.PixelWidth
      height = $bitmap.PixelHeight
      text = ($allText -join "`n")
      lines = $lines
    }
    $payload | ConvertTo-Json -Depth 6 -Compress
  } finally {
    $stream.Dispose()
  }
} catch {
  [ordered]@{ ok = $false; error = $_.Exception.Message } | ConvertTo-Json -Compress
  exit 1
}
