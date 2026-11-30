# Verificación en Windows (destino real). Sin -race: requiere cgo.
# Uso: powershell -NoProfile -File scripts\verify.ps1
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
function Invoke-Step($name, [scriptblock]$cmd) {
    Write-Host "`n== $name"
    & $cmd
    if ($LASTEXITCODE -ne 0) { throw "Fallo: $name (exit $LASTEXITCODE)" }
}
$env:CGO_ENABLED = '0'
Invoke-Step 'golangci-lint config verify' { golangci-lint config verify }
Invoke-Step 'golangci-lint run' { golangci-lint run ./... }
Invoke-Step 'go vet (windows)' { go vet ./... }
Invoke-Step 'go test' { go test -count=1 ./... }
Invoke-Step 'frontend: @wailsio/runtime fijado' { Push-Location frontend; try { npm ls @wailsio/runtime typescript vite } finally { Pop-Location } }
Invoke-Step 'frontend: tsc --noEmit' { Push-Location frontend; try { npx --no-install tsc --noEmit } finally { Pop-Location } }
Write-Host "`nVERIFY WINDOWS: OK"
