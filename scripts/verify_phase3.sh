#!/usr/bin/env bash
# Verificación estricta de Fase 3 para internal/nmhost, internal/core y binarios cmd/gato-nm-host + cmd/gato-core.
# Uso: bash scripts/verify_phase3.sh <nmhost|core|cmds>
set -euo pipefail
cd "$(dirname "$0")/.."

MODE="${1:?Uso: bash scripts/verify_phase3.sh <nmhost|core|cmds>}"

echo "== [1/6] Toolchain Go 1.27.4 y frontera protegida"
gov=$(go env GOVERSION)
if [[ "$gov" != "go1.27.4" ]]; then
  echo "ERROR: se requiere go1.27.4 y se encontró $gov"
  exit 1
fi
forbidden=$(git diff --name-only -- go.mod go.sum oracle internal/proto internal/engine internal/store internal/probes internal/reporter internal/ipc WAILS_V3_RULES.md AGENTS.md || true)
if [[ -n "$forbidden" ]]; then
  echo "ERROR: archivos congelados modificados:"
  echo "$forbidden"
  exit 1
fi

bash scripts/check_rules.sh

check_pkg_dir() {
  local dir="$1" require_tests="$2"
  local posix_hits
  posix_hits=$(grep -RInE --include='*.go' --exclude='*_test.go' \
    '(syscall\.SIG|os/signal.*SIG|"/tmp/|"/home/|"/var/|/etc/|unix\.Socket)' "$dir" 2>/dev/null \
    | grep -vE ':[0-9]+:[[:space:]]*//' || true)
  if [[ -n "$posix_hits" ]]; then
    echo "ERROR: alucinación POSIX detectada en $dir:"
    echo "$posix_hits"
    exit 1
  fi
  for gf in "$dir"/*.go; do
    lc=$(wc -l < "$gf")
    if [[ "$lc" -lt 8 ]]; then
      echo "ERROR: archivo stub incompleto ($gf tiene $lc líneas)"
      exit 1
    fi
  done
  if [[ "$require_tests" == "yes" ]]; then
    local sleep_hits
    sleep_hits=$(grep -RInE --include='*_test.go' '\btime\.Sleep\s*\(' "$dir" 2>/dev/null || true)
    if [[ -n "$sleep_hits" ]]; then
      echo "ERROR: prohibido time.Sleep en tests de $dir:"
      echo "$sleep_hits"
      exit 1
    fi
    if ! grep -Rq 'func Test' "$dir"/*_test.go 2>/dev/null; then
      echo "ERROR: $dir no contiene funciones Test reales"
      exit 1
    fi
  fi
  local bad_imp
  bad_imp=$(go list -f '{{range .Imports}}{{.}} {{end}}{{range .TestImports}}{{.}} {{end}}' "./$dir/..." \
    | tr ' ' '\n' | grep -v '^$' | sort -u | grep -E '\.' | grep -vE '^gato-cero-go/' || true)
  if [[ -n "$bad_imp" ]]; then
    echo "ERROR: imports externos no permitidos en $dir:"
    echo "$bad_imp"
    exit 1
  fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [[ "$MODE" == "nmhost" ]]; then
  check_pkg_dir "internal/nmhost" "yes"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./internal/nmhost/...
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o "$tmp/nmhost.test.exe" ./internal/nmhost/
  golangci-lint run ./internal/nmhost/...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./internal/nmhost/...
  go test -race -count=1 -timeout=90s ./internal/nmhost/...
  echo "VERIFY PHASE3 (nmhost): OK"
elif [[ "$MODE" == "core" ]]; then
  check_pkg_dir "internal/core" "yes"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./internal/core/...
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o "$tmp/core.test.exe" ./internal/core/
  golangci-lint run ./internal/core/...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./internal/core/...
  go test -race -count=1 -timeout=90s ./internal/core/...
  echo "VERIFY PHASE3 (core): OK"
elif [[ "$MODE" == "cmds" ]]; then
  check_pkg_dir "cmd/gato-nm-host" "no"
  check_pkg_dir "cmd/gato-core" "no"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$tmp/gato-nm-host.exe" ./cmd/gato-nm-host
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o "$tmp/gato-core.exe" ./cmd/gato-core
  golangci-lint run ./cmd/gato-nm-host/... ./cmd/gato-core/...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./cmd/gato-nm-host/... ./cmd/gato-core/...
  go test -race -count=1 -timeout=90s ./internal/... ./cmd/gato-nm-host/... ./cmd/gato-core/...
  echo "VERIFY PHASE3 (cmds): OK"
else
  echo "Modo desconocido: $MODE"
  exit 1
fi
