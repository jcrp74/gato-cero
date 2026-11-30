param(
    [Parameter(Mandatory = $true)]
    [string[]]$Files,
    [string]$TimestampUrl = "http://timestamp.acs.microsoft.com"
)

$ErrorActionPreference = "Stop"

$thumbprint = $env:GATO_SIGN_THUMBPRINT
$pfxPath    = $env:GATO_SIGN_PFX_PATH
$pfxPass    = $env:GATO_SIGN_PFX_PASSWORD
$tsDlib     = $env:GATO_TRUSTED_SIGNING_DLIB
$tsMeta     = $env:GATO_TRUSTED_SIGNING_METADATA

if (-not $thumbprint -and -not $pfxPath -and -not ($tsDlib -and $tsMeta)) {
    Write-Host "SIGN: SKIP (sin certificado configurado; define GATO_SIGN_THUMBPRINT, GATO_SIGN_PFX_PATH o GATO_TRUSTED_SIGNING_*)" -ForegroundColor DarkGray
    exit 0
}

$signtool = Get-Command "signtool.exe" -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source -First 1
if (-not $signtool) {
    $sdkHit = Get-ChildItem "C:\Program Files (x86)\Windows Kits\10\bin" -Recurse -Filter "signtool.exe" -ErrorAction SilentlyContinue |
        Where-Object { $_.FullName -match "\\x64\\signtool\.exe$" } |
        Sort-Object FullName -Descending |
        Select-Object -ExpandProperty FullName -First 1
    $signtool = $sdkHit
}
if (-not $signtool) {
    throw "No se encontro signtool.exe del Windows SDK para firmar los binarios."
}

foreach ($f in $Files) {
    $full = (Resolve-Path $f).Path
    $signArgs = @("sign", "/fd", "SHA256", "/tr", $TimestampUrl, "/td", "SHA256")
    if ($tsDlib -and $tsMeta) {
        $signArgs += @("/dlib", $tsDlib, "/dmdf", $tsMeta)
    } elseif ($thumbprint) {
        $signArgs += @("/sha1", $thumbprint)
    } elseif ($pfxPath) {
        $signArgs += @("/f", $pfxPath)
        if ($pfxPass) { $signArgs += @("/p", $pfxPass) }
    }
    $signArgs += @($full)
    & $signtool @signArgs
    if ($LASTEXITCODE -ne 0) {
        throw "Fallo la firma Authenticode de $full"
    }
    Write-Host "SIGN: OK -> $full" -ForegroundColor Green
}
