#!/usr/bin/env bash
# Compuerta estricta de Fase 4 para internal/cara, frontend/ y cmd/gato-cara (Wails v3.1.0).
# Uso: bash scripts/verify_phase4.sh <cara|frontend|cmd>
set -euo pipefail
cd "$(dirname "$0")/.."

MODE="${1:?Uso: bash scripts/verify_phase4.sh <cara|frontend|cmd>}"

echo "== [1/5] Toolchain Go 1.27.4 y frontera protegida"
gov=$(go env GOVERSION)
if [[ "$gov" != "go1.27.4" ]]; then
  echo "ERROR: se requiere go1.27.4 y se encontró $gov"
  exit 1
fi
forbidden=$(git diff --name-only -- go.mod go.sum oracle internal/proto internal/engine internal/store internal/probes internal/reporter internal/ipc internal/nmhost internal/core WAILS_V3_RULES.md AGENTS.md || true)
if [[ -n "$forbidden" ]]; then
  echo "ERROR: archivos congelados modificados:"
  echo "$forbidden"
  exit 1
fi

bash scripts/check_rules.sh

check_go_dir() {
  local dir="$1" require_tests="$2" allow_wails="$3"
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
  local allow_re='^gato-cero-go/'
  if [[ "$allow_wails" == "yes" ]]; then
    allow_re='^(gato-cero-go/|github\.com/wailsapp/wails/v3/)'
  fi
  local bad_imp
  bad_imp=$(CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go list -f '{{range .Imports}}{{.}} {{end}}{{range .TestImports}}{{.}} {{end}}' "./$dir/..." \
    | tr ' ' '\n' | grep -v '^$' | sort -u | grep -E '\.' | grep -vE "$allow_re" || true)
  if [[ -n "$bad_imp" ]]; then
    echo "ERROR: imports externos no permitidos en $dir:"
    echo "$bad_imp"
    exit 1
  fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [[ "$MODE" == "cara" ]]; then
  check_go_dir "internal/cara" "yes" "no"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./internal/cara/...
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o "$tmp/cara.test.exe" ./internal/cara/
  golangci-lint run ./internal/cara/...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./internal/cara/...
  go test -race -count=1 -timeout=90s ./internal/cara/...
  echo "VERIFY PHASE4 (cara): OK"
elif [[ "$MODE" == "frontend" ]]; then
  for tf in frontend/src/sprites.ts frontend/src/corner.ts frontend/src/card.ts frontend/src/main.ts frontend/src/styles.css; do
    if [[ ! -f "$tf" ]]; then
      echo "ERROR: falta archivo requerido de frontend: $tf"
      exit 1
    fi
    lc=$(wc -l < "$tf")
    if [[ "$lc" -lt 15 ]]; then
      echo "ERROR: archivo frontend demasiado corto ($tf: $lc líneas)"
      exit 1
    fi
  done
  npm --prefix frontend run typecheck
  npm --prefix frontend run build
  if [[ ! -f cmd/gato-cara/dist/index.html ]]; then
    echo "ERROR: vite build no generó cmd/gato-cara/dist/index.html"
    exit 1
  fi
  bash scripts/check_rules.sh
  echo "VERIFY PHASE4 (frontend): OK"
elif [[ "$MODE" == "cmd" ]]; then
  check_go_dir "cmd/gato-cara" "no" "yes"
  # Mitigaciones Wails v3 obligatorias en cmd/gato-cara:
  if grep -RInE 'Screen\.(GetAll|GetPrimary)|GetAllScreens' cmd/gato-cara/*.go >/dev/null 2>&1; then
    echo "ERROR: violación #6592 — prohibido llamar a API Screen en cmd/gato-cara"
    exit 1
  fi
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./cmd/gato-cara/...
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o "$tmp/gato-cara.exe" ./cmd/gato-cara
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./cmd/gato-cara/...
  go test -race -count=1 -timeout=90s ./internal/cara/...
  bash scripts/check_rules.sh
  echo "VERIFY PHASE4 (cmd): OK"
else
  echo "Modo desconocido: $MODE"
  exit 1
fi
