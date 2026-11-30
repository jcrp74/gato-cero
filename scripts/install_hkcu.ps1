param(
    [string]$SourceDir = $PSScriptRoot,
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA "Programs\GatoCero"),
    [string]$ExtensionId = "njnilegieoakpmdaeedcplhnniamphbo",
    [string[]]$ExtensionIds = @("njnilegieoakpmdaeedcplhnniamphbo", "abcdefghijklmnopabcdefghijklmnop"),
    [string]$DataDir = (Join-Path $env:LOCALAPPDATA "GatoCero"),
    [string]$WorkerUrl = "",
    [string]$NodeId = "",
    [string]$StationToken = "",
    [string]$RegistryPrefix = "HKCU:\Software",
    [switch]$SkipAutoStart,
    [switch]$LaunchNow
)

$ErrorActionPreference = "Stop"

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

foreach ($bin in @("gato-core.exe", "gato-nm-host.exe", "gato-cara.exe")) {
    $src = Join-Path $SourceDir $bin
    $dst = Join-Path $InstallDir $bin
    if ((Test-Path $src) -and ((Resolve-Path $src).Path -ne (Resolve-Path $InstallDir).Path + "\" + $bin)) {
        Copy-Item -Path $src -Destination $dst -Force
    }
    if (-not (Test-Path $dst)) {
        throw "No se encontro el binario requerido: $dst"
    }
}

$allIds = @()
if ($ExtensionId) { $allIds += $ExtensionId }
foreach ($eid in $ExtensionIds) {
    if ($eid -and ($allIds -notcontains $eid)) {
        $allIds += $eid
    }
}
$origins = @($allIds | ForEach-Object { "chrome-extension://$_/" })

$nmHostPath = Join-Path $InstallDir "gato-nm-host.exe"
$manifestPath = Join-Path $InstallDir "pe.visorperu.gato_cero.json"

$manifestObj = [ordered]@{
    name            = "pe.visorperu.gato_cero"
    description     = "Gato Cero - Puente Chrome Native Messaging"
    path            = $nmHostPath
    type            = "stdio"
    allowed_origins = $origins
}
$manifestJson = $manifestObj | ConvertTo-Json -Depth 4
[IO.File]::WriteAllText($manifestPath, $manifestJson, [Text.UTF8Encoding]::new($false))

$chromeNmKey = "$RegistryPrefix\Google\Chrome\NativeMessagingHosts\pe.visorperu.gato_cero"
$edgeNmKey   = "$RegistryPrefix\Microsoft\Edge\NativeMessagingHosts\pe.visorperu.gato_cero"

foreach ($keyPath in @($chromeNmKey, $edgeNmKey)) {
    New-Item -Path $keyPath -Force | Out-Null
    Set-ItemProperty -Path $keyPath -Name "(Default)" -Value $manifestPath
}

$coreExe = Join-Path $InstallDir "gato-core.exe"
$caraExe = Join-Path $InstallDir "gato-cara.exe"

if ($StationToken -or $WorkerUrl -or $NodeId) {
    $sealArgs = @("--data-dir", $DataDir)
    if ($WorkerUrl) { $sealArgs += @("--worker-url", $WorkerUrl) }
    if ($NodeId) { $sealArgs += @("--node-id", $NodeId) }
    if ($StationToken) { $sealArgs += @("--seal-token", $StationToken) }
    elseif ($WorkerUrl -or $NodeId) { $sealArgs += @("--save-station") }
    & $coreExe @sealArgs
    if ($LASTEXITCODE -ne 0) {
        throw "Fallo al sellar configuracion de estacion en $DataDir"
    }
}

$runCmd = "`"$coreExe`" --watch-cara `"$caraExe`""

if (-not $SkipAutoStart) {
    $runKey = "$RegistryPrefix\Microsoft\Windows\CurrentVersion\Run"
    New-Item -Path $runKey -Force | Out-Null
    Set-ItemProperty -Path $runKey -Name "GatoCero" -Value $runCmd
}

if ($LaunchNow) {
    Start-Process -FilePath $coreExe -ArgumentList @("--watch-cara", $caraExe) -WindowStyle Hidden
}

Write-Output "INSTALL HKCU: OK ($InstallDir)"
