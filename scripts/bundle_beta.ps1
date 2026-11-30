param(
    [string]$OutRoot = "bin\beta",
    [string]$Version = "0.7.0",
    # Si se da, queda grabada en los binarios (proto.DefaultAgentVersion) y activa la actualización automática.
    [string]$AgentVersion = ""
)

$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)

$stageDir  = Join-Path $OutRoot "GatoCero"
$zipPath   = Join-Path $OutRoot "GatoCero-Beta-win11-x64.zip"
$setupPath = Join-Path $OutRoot "GatoCero-Setup.exe"
$icoTmp    = Join-Path $OutRoot "gato-cero.ico"

if (Test-Path $stageDir)  { Remove-Item -Recurse -Force $stageDir }
if (Test-Path $zipPath)   { Remove-Item -Force $zipPath }
if (Test-Path $setupPath) { Remove-Item -Force $setupPath }
New-Item -ItemType Directory -Force -Path $stageDir | Out-Null

Write-Host "== [1/6] Frontend typecheck y build Vite" -ForegroundColor Cyan
npm --prefix frontend run typecheck
if ($LASTEXITCODE -ne 0) { throw "Fallo frontend typecheck" }
npm --prefix frontend run build
if ($LASTEXITCODE -ne 0) { throw "Fallo frontend build" }

$verFlag = ""
if ($AgentVersion -ne "") {
    if ($AgentVersion -notmatch '^\d+(\.\d+)+$') { throw "AgentVersion invalida: $AgentVersion" }
    $verFlag = " -X gato-cero-go/internal/proto.DefaultAgentVersion=$AgentVersion"
}

$env:CGO_ENABLED = "0"
$env:GOOS        = "windows"
$env:GOARCH      = "amd64"

Write-Host "== [2/6] Generando icono .ico y recursos PE (.syso con manifiesto asInvoker)" -ForegroundColor Cyan
go run ./cmd/gato-setup --emit-ico $icoTmp
if ($LASTEXITCODE -ne 0) { throw "Fallo la generacion de gato-cero.ico" }
Copy-Item $icoTmp (Join-Path $stageDir "gato-cero.ico") -Force

$wailsCmd = Get-Command "wails3" -ErrorAction SilentlyContinue
$sysoPaths = @(
    "cmd\gato-cara\rsrc_windows_amd64.syso",
    "cmd\gato-core\rsrc_windows_amd64.syso",
    "cmd\gato-setup\rsrc_windows_amd64.syso",
    "cmd\gato-uninstall\rsrc_windows_amd64.syso"
)
try {
    if ($wailsCmd) {
        foreach ($sp in $sysoPaths) {
            & $wailsCmd.Source generate syso -arch amd64 -icon $icoTmp -info "build\windows\info.json" -manifest "build\windows\manifest.xml" -out $sp
            if ($LASTEXITCODE -ne 0) { throw "Fallo wails3 generate syso para $sp" }
        }
    }

    Write-Host "== [3/6] Compilando binarios Windows 11 x64 (CGO_ENABLED=0)" -ForegroundColor Cyan
    go build -trimpath -ldflags="-s -w -H=windowsgui$verFlag" -o (Join-Path $stageDir "gato-core.exe")      ./cmd/gato-core
    if ($LASTEXITCODE -ne 0) { throw "Fallo build gato-core.exe" }

    go build -trimpath -ldflags="-s -w$verFlag"               -o (Join-Path $stageDir "gato-nm-host.exe")   ./cmd/gato-nm-host
    if ($LASTEXITCODE -ne 0) { throw "Fallo build gato-nm-host.exe" }

    go build -trimpath -ldflags="-s -w -H=windowsgui$verFlag" -o (Join-Path $stageDir "gato-cara.exe")      ./cmd/gato-cara
    if ($LASTEXITCODE -ne 0) { throw "Fallo build gato-cara.exe" }

    go build -trimpath -ldflags="-s -w -H=windowsgui$verFlag" -o (Join-Path $stageDir "gato-uninstall.exe") ./cmd/gato-uninstall
    if ($LASTEXITCODE -ne 0) { throw "Fallo build gato-uninstall.exe" }

    $innerBins = @(
        (Join-Path $stageDir "gato-core.exe"),
        (Join-Path $stageDir "gato-nm-host.exe"),
        (Join-Path $stageDir "gato-cara.exe"),
        (Join-Path $stageDir "gato-uninstall.exe")
    )
    & "$PSScriptRoot\sign_binaries.ps1" -Files $innerBins

    Write-Host "== [4/6] Empaquetando instalador nativo comprimido ($setupPath)" -ForegroundColor Cyan
    $payloadDir = "cmd\gato-setup\payload"
    $manifestMap = [ordered]@{}
    foreach ($binPath in $innerBins) {
        $leaf = Split-Path -Leaf $binPath
        $manifestMap[$leaf] = (Get-FileHash -Algorithm SHA256 $binPath).Hash.ToLowerInvariant()
        $gzPath = Join-Path (Resolve-Path $payloadDir).Path ($leaf + ".gz")
        $inBytes = [IO.File]::ReadAllBytes((Resolve-Path $binPath).Path)
        $outStream = [IO.File]::Create($gzPath)
        try {
            $gzip = New-Object IO.Compression.GZipStream($outStream, [IO.Compression.CompressionLevel]::Optimal)
            try {
                $gzip.Write($inBytes, 0, $inBytes.Length)
            } finally {
                $gzip.Dispose()
            }
        } finally {
            $outStream.Dispose()
        }
    }
    $payloadManifest = [ordered]@{
        version = $Version
        files   = $manifestMap
    } | ConvertTo-Json -Depth 4
    [IO.File]::WriteAllText((Join-Path $payloadDir "manifest.json"), $payloadManifest, [Text.UTF8Encoding]::new($false))

    try {
        go build -trimpath -ldflags="-s -w -H=windowsgui$verFlag" -o $setupPath ./cmd/gato-setup
        if ($LASTEXITCODE -ne 0) { throw "Fallo build GatoCero-Setup.exe" }
    } finally {
        Get-ChildItem $payloadDir -File | Where-Object { $_.Name -ne "README.txt" } | Remove-Item -Force -ErrorAction SilentlyContinue
    }

    & "$PSScriptRoot\sign_binaries.ps1" -Files @($setupPath)
} finally {
    foreach ($sp in $sysoPaths) {
        if (Test-Path $sp) { Remove-Item -Force $sp -ErrorAction SilentlyContinue }
    }
    if (Test-Path $icoTmp) { Remove-Item -Force $icoTmp -ErrorAction SilentlyContinue }
}

Write-Host "== [5/6] Copiando scripts auxiliares HKCU y plantilla estacion.ejemplo.json" -ForegroundColor Cyan
Copy-Item scripts\install_hkcu.ps1   $stageDir -Force
Copy-Item scripts\uninstall_hkcu.ps1 $stageDir -Force

$estacionEjemplo = @"
{
  "worker_url": "https://gato-cero-worker.ejemplo.workers.dev",
  "node_id": "caja-principal",
  "station_token": "",
  "extension_ids": [
    "njnilegieoakpmdaeedcplhnniamphbo"
  ]
}
"@
[IO.File]::WriteAllText((Join-Path $stageDir "estacion.ejemplo.json"), $estacionEjemplo, [Text.UTF8Encoding]::new($false))

$readme = @"
Gato Cero ($Version) — Windows 11 x64
=====================================
Opcion recomendada (1 clic, sin permisos de Administrador):
  Ejecuta directamente GatoCero-Setup.exe.
  - Si colocas un archivo llamado estacion.json en la misma carpeta que GatoCero-Setup.exe,
    el instalador sellara automaticamente el station_token con Windows DPAPI y borrara
    el token en texto plano del archivo.
  - Detecta y registra automaticamente las extensiones de Chrome/Edge compatibles y crea
    el acceso directo en el Menu Inicio y en Aplicaciones instaladas de Windows 11.

Modo silencioso (soporte / despliegue):
  GatoCero-Setup.exe --silent

Rutas utilizadas (espacio de usuario HKCU):
- Binarios: %LOCALAPPDATA%\Programs\GatoCero\
- Datos locales: %LOCALAPPDATA%\GatoCero\
- Native Messaging: HKCU\Software\Google\Chrome\NativeMessagingHosts\pe.visorperu.gato_cero
"@
[IO.File]::WriteAllText((Join-Path $stageDir "LEEME_BETA.txt"), $readme, [Text.UTF8Encoding]::new($false))

$hashLines = Get-ChildItem -File $stageDir | Sort-Object Name | ForEach-Object {
    $h = (Get-FileHash -Algorithm SHA256 $_.FullName).Hash.ToLowerInvariant()
    "$h  $($_.Name)"
}
[IO.File]::WriteAllLines((Join-Path $stageDir "SHA256SUMS.txt"), $hashLines, [Text.UTF8Encoding]::new($false))

Write-Host "== [6/6] Empaquetando respaldo portable $zipPath" -ForegroundColor Cyan
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory((Resolve-Path $stageDir).Path, (Join-Path (Resolve-Path $OutRoot).Path "GatoCero-Beta-win11-x64.zip"))

$setupInfo = Get-Item $setupPath
$zipInfo   = Get-Item $zipPath
Write-Host ("SETUP NATIVO: OK -> {0} ({1:N2} MB)" -f $setupInfo.FullName, ($setupInfo.Length / 1MB)) -ForegroundColor Green
Write-Host ("BUNDLE ZIP:   OK -> {0} ({1:N2} MB)" -f $zipInfo.FullName, ($zipInfo.Length / 1MB)) -ForegroundColor Green
