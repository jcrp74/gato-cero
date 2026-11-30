#!/usr/bin/env bash
# Verificación del Paquete Piloto #1 (Linux: Colab o WSL). Destino del producto: Windows.
# Uso: bash scripts/pilot1/verify.sh [REF_BASE]   (REF_BASE por defecto: main)
set -euo pipefail
cd "$(dirname "$0")/../.."
BASE="${1:-main}"
step() { printf '\n== %s\n' "$*"; }

step "1. Frontera de archivos (solo internal/proto e internal/engine respecto de $BASE)"
changed=$( { git diff --name-only "$BASE"...HEAD; git diff --name-only; git ls-files --others --exclude-standard; } | sort -u)
bad=$(printf '%s\n' "$changed" | grep -vE '^(internal/proto/|internal/engine/|$)' || true)
if [[ -n "$bad" ]]; then echo "Archivos fuera de la frontera:"; echo "$bad"; exit 1; fi
echo "OK: $(printf '%s\n' "$changed" | grep -c . || true) archivos dentro de la frontera"

step "2. Cero imports externos en internal/proto e internal/engine (solo stdlib)"
ext=$(go list -f '{{range .Imports}}{{.}} {{end}}{{range .TestImports}}{{.}} {{end}}' ./internal/proto/... ./internal/engine/... \
      | tr ' ' '\n' | grep -v '^$' | sort -u | grep -E '\.' | grep -v '^gato-cero-go/internal/(proto|engine)' || true)
if [[ -n "$ext" ]]; then echo "Imports no permitidos:"; echo "$ext"; exit 1; fi
echo OK

step "3. Reglas de Wails v3"
bash scripts/check_rules.sh

step "4. golangci-lint"
golangci-lint config verify
golangci-lint run ./internal/proto/... ./internal/engine/...

step "5. Tests con detector de carreras"
go test -race -count=1 ./internal/proto/... ./internal/engine/...

step "6. Fuzz FuzzParseHeartbeat (10 s)"
go test -run='^$' -fuzz='^FuzzParseHeartbeat$' -fuzztime=10s ./internal/proto/

step "7. Compilación cruzada para Windows sin cgo"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./internal/proto/... ./internal/engine/...
tmp=$(mktemp -d)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o "$tmp/engine.test.exe" ./internal/engine/
rm -rf "$tmp"

echo; echo "VERIFY PILOTO 1: OK"
