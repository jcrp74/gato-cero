#!/usr/bin/env bash
# Compuerta estricta de verificación para el Lote A100 #4 (Unificación Alexa + Worker + Go Core + Cara UI).
# Uso: bash scripts/verify_batch4.sh <alexa|worker|go_core|cara_ui|all>
set -euo pipefail
cd "$(dirname "$0")/.."

MODE="${1:?Uso: bash scripts/verify_batch4.sh <alexa|worker|go_core|cara_ui|all>}"

gov=$(go env GOVERSION)
if [[ "$gov" != "go1.27.4" ]]; then
  echo "ERROR: se requiere go1.27.4 y se encontró $gov"
  exit 1
fi

forbidden=$(git diff --name-only -- go.mod go.sum oracle WAILS_V3_RULES.md AGENTS.md || true)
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
  if [[ "$require_tests" == "yes" ]]; then
    local sleep_hits
    sleep_hits=$(grep -RInE --include='*_test.go' '\btime\.Sleep\s*\(' "$dir" 2>/dev/null || true)
    if [[ -n "$sleep_hits" ]]; then
      echo "ERROR: prohibido time.Sleep en tests de $dir:"
      echo "$sleep_hits"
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

verify_alexa() {
  echo "== [alexa] Verificando puente Native Messaging para alexa-timers"
  if [[ ! -f connectors/alexa-timers/extension/gato-bridge.js ]]; then
    echo "ERROR: falta connectors/alexa-timers/extension/gato-bridge.js"
    exit 1
  fi
  if [[ ! -f connectors/alexa-timers/tests/gato-bridge.test.mjs ]]; then
    echo "ERROR: falta connectors/alexa-timers/tests/gato-bridge.test.mjs"
    exit 1
  fi
  node -e '
    const fs = require("node:fs");
    const m = JSON.parse(fs.readFileSync("connectors/alexa-timers/extension/manifest.json", "utf8"));
    if (m.manifest_version !== 3) throw new Error("manifest_version != 3");
    if (!Array.isArray(m.permissions) || !m.permissions.includes("nativeMessaging")) {
      throw new Error("falta nativeMessaging en manifest.json permissions");
    }
    const bg = fs.readFileSync("connectors/alexa-timers/extension/background.js", "utf8");
    if (!bg.includes("gato-bridge.js") || !bg.includes("AlexaGatoBridge")) {
      throw new Error("background.js no carga o invoca AlexaGatoBridge");
    }
    const bridge = fs.readFileSync("connectors/alexa-timers/extension/gato-bridge.js", "utf8");
    if (!bridge.includes("pe.visorperu.gato_cero") || !bridge.includes("gato-heartbeat-v1")) {
      throw new Error("gato-bridge.js debe usar pe.visorperu.gato_cero y gato-heartbeat-v1");
    }
  '
  node --test connectors/alexa-timers/tests/gato-bridge.test.mjs
  echo "VERIFY BATCH4 (alexa): OK"
}

verify_worker() {
  echo "== [worker] Verificando modularización y blindajes en cloud/worker"
  for mf in cloud/worker/src/storage.mjs cloud/worker/src/client_notice.mjs cloud/worker/test/hardening.test.mjs; do
    if [[ ! -f "$mf" ]]; then
      echo "ERROR: falta archivo requerido del Worker: $mf"
      exit 1
    fi
  done
  if ! grep -q 'indrive' cloud/worker/src/client_notice.mjs; then
    echo "ERROR: client_notice.mjs debe incluir indrive en ZONES"
    exit 1
  fi
  if ! grep -q 'gato-cliente' cloud/worker/src/client_notice.mjs; then
    echo "ERROR: client_notice.mjs debe soportar bloques json gato-cliente"
    exit 1
  fi
  (cd cloud/worker && node --test --test-reporter=spec test/github.test.mjs test/worker.test.mjs test/hardening.test.mjs)
  echo "VERIFY BATCH4 (worker): OK"
}

verify_go_core() {
  echo "== [go_core] Verificando motor 24/7, cola de avisos, 60s poll, WorkerClient 2xx y sellado DPAPI"
  for gf in internal/store/station.go internal/core/notices.go internal/core/hardening_test.go; do
    if [[ ! -f "$gf" ]]; then
      echo "ERROR: falta archivo Go modular requerido: $gf"
      exit 1
    fi
  done
  if grep -Eq '"1\.4\.[56]"' internal/core/handlers.go; then
    echo "ERROR: handlers.go aún contiene versiones fijas 1.4.5 o 1.4.6"
    exit 1
  fi
  if grep -q 'nextLocalIssueID' internal/core/state.go; then
    echo "ERROR: state.go aún contiene nextLocalIssueID (debe usar 0 cuando no hay número real)"
    exit 1
  fi
  for pkg in internal/proto internal/engine internal/store internal/probes internal/reporter internal/ipc internal/nmhost internal/core; do
    check_go_dir "$pkg" "yes" "no"
  done
  check_go_dir "cmd/gato-core" "no" "no"

  local tmp
  tmp=$(mktemp -d)
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./internal/proto/... ./internal/engine/... ./internal/store/... ./internal/reporter/... ./internal/nmhost/... ./internal/core/... ./cmd/gato-core/... ./cmd/gato-nm-host/...
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$tmp/gato-core.exe" ./cmd/gato-core
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$tmp/gato-nm-host.exe" ./cmd/gato-nm-host
  rm -rf "$tmp"

  golangci-lint run ./internal/proto/... ./internal/engine/... ./internal/store/... ./internal/reporter/... ./internal/nmhost/... ./internal/core/... ./cmd/gato-core/...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./internal/proto/... ./internal/engine/... ./internal/store/... ./internal/reporter/... ./internal/nmhost/... ./internal/core/... ./cmd/gato-core/...
  go test -race -count=1 -timeout=120s ./internal/proto/... ./internal/engine/... ./internal/store/... ./internal/probes/... ./internal/reporter/... ./internal/ipc/... ./internal/nmhost/... ./internal/core/...
  echo "VERIFY BATCH4 (go_core): OK"
}

verify_cara_ui() {
  echo "== [cara_ui] Verificando modularización frontend, arrastre libre de #corner, Wizard y silencio nocturno"
  for tf in frontend/src/tabs.ts frontend/src/overlays.ts frontend/src/card.ts frontend/src/corner.ts frontend/src/sprites.ts frontend/src/styles.css; do
    if [[ ! -f "$tf" ]]; then
      echo "ERROR: falta archivo frontend requerido: $tf"
      exit 1
    fi
  done
  card_lines=$(wc -l < frontend/src/card.ts)
  if [[ "$card_lines" -gt 450 ]]; then
    echo "ERROR: frontend/src/card.ts no fue modularizado ($card_lines líneas > 450)"
    exit 1
  fi
  if ! grep -Rq 'MoveCorner' frontend/src/corner.ts cmd/gato-cara/service.go; then
    echo "ERROR: falta soporte de arrastre MoveCorner en corner.ts / service.go"
    exit 1
  fi
  if ! grep -Rq 'Cero complicaciones' frontend/src/; then
    echo "ERROR: falta el lema original del Wizard en frontend/src/"
    exit 1
  fi
  if ! grep -Rqi 'asistente' frontend/src/tabs.ts; then
    echo "ERROR: falta botón para repetir el asistente inicial en Ajustes (tabs.ts)"
    exit 1
  fi
  if ! grep -q 'sent-left' frontend/src/styles.css || ! grep -q 'sent-left' frontend/src/tabs.ts; then
    echo "ERROR: falta clase .sent-left (min-width: 0; overflow-wrap: anywhere) para evitar desborde en pestaña Enviado"
    exit 1
  fi
  if grep -RInE 'Screen\.(GetAll|GetPrimary)|GetAllScreens' cmd/gato-cara/*.go >/dev/null 2>&1; then
    echo "ERROR: violación #6592 — prohibido llamar a API Screen en cmd/gato-cara"
    exit 1
  fi

  npm --prefix frontend run typecheck
  npm --prefix frontend run build
  if [[ ! -f cmd/gato-cara/dist/index.html ]]; then
    echo "ERROR: vite build no generó cmd/gato-cara/dist/index.html"
    exit 1
  fi

  check_go_dir "internal/cara" "yes" "no"
  check_go_dir "cmd/gato-cara" "no" "yes"

  local tmp
  tmp=$(mktemp -d)
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./internal/cara/... ./cmd/gato-cara/...
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o "$tmp/gato-cara.exe" ./cmd/gato-cara
  rm -rf "$tmp"

  golangci-lint run ./internal/cara/...
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 golangci-lint run ./internal/cara/... ./cmd/gato-cara/...
  go test -race -count=1 -timeout=90s ./internal/cara/...
  bash scripts/check_rules.sh
  echo "VERIFY BATCH4 (cara_ui): OK"
}

case "$MODE" in
  alexa) verify_alexa ;;
  worker) verify_worker ;;
  go_core) verify_go_core ;;
  cara_ui) verify_cara_ui ;;
  all)
    verify_alexa
    verify_worker
    verify_go_core
    verify_cara_ui
    go test -race -count=1 -timeout=180s ./...
    echo "VERIFY BATCH4 (all): OK"
    ;;
  *)
    echo "Modo desconocido: $MODE"
    exit 1
    ;;
esac
