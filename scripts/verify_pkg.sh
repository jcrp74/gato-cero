#!/usr/bin/env bash
# Verificación estricta anti-alucinación para paquetes en Colab/WSL (Destino: Windows 11 x64).
# Uso: bash scripts/verify_pkg.sh <store|probes|reporter|ipc>
set -euo pipefail
cd "$(dirname "$0")/.."

PKG="${1:?Uso: bash scripts/verify_pkg.sh <pkg>}"
TARGET="./internal/$PKG"

echo "== [1/6] Toolchain Go 1.27.4 y frontera inmutable"
gov=$(go env GOVERSION)
if [[ "$gov" != "go1.27.4" ]]; then
  echo "ERROR: se requiere go1.27.4 y se encontró $gov"
  exit 1
fi
forbidden=$(git diff --name-only -- go.mod go.sum oracle internal/proto internal/engine WAILS_V3_RULES.md AGENTS.md || true)
if [[ -n "$forbidden" ]]; then
  echo "ERROR: archivos protegidos modificados (prohibido tocar go.mod, oracle, proto o engine):"
  echo "$forbidden"
  exit 1
fi

echo "== [2/6] Reglas Wails v3 y anti-POSIX (destino Windows 11 x64)"
bash scripts/check_rules.sh
posix_hits=$(grep -RInE --include='*.go' --exclude='*_test.go' \
  '(syscall\.SIG|os/signal.*SIG|"/tmp/|"/home/|"/var/|/etc/|unix\.Socket)' "internal/$PKG" 2>/dev/null \
  | grep -vE ':[0-9]+:[[:space:]]*//' || true)
if [[ -n "$posix_hits" ]]; then
  echo "ERROR: alucinación POSIX/Linux detectada en código de producto Windows:"
  echo "$posix_hits"
  exit 1
fi
sleep_hits=$(grep -RInE --include='*_test.go' '\btime\.Sleep\s*\(' "internal/$PKG" 2>/dev/null || true)
if [[ -n "$sleep_hits" ]]; then
  echo "ERROR: prohibido time.Sleep en tests (usar reloj/canales inyectados):"
  echo "$sleep_hits"
  exit 1
fi
for gf in "internal/$PKG"/*.go; do
  lc=$(wc -l < "$gf")
  if [[ "$lc" -lt 5 ]]; then
    echo "ERROR: archivo stub incompleto detectado ($gf tiene $lc líneas)"
    exit 1
  fi
done
if ! grep -Rq 'func Test' "internal/$PKG"/*_test.go 2>/dev/null; then
  echo "ERROR: internal/$PKG no contiene funciones Test reales en *_test.go"
  exit 1
fi

echo "== [3/6] Cero dependencias externas (solo biblioteca estándar Go + gato-cero-go)"
bad_imp=$(go list -f '{{range .Imports}}{{.}} {{end}}{{range .TestImports}}{{.}} {{end}}' "$TARGET/..." \
  | tr ' ' '\n' | grep -v '^$' | sort -u | grep -E '\.' \
  | grep -vE '^gato-cero-go/' || true)
if [[ -n "$bad_imp" ]]; then
  echo "ERROR: imports externos no permitidos (usar solo stdlib):"
  echo "$bad_imp"
  exit 1
fi
win_imp=$(GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go list -f '{{range .Imports}}{{.}} {{end}}' "$TARGET/..." \
  | tr ' ' '\n' | grep -v '^$' | sort -u | grep -E '\.' \
  | grep -vE '^gato-cero-go/' || true)
if [[ -n "$win_imp" ]]; then
  echo "ERROR: imports externos no permitidos en build de Windows:"
  echo "$win_imp"
  exit 1
fi

echo "== [4/6] Compilación cruzada real para Windows 11 x64 (CGO_ENABLED=0)"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet "$TARGET/..."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o "$tmp/$PKG.test.exe" "$TARGET/"

echo "== [5/6] golangci-lint (Linux + Windows)"
golangci-lint run "$TARGET/..."
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run "$TARGET/..."

echo "== [6/6] Tests con -race (sin caché)"
go test -race -count=1 -timeout=90s "$TARGET/..."

echo "VERIFY PKG ($PKG): OK"
