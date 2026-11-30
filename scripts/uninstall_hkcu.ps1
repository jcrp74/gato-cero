param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA "Programs\GatoCero"),
    [string]$RegistryPrefix = "HKCU:\Software",
    [switch]$StopProcesses,
    [switch]$RemoveBinaries
)

$ErrorActionPreference = "Stop"

if ($StopProcesses) {
    foreach ($procName in @("gato-cara", "gato-core", "gato-nm-host")) {
        Get-Process -Name $procName -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    }
}

foreach ($keyPath in @(
    "$RegistryPrefix\Google\Chrome\NativeMessagingHosts\pe.visorperu.gato_cero",
    "$RegistryPrefix\Microsoft\Edge\NativeMessagingHosts\pe.visorperu.gato_cero"
)) {
    if (Test-Path $keyPath) {
        Remove-Item -Path $keyPath -Recurse -Force
    }
}

$runKey = "$RegistryPrefix\Microsoft\Windows\CurrentVersion\Run"
if (Test-Path $runKey) {
    Remove-ItemProperty -Path $runKey -Name "GatoCero" -ErrorAction SilentlyContinue
}

if ($RemoveBinaries -and (Test-Path $InstallDir)) {
    Remove-Item -Path $InstallDir -Recurse -Force
}

Write-Output "UNINSTALL HKCU: OK"
